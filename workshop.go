package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/beevik/etree"
)

// Only the server clock drives automatic checks. Opening a page reads a
// snapshot and does not put any work on Steam's request queue.
const workshopInterval = 30 * time.Minute

type workshopEntry struct{ Updated, At int64 }
type workshopCache struct {
	Entries           map[string]workshopEntry
	CheckedAt, NextAt int64
	Error             string
}
type workshopState struct {
	retryAfter time.Time
	workshopCache
	key              string
	done             chan struct{}
	revision         int64
	completed, total int
}
type workshopStatus struct {
	Checking    bool
	Done, Total int
	Revision    int64
}

func workshopKey(c Config) string {
	return "workshop-check-" + digest([]byte(pathKey(filepath.Clean(c.Root)+"\x00"+filepath.Clean(c.Mods))))
}
func currentWorkshop() *workshopState {
	key := workshopKey(a.c)
	if a.work == nil || a.work.key != key {
		w := &workshopState{key: key, revision: time.Now().UnixNano() / 1000}
		if err := load(key, &w.workshopCache); err != nil {
			w.workshopCache = workshopCache{}
		}
		if w.Entries == nil {
			w.Entries = map[string]workshopEntry{}
		}
		a.work = w
	}
	return a.work
}
func workshopProgress() workshopStatus {
	if a.work == nil {
		return workshopStatus{}
	}
	w := a.work
	return workshopStatus{w.done != nil, w.completed, w.total, w.revision}
}
func workshopView() J {
	w := currentWorkshop()
	details := map[string]int64{}
	for id, v := range w.Entries {
		details[id] = v.Updated
	}
	return J{"details": details, "checkedAt": w.CheckedAt, "nextAt": w.NextAt, "error": w.Error, "status": workshopProgress()}
}

func workshopIDs(c Config) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	for i, dir := range []string{filepath.Join(c.Root, "LocalMods"), c.Mods} {
		if dir == "" || i > 0 && samePath(dir, filepath.Join(c.Root, "LocalMods")) {
			continue
		}
		if err := checkNewPath(dir); err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, d := range entries {
			if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
				continue
			}
			p := filepath.Join(dir, d.Name(), "filelist.xml")
			doc := etree.NewDocument()
			if reparse(p) || doc.ReadFromFile(p) != nil || doc.Root() == nil || !strings.EqualFold(doc.Root().Tag, "contentpackage") || strings.EqualFold(attr(doc.Root(), "corepackage"), "true") {
				continue
			}
			id := folderID(d.Name())
			if id == "" {
				id = attr(doc.Root(), "steamworkshopid")
			}
			if numeric.MatchString(id) && id[0] != '0' && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return ids, nil
}
func workshopTime(item WorkshopItem) int64 {
	if item.Result == 1 && item.Consumer_app_id == 602960 && item.Time_updated > 0 {
		return item.Time_updated
	}
	return -1
}
func checkWorkshop(now time.Time, force bool) {
	if a.demo || a.c.Root == "" || a.busy != "" {
		return
	}
	w := currentWorkshop()
	if w.done != nil || (!force && now.Unix() < w.NextAt && w.NextAt <= now.Add(workshopInterval).Unix()) {
		return
	}
	c := a.c
	w.done = make(chan struct{})
	w.completed, w.total = 0, 0
	go runWorkshopCheck(w, c, fetchWorkshop)
}
func runWorkshopCheck(w *workshopState, c Config, fetch func([]string) ([]WorkshopItem, error)) {
	ids, err := workshopIDs(c)
	a.Lock()
	w.total = len(ids)
	a.Unlock()
	for _, id := range ids {
		a.Lock()
		current := a.work == w
		a.Unlock()
		if !current {
			break
		}
		var rows []WorkshopItem
		rows, err = fetch([]string{id})
		if err != nil {
			break
		} // don't time out once per mod while Steam is unreachable
		if len(rows) != 1 || rows[0].Publishedfileid != id {
			err = errors.New("工坊未返回对应条目")
			break
		}
		a.Lock()
		w.Entries[id] = workshopEntry{workshopTime(rows[0]), time.Now().Unix()}
		w.completed++
		a.Unlock()
	}
	a.Lock()
	defer a.Unlock()
	close(w.done)
	w.done = nil
	if a.work != w {
		return
	}
	now := time.Now()
	w.NextAt = now.Add(workshopInterval).Unix()
	w.revision++
	if err != nil {
		w.Error = fmt.Sprintf("本次检查完成 %d/%d，未查到的项目沿用上次缓存。%v", w.completed, w.total, err)
	} else {
		w.Error = ""
		w.retryAfter = time.Time{}
		w.CheckedAt = now.Unix()
		for id := range w.Entries {
			if _, ok := slices.BinarySearch(ids, id); !ok {
				delete(w.Entries, id)
			}
		}
	}
	if err := save(w.key, w.workshopCache); err != nil {
		w.Error = "无法保存工坊缓存，请检查面板数据目录"
	}
}

