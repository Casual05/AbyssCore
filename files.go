package main

import (
	"archive/zip"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"github.com/beevik/etree"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var locked = errors.New("请先停止服务并等待维护结束")

func idle() bool {
	return a.game.cmd == nil && a.game.next.IsZero() && a.busy == "" && (a.demo || !external())
}
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func atomicWrite(p string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(p), "abyss-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), p)
}
func stamp() string { return time.Now().Format("20060102-150405.000") + "-" + token()[:5] }

//go:embed demo.xml
var demoXML string

func demoFiles() {
	root, _ := filepath.Abs("data/simulation")
	a.c.Root = root
	a.c.Saves = filepath.Join(root, "Saves")
	a.c.Mods = ""
	a.c.Workshop = ""
	a.c.Logs = ""
	a.c.Steam = ""
	a.c.Exe = ""
	for name, body := range map[string]string{
		"serversettings.xml":           demoXML,
		"config_player.xml":            "<config><contentpackages><regularpackages><package path=\"LocalMods/Sonar/filelist.xml\"/></regularpackages></contentpackages></config>",
		"LocalMods/Sonar/filelist.xml": "<contentpackage name=\"深海声呐 · 模拟包\" modversion=\"1.2\"/>",
		"LocalMods/Map/filelist.xml":   "<contentpackage name=\"航线图 · 模拟包\" modversion=\"1.0\"/>",
		"Saves/Demo.save":              "simulation"} {
		p := filepath.Join(root, name)
		if _, e := os.Stat(p); os.IsNotExist(e) {
			os.MkdirAll(filepath.Dir(p), 0700)
			os.WriteFile(p, []byte(body), 0600)
		}
	}
	// Add missing sample fields to an existing 0.1 simulation without touching game files.
	if !a.demo {
		return
	}
	p := filepath.Join(root, "serversettings.xml")
	old, example := etree.NewDocument(), etree.NewDocument()
	if old.ReadFromFile(p) != nil || old.Root() == nil || example.ReadFromString(demoXML) != nil {
		return
	}
	changed := false
	for _, v := range example.Root().Attr {
		if old.Root().SelectAttr(v.Key) == nil {
			old.Root().CreateAttr(v.Key, v.Value)
			changed = true
		}
	}
	if old.Root().SelectElement("campaignsettings") == nil {
		old.Root().AddChild(example.Root().SelectElement("campaignsettings").Copy())
		changed = true
	}
	if changed {
		if b, e := old.WriteToBytes(); e == nil {
			atomicWrite(p, b)
		}
	}
}
func xmlFile(name string) (*etree.Document, string, error) {
	d := etree.NewDocument()
	if a.c.Root == "" {
		return d, "", errors.New("请先设置服务端根目录")
	}
	b, e := os.ReadFile(filepath.Join(a.c.Root, name))
	if e != nil {
		return d, "", e
	}
	if e = d.ReadFromBytes(b); e != nil || d.Root() == nil {
		return d, "", errors.New("配置 XML 无法解析")
	}
	return d, digest(b), nil
}
func commit(name string, d *etree.Document, h string) error {
	if !idle() {
		return locked
	}
	p := filepath.Join(a.c.Root, name)
	b, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	if digest(b) != h {
		return errors.New("配置已变化，请刷新后重试")
	}
	out, e := d.WriteToBytes()
	if e != nil {
		return e
	}
	if e = os.MkdirAll("data/config-backups", 0700); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join("data/config-backups", stamp()+"-"+name), b, 0600); e != nil {
		return e
	}
	return atomicWrite(p, out)
}
func readSecret() {
	d, _, e := xmlFile("serversettings.xml")
	if e == nil {
		for _, v := range d.Root().Attr {
			if strings.EqualFold(v.Key, "password") {
				a.game.secret = v.Value
			}
		}
	}
}
func settings(q Request) (any, error) {
	const file = "serversettings.xml"
	d, h, e := xmlFile(file)
	if e != nil {
		return nil, e
	}
	fields := map[string]string{}
	ports := map[string]string{}
	nodes := []*etree.Element{d.Root()}
	for _, child := range d.Root().ChildElements() {
		if strings.EqualFold(child.Tag, "campaignsettings") {
			nodes = append(nodes, child)
			break
		}
	}
	for _, node := range nodes {
		for i := range node.Attr {
			v := &node.Attr[i]
			field := v.Key
			if node != d.Root() {
				field = "campaign_" + field
			}
			k := strings.ToLower(v.Key)
			if k != "password" && k != "banafterwrongpassword" && k != "maxpasswordretriesbeforeban" && secretRE.MatchString(k) {
				continue
			}
			if s, ok := q.Fields[field]; ok && q.Op == "settings.save" {
				if len(s) > 4096 || strings.ContainsRune(s, 0) {
					return nil, errInvalid
				}
				if e := validateNumber(field, s); e != nil {
					return nil, e
				}
				spec, known := fieldSpecs[strings.ToLower(field)]
				if (spec.Type == "bool" || !known) && (strings.EqualFold(v.Value, "true") || strings.EqualFold(v.Value, "false")) && s != "True" && s != "False" {
					return nil, errInvalid
				}
				v.Value = s
			}
			if k == "port" || k == "queryport" {
				ports[k] = strings.TrimLeft(v.Value, "+0")
			}
			fields[field] = v.Value
			if k == "password" {
				fields[field] = ""
			}
		}
	}
	if q.Op == "settings.save" {
		if ports["port"] != "" && ports["port"] == ports["queryport"] {
			return nil, errors.New("两个端口不可相同")
		}
		return true, commit(file, d, q.Hash)
	}
	return J{"fields": fields, "hash": h}, nil
}

