package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	characterSuffix = "_CharacterData.xml"
	singleDir       = "campaigns"
	maxSaveFile     = 256 << 20
	maxSaveSet      = 512 << 20
)

type campaignFile struct {
	Name        string `json:"name"`
	XML         string `json:"xml"`
	Fingerprint string `json:"fingerprint"`
	Size        int64  `json:"size"`
	XMLSize     int64  `json:"xmlSize"`
	Time        int64  `json:"time"`
}

func (f campaignFile) members() []string {
	if f.XML == "" {
		return []string{f.Name}
	}
	return []string{f.Name, f.XML}
}

type campaignArchive struct {
	Name, Campaign, Kind, Fingerprint string
	Size, Time                        int64
}

func backupRoot(c Config) string {
	if c.Backups != "" {
		return c.Backups
	}
	p, _ := filepath.Abs(filepath.Join("data", "backups"))
	return p
}
func validStem(name string) bool {
	return single(name) && !strings.HasPrefix(name, ".") && strings.TrimRight(name, ". ") == name
}
func saveStem(n string) string {
	if len(n) <= 5 || !samePath(n[len(n)-5:], ".save") || !validStem(n[:len(n)-5]) {
		return ""
	}
	return n[:len(n)-5]
}

// Match the entire base name, including spaces, non-ASCII text and dots.
// Native .bk0/.bk1/.bk2 files are never members of a campaign.
func scanCampaigns(c Config) ([]campaignFile, error) {
	if c.Saves == "" {
		return nil, errors.New("请先设置战役存档目录")
	}
	if reparse(c.Saves) {
		return nil, errors.New("存档目录不可用或为链接，请检查服务端路径")
	}
	dirs, e := os.ReadDir(c.Saves)
	if e != nil {
		return nil, e
	}
	entries := map[string]os.DirEntry{}
	for _, d := range dirs {
		name := d.Name()
		if saveStem(name) == "" && !strings.HasSuffix(pathKey(name), pathKey(characterSuffix)) {
			continue
		}
		key := pathKey(name)
		if entries[key] != nil {
			return nil, errors.New("存在仅大小写不同的存档文件，请检查 " + name)
		}
		entries[key] = d
	}
	files := []campaignFile{}
	for _, d := range dirs {
		stem := saveStem(d.Name())
		if stem == "" || d.IsDir() {
			continue
		}
		f := campaignFile{Name: d.Name()}
		sig := c.Saves
		for i, de := range []os.DirEntry{d, entries[pathKey(stem+characterSuffix)]} {
			if de == nil {
				continue
			}
			st, e := de.Info()
			if e != nil || !st.Mode().IsRegular() || reparse(filepath.Join(c.Saves, de.Name())) {
				return nil, fmt.Errorf("存档不可读或为链接 · %s", de.Name())
			}
			sig += fmt.Sprintf("\x00%s:%d:%d", de.Name(), st.Size(), st.ModTime().UnixNano())
			if i == 0 {
				f.Size = st.Size()
			} else {
				f.XML = de.Name()
				f.XMLSize = st.Size()
			}
			f.Time = max(f.Time, st.ModTime().Unix())
		}
		f.Fingerprint = digest([]byte(sig))
		files = append(files, f)
	}
	slices.SortFunc(files, func(x, y campaignFile) int {
		if x.Time > y.Time {
			return -1
		}
		if x.Time < y.Time {
			return 1
		}
		return strings.Compare(x.Name, y.Name)
	})
	return files, nil
}
func archivePath(c Config, name string) (string, string, error) {
	parts := strings.Split(name, "/")
	campaign := ""
	switch len(parts) {
	case 1:
	case 3:
		if parts[0] != singleDir || !validStem(parts[1]) {
			return "", "", errInvalid
		}
		campaign = parts[1] + ".save"
	default:
		return "", "", errInvalid
	}
	base := parts[len(parts)-1]
	if !single(base) || !strings.EqualFold(filepath.Ext(base), ".zip") {
		return "", "", errInvalid
	}
	dir := backupRoot(c)
	if e := checkBackupRoot(c); e != nil {
		return "", "", e
	}
	if e := epSafe(dir, filepath.FromSlash(name)); e != nil {
		return "", "", e
	}
	return filepath.Join(dir, filepath.FromSlash(name)), campaign, nil
}
func checkBackupRoot(c Config) error {
	dir := backupRoot(c)
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, "\\") || samePath(filepath.Clean(dir), filepath.Clean(c.Saves)) {
		return errors.New("备份目录须为与存档目录不同的本机绝对路径")
	}
	if err := checkNewPath(dir); err != nil {
		return err
	}
	if st, e := os.Lstat(dir); e == nil {
		if !st.IsDir() || reparse(dir) {
			return errors.New("备份路径不是普通目录")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	return nil
}
func campaignArchives(c Config) ([]campaignArchive, error) {
	if e := checkBackupRoot(c); e != nil {
		return nil, e
	}
	out := []campaignArchive{}
	root := backupRoot(c)
	add := func(rel string) error {
		dir := filepath.Join(root, rel)
		entries, e := os.ReadDir(dir)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		for _, d := range entries {
			if !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(d.Name()), ".zip") {
				continue
			}
			name := filepath.ToSlash(filepath.Join(rel, d.Name()))
			// Parent directories were checked once before enumeration. Downloads and
			// restores still revalidate the complete path with archivePath.
			p := filepath.Join(dir, d.Name())
			group := ""
			if rel != "" {
				group = filepath.Base(rel) + ".save"
			}
			if !single(d.Name()) || reparse(p) {
				continue
			}
			info, e := d.Info()
			if e != nil || !info.Mode().IsRegular() {
				continue
			}
			kind := "全部存档"
			if group != "" {
				kind = "单独备份"
				for _, suffix := range []string{"自动", "删除前", "恢复前"} {
					if strings.HasSuffix(d.Name(), "-"+suffix+".zip") {
						kind = suffix + "备份"
						break
					}
				}
			} else if strings.HasSuffix(d.Name(), "-恢复前.zip") {
				kind = "恢复前备份"
			}
			out = append(out, campaignArchive{Name: name, Campaign: group, Kind: kind, Time: info.ModTime().Unix(), Size: info.Size(), Fingerprint: archiveFingerprint(p, info)})
		}
		return nil
	}
	if e := add(""); e != nil {
		return nil, e
	}
	groups := filepath.Join(root, singleDir)
	if e := epSafe(root, singleDir); e != nil {
		return nil, e
	}
	dirs, e := os.ReadDir(groups)
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	for _, d := range dirs {
		if d.IsDir() && validStem(d.Name()) && !reparse(filepath.Join(groups, d.Name())) {
			if e = add(filepath.Join(singleDir, d.Name())); e != nil {
				return nil, e
			}
		}
	}
	slices.SortFunc(out, func(x, y campaignArchive) int {
		if x.Time > y.Time {
			return -1
		}
		if x.Time < y.Time {
			return 1
		}
		return strings.Compare(filepath.Base(y.Name), filepath.Base(x.Name))
	})
	return out, nil
}
func archiveFingerprint(p string, i os.FileInfo) string {
	return digest([]byte(fmt.Sprintf("%s:%d:%d", p, i.ModTime().UnixNano(), i.Size())))
}
func saves() (any, error) { return campaignView(a.c, campaignStatus()) }
func campaignView(c Config, status campaignWatchStatus) (any, error) {
	files, e := scanCampaigns(c)
	if e != nil {
		return nil, e
	}
	records, e := campaignArchives(c)
	errMsg := ""
	if e != nil {
		errMsg = e.Error()
	}
	names := []string{}
	for _, r := range records {
		names = append(names, r.Name)
	}
	return J{"files": files, "backups": names, "records": records, "archiveError": errMsg, "directory": backupRoot(c), "custom": c.Backups, "auto": c.AutoBackup, "root": c.Saves, "watch": status, "keep": keepCount(c)}, nil
}