// Called by the serial installer. Expired information may be displayed
// during an outage, but must not authorize replacing an existing mod.
func cachedWorkshop(ids []string) ([]WorkshopItem, error) {
	if len(ids) != 1 {
		return nil, errInvalid
	}
	id := ids[0]
	a.Lock()
	w := currentWorkshop()
	entry, ok := w.Entries[id]
	retryAfter := w.retryAfter
	a.Unlock()
	age := time.Since(time.Unix(entry.At, 0))
	if ok && age >= 0 && age < workshopInterval {
		item := WorkshopItem{Publishedfileid: id, Consumer_app_id: 602960, Result: 1, Time_updated: entry.Updated}
		return []WorkshopItem{item}, nil
	}
	if time.Now().Before(retryAfter) {
		return nil, errors.New("Steam 暂时无法连接，稍后可重试")
	}
	rows, err := fetchWorkshop(ids)
	if err != nil {
		// Keep serving still-fresh entries instead of failing the whole queue.
		a.Lock()
		w.retryAfter = time.Now().Add(30 * time.Second)
		a.Unlock()
		return nil, err
	}
	if len(rows) == 1 {
		a.Lock()
		w.Entries[id] = workshopEntry{workshopTime(rows[0]), time.Now().Unix()}
		w.revision++
		_ = save(w.key, w.workshopCache)
		a.Unlock()
	}
	return rows, err
}

var workshopGate sync.Mutex
var steamAPIClient = func() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxConnsPerHost = 1
	tr.MaxIdleConnsPerHost = 1
	tr.TLSHandshakeTimeout = 20 * time.Second
	return &http.Client{Transport: tr, Timeout: 40 * time.Second}
}()

func workshopInfo(q Request) (any, error) {
	form := url.Values{}
	endpoint := "GetCollectionDetails"
	id := q.Value
	if q.Op == "check" {
		if len(q.Order) != 1 {
			return nil, errInvalid
		}
		id = q.Order[0]
		endpoint = "GetPublishedFileDetails"
		form.Set("itemcount", "1")
	} else {
		form.Set("collectioncount", "1")
	}
	if !numeric.MatchString(id) || id[0] == '0' {
		return nil, errInvalid
	}
	form.Set("publishedfileids[0]", id)
	workshopGate.Lock()
	defer workshopGate.Unlock()
	var body []byte
	for attempt := 0; ; attempt++ {
		var err error
		var retry bool
		body, retry, err = steamRequest(endpoint, form)
		if err == nil {
			break
		}
		if !retry || attempt >= 1 {
			return nil, err
		}
		time.Sleep(1200 * time.Millisecond)
	}
	var v struct {
		Response struct {
			CollectionDetails []struct {
				Children []struct{ Publishedfileid string }
			}
			Publishedfiledetails []WorkshopItem
		}
	}
	if json.Unmarshal(body, &v) != nil {
		return nil, errors.New("Steam 返回了无法识别的数据")
	}
	if q.Op == "check" {
		rows := v.Response.Publishedfiledetails
		if len(rows) != 1 || rows[0].Publishedfileid != id {
			return nil, errors.New("工坊未返回对应条目")
		}
		return rows, nil
	}
	ids := []string{}
	for _, d := range v.Response.CollectionDetails {
		for _, ch := range d.Children {
			if !slices.Contains(ids, ch.Publishedfileid) {
				ids = append(ids, ch.Publishedfileid)
			}
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("合集为空或无权访问")
	}
	return ids, nil
}
func steamRequest(endpoint string, f url.Values) ([]byte, bool, error) {
	res, e := steamAPIClient.PostForm("https://api.steampowered.com/ISteamRemoteStorage/"+endpoint+"/v1/", f)
	if e != nil {
		var ne net.Error
		if errors.Is(e, context.DeadlineExceeded) || errors.As(e, &ne) && ne.Timeout() {
			return nil, true, errors.New("连接 Steam 超时，请检查服务器网络后重试")
		}
		return nil, true, errors.New("连接 Steam 失败，请检查服务器网络或代理配置")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, res.StatusCode >= 500 || res.StatusCode == 408, fmt.Errorf("Steam 暂不可用（HTTP %d）", res.StatusCode)
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if e != nil || !json.Valid(body) {
		return nil, true, errors.New("Steam 响应不完整，请稍后重试")
	}
	return body, false, nil
}
