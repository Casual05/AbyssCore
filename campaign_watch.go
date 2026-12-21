package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const campaignQuietTime = 6 * time.Second

type campaignWatchStatus struct {
	Busy           bool
	Revision, Last int64
	Pending        int
	Error          string
}
type saveStamp struct {
	Fingerprint string
	HasXML      bool
}
type observedSave struct {
	Fingerprint string
	Since       time.Time
}
type campaignWatcher struct {
	key     string
	Known   map[string]saveStamp
	pending map[string]observedSave
	status  campaignWatchStatus
	retry   time.Time
	listing string
}

func campaignWatchKey(c Config) string {
	return "campaign-watch-" + digest([]byte(pathKey(filepath.Clean(c.Saves)+"\x00"+backupRoot(c))))
}
func campaignStatus() campaignWatchStatus {
	if a.watcher == nil {
		return campaignWatchStatus{}
	}
	return a.watcher.status
}
func (w *campaignWatcher) persist() {
	if err := save(w.key, w.Known); err != nil {
		w.status.Error = "无法保存存档监测记录 · " + err.Error()
	}
}
func (w *campaignWatcher) baseline(files []campaignFile) {
	w.Known = map[string]saveStamp{}
	for _, f := range files {
		w.Known[f.Name] = saveStamp{f.Fingerprint, f.XML != ""}
	}
	w.persist()
}
func newWatcher(c Config) *campaignWatcher {
	w := &campaignWatcher{key: campaignWatchKey(c), pending: map[string]observedSave{}}
	w.status.Revision = time.Now().UnixMicro()
	return w
}
func loadCampaignWatch(c Config) *campaignWatcher {
	w := newWatcher(c)
	if load(w.key, &w.Known) != nil {
		w.Known = nil
	}
	return w
}
func resetCampaignWatch(c Config) {
	a.watcher = nil
	if !c.AutoBackup || c.Saves == "" {
		return
	}
	w := newWatcher(c)
	a.watcher = w
	if files, err := scanCampaigns(c); err == nil {
		w.baseline(files)
	} else {
		w.status.Error = err.Error()
	}
}
func (w *campaignWatcher) failed(now time.Time, err error) {
	msg := err.Error()
	if w.status.Error != msg {
		event("存档", "自动备份暂缓 · "+msg)
	}
	w.status.Error = msg
	w.retry = now.Add(30 * time.Second)
}

// This worker runs even without a browser or a game process. Directory scans,
// file reads and compression stay outside the shared application mutex.
func watchCampaigns() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	pollCampaigns(time.Now())
	for t := range tick.C {
		pollCampaigns(t)
	}
}
func pollCampaigns(now time.Time) {
	a.Lock()
	c := a.c
	if a.closing || !c.AutoBackup || c.Saves == "" || a.busy == "战役存档维护" {
		a.Unlock()
		return
	}
	w := a.watcher
	if w == nil || w.key != campaignWatchKey(c) {
		w = loadCampaignWatch(c)
		a.watcher = w
	}
	if w.status.Busy || now.Before(w.retry) {
		a.Unlock()
		return
	}
	a.Unlock()
	files, err := scanCampaigns(c)
	a.Lock()
	defer a.Unlock()
	if a.closing || w != a.watcher || c.Saves != a.c.Saves || a.busy == "战役存档维护" {
		return
	}
	if err != nil {
		w.failed(now, err)
		return
	}
	if w.Known == nil {
		w.baseline(files)
	}
	seen := map[string]bool{}
	var next *campaignFile
	var fingerprint strings.Builder
	changed := false
	warning := ""
	for i := range files {
		f := &files[i]
		seen[f.Name] = true
		fingerprint.WriteString(f.Fingerprint)
		prev := w.Known[f.Name]
		if prev.Fingerprint == f.Fingerprint {
			delete(w.pending, f.Name)
			continue
		}
		waiting, ok := w.pending[f.Name]
		if !ok || waiting.Fingerprint != f.Fingerprint {
			w.pending[f.Name] = observedSave{f.Fingerprint, now}
			continue
		}
		if now.Sub(waiting.Since) < campaignQuietTime {
			continue
		}
		// Never downgrade a previously paired save to an incomplete automatic copy.
		if f.Size == 0 || prev.HasXML && f.XML == "" || f.XML != "" && f.XMLSize == 0 {
			warning = fmt.Sprintf("等待文件写入完整 · %s", f.Name)
			continue
		}
		if next == nil {
			next = f
		}
	}
	for name := range w.Known {
		if !seen[name] {
			delete(w.Known, name)
			changed = true
		}
	}
	for name := range w.pending {
		if !seen[name] {
			delete(w.pending, name)
		}
	}
	if w.listing != fingerprint.String() {
		w.listing = fingerprint.String()
		w.status.Revision++
	}
	w.status.Pending = len(w.pending)
	if changed {
		w.persist()
	}
	if next == nil {
		w.status.Error = warning
		return
	}
	w.status.Busy = true
	a.Unlock()
	key, err := writeCampaignArchive(c, []campaignFile{*next}, "自动", true)
	var cleanup error
	if err == nil {
		cleanup = pruneCampaign(c, saveStem(next.Name), filepath.Base(key))
	}
	a.Lock()
	w.status.Busy = false
	if a.watcher != w {
		return
	}
	if err != nil {
		w.failed(now, err)
		return
	}
	delete(w.pending, next.Name)
	w.Known[next.Name] = saveStamp{next.Fingerprint, next.XML != ""}
	w.status.Pending = len(w.pending)
	w.status.Error = warning
	w.status.Last = now.Unix()
	w.status.Revision++
	w.persist()
	if cleanup != nil {
		w.status.Error = "自动备份已完成，清理失败 · " + cleanup.Error()
		event("存档", w.status.Error)
	}
	event("存档", "已自动备份 · "+next.Name)
}

const defaultKeep = 20

func keepCount(c Config) int {
	if c.AutoBackupKeep < 1 {
		return defaultKeep
	}
	return c.AutoBackupKeep
}

// Only panel-generated automatic filenames are eligible. os.ReadDir orders
// the fixed-width timestamps oldest first, regardless of copied file mtimes.
var automaticName = regexp.MustCompile("^[0-9]{8}-[0-9]{6}[.][0-9]{3}-[0-9a-f]{5}-自动[.]zip$")

func pruneCampaign(c Config, stem, newest string) error {
	if !validStem(stem) {
		return errInvalid
	}
	rel := singleDir + "/" + stem + "/"
	p, _, err := archivePath(c, rel+"check.zip")
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		return err
	}
	left := keepCount(c)
	if newest != "" {
		left--
	}
	var candidates []string
	for _, d := range entries {
		if d.Name() != newest && d.Type().IsRegular() && automaticName.MatchString(d.Name()) {
			candidates = append(candidates, d.Name())
		}
	}
	for _, n := range candidates[:max(0, len(candidates)-left)] {
		file, _, err := archivePath(c, rel+n)
		if err != nil {
			return err
		}
		if err = os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
func pruneAllCampaigns(c Config) error {
	root := backupRoot(c)
	if err := epSafe(root, singleDir); err != nil {
		return err
	}
	dirs, err := os.ReadDir(filepath.Join(root, singleDir))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if d.IsDir() && validStem(d.Name()) {
			if err = pruneCampaign(c, d.Name(), ""); err != nil {
				return err
			}
		}
	}
	return nil
}
