package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Paths struct{ Root, Exe, Steam, Workshop, Mods, Saves, Logs string }

func paths(c Config) Paths { return Paths{c.Root, c.Exe, c.Steam, c.Workshop, c.Mods, c.Saves, c.Logs} }
func (p Paths) apply(c *Config) {
	c.Root = p.Root
	c.Exe = p.Exe
	c.Steam = p.Steam
	c.Workshop = p.Workshop
	c.Mods = p.Mods
	c.Logs = p.Logs
	c.Saves = p.Saves
}
func cleanPath(s string) string {
	s = strings.Trim(strings.TrimSpace(s), "\"")
	if s == "" {
		return ""
	}
	return filepath.Clean(s)
}
func (p Paths) resolve() Paths {
	for _, v := range []*string{&p.Root, &p.Steam, &p.Workshop, &p.Exe, &p.Mods, &p.Saves, &p.Logs} {
		*v = cleanPath(*v)
	}
	if strings.EqualFold(filepath.Base(p.Root), "DedicatedServer.exe") {
		p.Root = filepath.Dir(p.Root)
	}
	if p.Steam == "" {
		for cur := p.Root; filepath.IsAbs(cur) && !strings.HasPrefix(cur, "\\"); cur = filepath.Dir(cur) {
			candidate := filepath.Join(cur, "steamcmd.exe")
			if isExe(candidate, "steamcmd.exe") {
				p.Steam = candidate
				break
			}
			if cur == filepath.Dir(cur) {
				break
			}
		}
		if p.Steam == "" && os.Getenv("STEAMCMD_DIR") != "" {
			candidate := filepath.Join(os.Getenv("STEAMCMD_DIR"), "steamcmd.exe")
			if isExe(candidate, "steamcmd.exe") {
				p.Steam = candidate
			}
		}
	}
	if p.Steam != "" {
		if !strings.EqualFold(filepath.Base(p.Steam), "steamcmd.exe") {
			p.Steam = filepath.Join(p.Steam, "steamcmd.exe")
		}
		base := filepath.Dir(p.Steam)
		if p.Root == "" {
			p.Root = filepath.Join(base, "steamapps", "common", "Barotrauma Dedicated Server")
		}
		if p.Workshop == "" {
			p.Workshop = filepath.Join(base, "steamapps", "workshop", "content", "602960")
		}
	}
	return p
}
func (p Paths) validate() error {
	for _, s := range []string{p.Root, p.Exe, p.Steam, p.Workshop, p.Mods, p.Saves, p.Logs} {
		if s != "" && (!filepath.IsAbs(s) || strings.HasPrefix(s, "\\")) {
			return errors.New("请使用本机绝对路径 " + s)
		}
	}
	for _, s := range []string{p.Root, p.Mods, p.Saves, p.Logs} {
		if s != "" {
			i, e := os.Stat(s)
			if e != nil || !i.IsDir() {
				return errors.New("目录不存在 " + s)
			}
		}
	}
	if p.Root != "" && !isExe(filepath.Join(p.Root, "DedicatedServer.exe"), "DedicatedServer.exe") {
		return errors.New("服务端根目录中未找到 DedicatedServer.exe")
	}
	if p.Exe != "" && !isExe(p.Exe, "DedicatedServer.exe") || p.Steam != "" && !isExe(p.Steam, "steamcmd.exe") {
		return errors.New("程序路径无效，请核对 SteamCMD 和自定义启动程序")
	}
	if p.Workshop != "" {
		if i, e := os.Stat(p.Workshop); e == nil && !i.IsDir() {
			return errors.New("工坊目录不能是文件")
		}
	}
	return nil
}
func configuredPaths() (Paths, bool) {
	var draft *Paths
	if load("draftPaths", &draft) == nil && draft != nil {
		return *draft, true
	}
	return paths(a.c), false
}
func savePaths(c Config) (string, error) {
	p := paths(c).resolve()
	if a.demo {
		return "已保存模拟路径草稿，模拟进程仍使用隔离目录", save("draftPaths", p)
	}
	if e := p.validate(); e != nil {
		return "", e
	}
	if a.busy != "" {
		return "", locked
	}
	if a.game.cmd != nil || !a.game.next.IsZero() {
		return "已保存，下一次开服前切换路径", save("draftPaths", p)
	}
	return "已保存服务端路径", applyPaths(p)
}
func applyPaths(p Paths) error {
	c := a.c
	p.apply(&c)
	if e := save("config", c); e != nil {
		return e
	}
	if a.c.Saves != c.Saves {
		a.watcher = nil
		if c.Saves != "" && c.AutoBackup {
			a.watcher = loadCampaignWatch(c)
			if a.watcher.Known == nil {
				if files, e := scanCampaigns(c); e == nil {
					a.watcher.baseline(files)
				}
			}
		}
	}
	a.c = c
	if a.work != nil && a.work.key != workshopKey(c) {
		a.work = nil
	}
	a.ep = epStatus{}
	a.progress = nil
	return save("draftPaths", nil)
}
func activatePaths() error {
	if a.demo {
		return nil
	}
	if p, pending := configuredPaths(); pending {
		if e := p.validate(); e != nil {
			return e
		}
		return applyPaths(p)
	}
	return nil
}
func workshopPath(c Config) string {
	if c.Workshop != "" {
		return c.Workshop
	}
	if c.Steam == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(c.Steam), "steamapps", "workshop", "content", "602960")
}
func folderID(name string) string {
	id := strings.TrimPrefix(name, "Workshop-")
	if numeric.MatchString(id) {
		return id
	}
	return ""
}
func modTarget(root, id string) string {
	direct := filepath.Join(root, id)
	legacy := filepath.Join(root, "Workshop-"+id)
	if _, e := os.Stat(direct); os.IsNotExist(e) {
		if _, e = os.Stat(legacy); e == nil {
			return legacy
		}
	}
	return direct
}
func cached(c Config) ([]string, error) {
	root := workshopPath(c)
	if root == "" {
		return nil, errors.New("请先设置 SteamCMD 或工坊目录")
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return nil, e
	}
	ids := []string{}
	for _, d := range entries {
		if !d.IsDir() || !numeric.MatchString(d.Name()) {
			continue
		}
		if _, e = os.Stat(filepath.Join(root, d.Name(), "filelist.xml")); e == nil {
			ids = append(ids, d.Name())
		}
	}
	slices.Sort(ids)
	return ids, nil
}
