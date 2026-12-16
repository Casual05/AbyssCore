package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/beevik/etree"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type packItem struct{ Folder, Name, ID, Version string }

func exportPack(w http.ResponseWriter, r *http.Request) error {
	if !idle() {
		return locked
	}
	v, e := mods(Request{})
	if e != nil {
		return e
	}
	view := v.(J)
	order := view["order"].([]string)
	items := view["items"].(map[string]*Mod)
	if len(order) == 0 {
		return errors.New("未启用模组")
	}
	for _, p := range order {
		if items[p].Side == "" {
			return errors.New("部分模组无法读取，请核对目录")
		}
	}
	a.busy = "导出整合包"
	a.Unlock()
	defer func() { a.Lock(); a.busy = "" }()
	tmp, e := os.CreateTemp("data", "pack-*.zip")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z := zip.NewWriter(tmp)
	manifest := []packItem{}
	var size int64
	count := 0
	for i, p := range order {
		m := items[p]
		folder := fmt.Sprintf("mod-%03d", i+1)
		manifest = append(manifest, packItem{folder, m.Name, m.ID, m.Version})
		base := filepath.Dir(p)
		e = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return errors.New("包内含链接，已取消导出")
			}
			rel, e := filepath.Rel(base, path)
			if e != nil {
				return e
			}
			ext := strings.ToLower(filepath.Ext(path))
			if slices.Contains([]string{".key", ".pem", ".db", ".log", ".save", ".pfx", ".crt"}, ext) || strings.EqualFold(d.Name(), "serversettings.xml") || strings.HasPrefix(d.Name(), ".env") {
				return nil
			}
			info, e := d.Info()
			if e != nil {
				return e
			}
			size += info.Size()
			count++
			if size > 2<<30 || count >= 20000 || info.Size() > 1<<30 {
				return errors.New("整合包超过导入上限")
			}
			f, e := os.Open(path)
			if e != nil {
				return e
			}
			defer f.Close()
			writer, e := z.Create(folder + "/" + filepath.ToSlash(rel))
			if e != nil {
				return e
			}
			_, e = io.Copy(writer, f)
			return e
		})
		if e != nil {
			return e
		}
	}
	entry, e := z.Create("abyss-pack.json")
	if e != nil {
		return e
	}
	if e = json.NewEncoder(entry).Encode(manifest); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	st, e := tmp.Stat()
	if e != nil {
		return e
	}
	if st.Size() > 512<<20 {
		return errors.New("压缩包超过 512 MB，请改用预设")
	}
	w.Header().Set("Content-Disposition", "attachment; filename=abyss-pack.zip")
	w.Header().Set("Content-Type", "application/zip")
	http.ServeContent(w, r, "abyss-pack.zip", st.ModTime(), tmp)
	return nil
}
func importPack(root, sub, prefix string) error {
	b, e := os.ReadFile(filepath.Join(sub, "abyss-pack.json"))
	if e != nil {
		return e
	}
	var list []packItem
	if json.Unmarshal(b, &list) != nil || len(list) == 0 || len(list) > 1000 {
		return errInvalid
	}
	for i, m := range list {
		if m.Folder != fmt.Sprintf("mod-%03d", i+1) {
			return errInvalid
		}
		d := etree.NewDocument()
		if d.ReadFromFile(filepath.Join(sub, m.Folder, "filelist.xml")) != nil || d.Root() == nil || !strings.EqualFold(d.Root().Tag, "contentpackage") || strings.EqualFold(attr(d.Root(), "corepackage"), "true") {
			return errors.New("整合包中的清单无效")
		}
		if _, e = os.Lstat(filepath.Join(root, prefix+"-"+m.Folder)); !os.IsNotExist(e) {
			return errors.New("目录已存在，请更换导入前缀")
		}
	}
	for i, m := range list {
		if e = os.Rename(filepath.Join(sub, m.Folder), filepath.Join(root, prefix+"-"+m.Folder)); e != nil {
			for _, done := range list[:i] {
				os.Rename(filepath.Join(root, prefix+"-"+done.Folder), filepath.Join(sub, done.Folder))
			}
			return e
		}
	}
	return nil
}
func inspectOrder(items map[string]*Mod, order []string, deps map[string][]string) {
	pos := map[string]int{}
	for i, k := range order {
		pos[k] = i + 1
	}
	for _, p := range order {
		m := items[p]
		if m.Side == "客户端" {
			m.Warnings = append(m.Warnings, "客户端专用，请核对是否需要启用")
		}
		for _, dep := range deps[p] {
			if pos[dep] > pos[p] {
				m.Warnings = append(m.Warnings, "建议将 "+items[dep].Name+" 前移")
			}
		}
	}
	state := map[string]int{}
	var visit func(string)
	visit = func(p string) {
		if pos[p] == 0 {
			return
		}
		if state[p] == 1 {
			items[p].Warnings = append(items[p].Warnings, "检测到循环依赖")
			return
		}
		if state[p] == 2 {
			return
		}
		state[p] = 1
		for _, d := range deps[p] {
			visit(d)
		}
		state[p] = 2
	}
	for _, p := range order {
		visit(p)
	}
}