type Mod struct {
	Name, Path, Version, ID, Side string
	Modified, Installed           int64
	Present, Local                bool
	Fingerprint                   string
	Warnings                      []string
}

func attr(el *etree.Element, k string) string {
	for _, v := range el.Attr {
		if strings.EqualFold(v.Key, k) {
			return v.Value
		}
	}
	return ""
}
func localMods() string { return filepath.Join(a.c.Root, "LocalMods") }
func mods(q Request) (any, error) {
	const file = "config_player.xml"
	d, h, e := xmlFile(file)
	if e != nil {
		return nil, e
	}
	reg := d.FindElement("//regularpackages")
	if reg == nil {
		return nil, errors.New("未找到 regularpackages，未改写配置")
	}
	items := map[string]*Mod{}
	order := []string{}
	seen := map[string]string{}
	for ix, root := range []string{localMods(), a.c.Mods} {
		if root == "" || ix > 0 && strings.EqualFold(root, localMods()) {
			continue
		}
		dirs, _ := os.ReadDir(root)
		for _, dir := range dirs {
			if !dir.IsDir() || strings.HasPrefix(dir.Name(), ".stage-") || strings.HasPrefix(dir.Name(), ".incoming-") {
				continue
			}
			p := filepath.Join(root, dir.Name(), "filelist.xml")
			doc := etree.NewDocument()
			if doc.ReadFromFile(p) != nil || doc.Root() == nil || !strings.EqualFold(doc.Root().Tag, "contentpackage") {
				continue
			}
			el := doc.Root()
			if strings.EqualFold(attr(el, "corepackage"), "true") {
				continue
			}
			id := attr(el, "steamworkshopid")
			m := &Mod{Name: attr(el, "name"), ID: id, Version: attr(el, "modversion"), Path: filepath.ToSlash(p), Present: true, Local: strings.EqualFold(root, localMods()), Warnings: []string{}}
			if st, e := os.Stat(p); e == nil {
				m.Modified = st.ModTime().Unix()
			}
			if numeric.MatchString(dir.Name()) {
				id = dir.Name()
				m.ID = id
			}
			if strings.HasPrefix(dir.Name(), "Workshop-") && numeric.MatchString(strings.TrimPrefix(dir.Name(), "Workshop-")) {
				id = strings.TrimPrefix(dir.Name(), "Workshop-")
				m.ID = id
			}
			if m.Name == "" {
				m.Name = dir.Name()
			}
			if strings.EqualFold(attr(el, "clientside"), "true") {
				m.Side = "客户端"
			} else if strings.EqualFold(attr(el, "serverside"), "true") {
				m.Side = "服务端"
			}
			if id != "" && id != "0" {
				if other := seen[id]; other != "" {
					items[other].Warnings = append(items[other].Warnings, "工坊 ID 重复")
					m.Warnings = append(m.Warnings, "工坊 ID 重复")
				}
				seen[id] = m.Path
			}
			if id == "0" {
				m.ID = ""
			}
			m.Fingerprint = modFingerprint(p)
			m.Installed = installedTime(m.Path, m.Fingerprint, attr(el, "installtime"))
			items[m.Path] = m
		}
	}
	for _, el := range reg.SelectElements("package") {
		p := filepath.FromSlash(attr(el, "path"))
		if !filepath.IsAbs(p) {
			p = filepath.Join(a.c.Root, p)
		}
		p = filepath.ToSlash(filepath.Clean(p))
		for key := range items {
			if strings.EqualFold(key, p) {
				p = key
				break
			}
		}
		if items[p] == nil {
			items[p] = &Mod{Name: filepath.Base(filepath.Dir(p)), ID: folderID(filepath.Base(filepath.Dir(p))), Path: p, Warnings: []string{"未扫描到，请核对工坊目录"}}
		}
		order = append(order, p)
	}
	deps := map[string][]string{}
	for _, m := range items {
		if !m.Present {
			continue
		}
		doc := etree.NewDocument()
		if doc.ReadFromFile(m.Path) != nil || doc.Root() == nil {
			continue
		}
		for _, el := range doc.Root().ChildElements() {
			if strings.EqualFold(el.Tag, "dependency") || strings.EqualFold(el.Tag, "requiredpackage") {
				id := attr(el, "steamworkshopid")
				if id == "" {
					id = attr(el, "id")
				}
				if id != "" && !slices.Contains(order, seen[id]) {
					m.Warnings = append(m.Warnings, "依赖未启用 "+id)
				}
				if seen[id] != "" {
					deps[m.Path] = append(deps[m.Path], seen[id])
				}
			}
		}
	}
	inspectOrder(items, order, deps)
	if q.Op == "mods.save" {
		used := map[string]bool{}
		for _, p := range q.Order {
			if items[p] == nil || used[p] {
				return nil, errors.New("预设中存在缺失或重复的模组")
			}
			used[p] = true
		}
		for _, el := range reg.SelectElements("package") {
			reg.RemoveChild(el)
		}
		for _, p := range q.Order {
			if rel, e := filepath.Rel(a.c.Root, p); e == nil && filepath.IsLocal(rel) {
				p = filepath.ToSlash(rel)
			}
			reg.CreateElement("package").CreateAttr("path", p)
		}
		return true, commit(file, d, q.Hash)
	}
	return J{"items": items, "order": order, "hash": h}, nil
}
func single(v string) bool {
	return filepath.IsLocal(v) && filepath.Base(v) == v && v != "." && !strings.ContainsAny(v, ":/\\")
}
func backupDir() string { return "data/backups" }
func saves() (any, error) {
	if a.c.Saves == "" {
		return nil, errors.New("请先设置战役存档目录")
	}
	dirs, e := os.ReadDir(a.c.Saves)
	if e != nil {
		return nil, e
	}
	out := []J{}
	for _, d := range dirs {
		if strings.EqualFold(filepath.Ext(d.Name()), ".save") {
			if i, e := d.Info(); e == nil {
				out = append(out, J{"name": d.Name(), "size": i.Size(), "time": i.ModTime().Unix()})
			}
		}
	}
	b, _ := os.ReadDir(backupDir())
	bs := []string{}
	for _, d := range b {
		if filepath.Ext(d.Name()) == ".zip" {
			bs = append(bs, d.Name())
		}
	}
	slices.Reverse(bs)
	return J{"files": out, "backups": bs}, nil
}
func backup() error {
	if !idle() {
		return locked
	}
	if a.c.Saves == "" {
		return errors.New("未配置存档目录")
	}
	dirs, e := os.ReadDir(a.c.Saves)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(backupDir(), 0700); e != nil {
		return e
	}
	p := filepath.Join(backupDir(), stamp()+".zip")
	f, e := os.Create(p + ".tmp")
	if e != nil {
		return e
	}
	defer os.Remove(p + ".tmp")
	defer f.Close()
	z := zip.NewWriter(f)
	count := 0
	for _, d := range dirs {
		if !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(d.Name()), ".save") {
			continue
		}
		b, e := os.ReadFile(filepath.Join(a.c.Saves, d.Name()))
		if e != nil {
			return e
		}
		w, e := z.Create(d.Name())
		if e != nil {
			return e
		}
		if _, e = w.Write(b); e != nil {
			return e
		}
		count++
	}
	if count == 0 {
		return errors.New("没有 .save 存档")
	}
	if e = z.Close(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(p+".tmp", p)
}
func restore(n string) error {
	if !idle() {
		return locked
	}
	if !single(n) || !strings.HasSuffix(n, ".zip") || a.c.Saves == "" {
		return errInvalid
	}
	z, e := zip.OpenReader(filepath.Join(backupDir(), n))
	if e != nil {
		return e
	}
	defer z.Close()
	all := map[string][]byte{}
	size := 0
	for _, v := range z.File {
		if !single(v.Name) || !strings.EqualFold(filepath.Ext(v.Name), ".save") {
			return errInvalid
		}
		r, e := v.Open()
		if e != nil {
			return e
		}
		b, e := io.ReadAll(io.LimitReader(r, 256<<20))
		r.Close()
		size += len(b)
		if e != nil || len(b) >= 256<<20 || size > 512<<20 {
			return errInvalid
		}
		all[v.Name] = b
	}
	if len(all) == 0 {
		return errInvalid
	}
	v, e := saves()
	if e != nil {
		return e
	}
	if len(v.(J)["files"].([]J)) > 0 {
		if e = backup(); e != nil {
			return e
		}
	}
	for k, b := range all {
		if e = atomicWrite(filepath.Join(a.c.Saves, k), b); e != nil {
			return e
		}
	}
	return nil
}
func download(w http.ResponseWriter, r *http.Request) {
	n := r.URL.Query().Get("name")
	if !single(n) {
		http.Error(w, "name", 400)
		return
	}
	p := filepath.Join(backupDir(), n)
	if strings.EqualFold(filepath.Ext(n), ".save") && a.c.Saves != "" {
		p = filepath.Join(a.c.Saves, n)
	} else if filepath.Ext(n) != ".zip" {
		http.Error(w, "name", 400)
		return
	}
	w.Header().Set("Content-Disposition", "attachment")
	a.Unlock()
	defer a.Lock()
	http.ServeFile(w, r, p)
}