func unchanged(c Config, files []campaignFile) error {
	latest, e := scanCampaigns(c)
	if e != nil {
		return e
	}
	byName := map[string]string{}
	for _, f := range latest {
		byName[f.Name] = f.Fingerprint
	}
	for _, f := range files {
		if byName[f.Name] != f.Fingerprint {
			return fmt.Errorf("存档正在变化，请等待写入完成 · %s", f.Name)
		}
	}
	return nil
}
func writeCampaignArchive(c Config, files []campaignFile, reason string, individual bool) (string, error) {
	if len(files) == 0 {
		return "", errors.New("没有 .save 存档")
	}
	name := stamp() + "-" + reason + ".zip"
	if individual {
		if len(files) != 1 {
			return "", errInvalid
		}
		name = singleDir + "/" + saveStem(files[0].Name) + "/" + name
	}
	path, _, e := archivePath(c, name)
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return "", e
	}
	if _, _, e = archivePath(c, name); e != nil {
		return "", e
	}
	if e = unchanged(c, files); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".writing-*.tmp")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	zipOut := zip.NewWriter(f)
	var total int64
	for _, file := range files {
		for _, n := range file.members() {
			if !single(n) || reparse(filepath.Join(c.Saves, n)) {
				return "", errInvalid
			}
			src, e := os.Open(filepath.Join(c.Saves, n))
			if e != nil {
				return "", e
			}
			expected := file.Size
			if n == file.XML {
				expected = file.XMLSize
			}
			total += expected
			if expected <= 0 || expected > maxSaveFile || total > maxSaveSet {
				src.Close()
				return "", fmt.Errorf("文件为空或超过备份限制 · %s", n)
			}
			dst, e := zipOut.Create(n)
			if e != nil {
				src.Close()
				return "", e
			}
			written, e := io.Copy(dst, io.LimitReader(src, expected+1))
			src.Close()
			if e != nil {
				return "", e
			}
			if written != expected {
				return "", errors.New("写入期间存档大小变化，请重试")
			}
		}
	}
	if e = zipOut.Close(); e != nil {
		return "", e
	}
	if e = f.Sync(); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	if e = unchanged(c, files); e != nil {
		return "", e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return "", e
	}
	return name, nil
}
func download(w http.ResponseWriter, r *http.Request) {
	n := r.URL.Query().Get("name")
	p := ""
	if saveStem(n) != "" && a.c.Saves != "" {
		p = filepath.Join(a.c.Saves, n)
		if reparse(a.c.Saves) || reparse(p) {
			http.Error(w, "name", 400)
			return
		}
	} else {
		var e error
		p, _, e = archivePath(a.c, n)
		if e != nil {
			http.Error(w, "name", 400)
			return
		}
	}
	if s, e := os.Stat(p); e != nil || !s.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", "attachment")
	a.Unlock()
	defer a.Lock()
	http.ServeFile(w, r, p)
}