var safeName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,80}$")

func upload(w http.ResponseWriter, r *http.Request) error {
	name := r.URL.Query().Get("name")
	if !safeName.MatchString(name) || a.c.Root == "" {
		return errors.New("安装文件夹仅支持字母、数字、横线及下划线")
	}
	if !idle() {
		return locked
	}
	a.busy = "上传模组"
	root := localMods()
	a.Unlock()
	defer func() { a.Lock(); a.busy = "" }()
	if e := os.MkdirAll(root, 0700); e != nil {
		return e
	}
	dir, e := os.MkdirTemp(root, ".incoming-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "upload.zip")
	f, e := os.Create(p)
	if e != nil {
		return e
	}
	_, e = io.Copy(f, http.MaxBytesReader(w, r.Body, 512<<20))
	f.Close()
	if e != nil {
		return e
	}
	sub := filepath.Join(dir, "files")
	if e = unzip(p, sub); e != nil {
		return e
	}
	if _, e = os.Stat(filepath.Join(sub, "abyss-pack.json")); e == nil {
		return importPack(root, sub, name)
	}
	if _, e = os.Stat(filepath.Join(sub, "filelist.xml")); e != nil {
		children, _ := os.ReadDir(sub)
		if len(children) != 1 {
			return errInvalid
		}
		sub = filepath.Join(sub, children[0].Name())
	}
	if e = etree.NewDocument().ReadFromFile(filepath.Join(sub, "filelist.xml")); e != nil {
		return errors.New("找不到有效 filelist.xml")
	}
	return os.Rename(sub, filepath.Join(root, name))
}
func unzip(p, dir string) error {
	z, e := zip.OpenReader(p)
	if e != nil {
		return e
	}
	defer z.Close()
	var size uint64
	if len(z.File) > 20000 {
		return errInvalid
	}
	for _, v := range z.File {
		if !filepath.IsLocal(v.Name) || strings.Contains(v.Name, ":") || v.Mode()&os.ModeSymlink != 0 || v.UncompressedSize64 > 1<<30 {
			return errInvalid
		}
		size += v.UncompressedSize64
		if size > 2<<30 {
			return errInvalid
		}
		if v.FileInfo().IsDir() {
			continue
		}
		dst := filepath.Join(dir, v.Name)
		if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
			return e
		}
		in, e := v.Open()
		if e != nil {
			return e
		}
		out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			in.Close()
			return e
		}
		_, e = io.Copy(out, in)
		in.Close()
		closeErr := out.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
