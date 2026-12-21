package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/beevik/etree"
)

const linux = runtime.GOOS == "linux"

type Paths struct{ Root, Exe, Steam, Workshop, Mods, Saves, Logs, DataHome, ConfigDir, SteamLibrary string }

func paths(c Config) Paths {
	return Paths{c.Root, c.Exe, c.Steam, c.Workshop, c.Mods, c.Saves, c.Logs, c.DataHome, c.ConfigDir, c.SteamLibrary}
}
func (p Paths) apply(c *Config) {
	c.Root = p.Root
	c.Exe = p.Exe
	c.Steam = p.Steam
	c.Workshop = p.Workshop
	c.Mods = p.Mods
	c.Logs = p.Logs
	c.Saves = p.Saves
	c.DataHome, c.ConfigDir, c.SteamLibrary = p.DataHome, p.ConfigDir, p.SteamLibrary
}
func cleanPath(s string) string {
	s = strings.Trim(strings.TrimSpace(s), "\"")
	if s == "" {
		return ""
	}
	return filepath.Clean(s)
}
func pathKey(s string) string {
	if linux {
		return s
	}
	return strings.ToLower(s)
}
func samePath(x, y string) bool {
	if linux {
		return x == y
	}
	return strings.EqualFold(x, y)
}

func makePrivateDir(dir string) error {
	if err := checkNewPath(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if reparse(dir) {
		return errors.New("拒绝使用链接目录 " + dir)
	}
	return nil
}

func dataHome(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if home := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(home) {
		return filepath.Clean(home)
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		return filepath.Join(home, ".local", "share")
	}
	return ""
}
func gameData(home string) string {
	return filepath.Join(home, "Daedalic Entertainment GmbH", "Barotrauma")
}

func configPath(c Config, name string) string {
	dir := c.Root
	if c.ConfigDir != "" {
		dir = c.ConfigDir
	}
	path := filepath.Join(dir, name)
	if linux && c.ConfigDir == "" && c.DataHome != "" {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			other := filepath.Join(gameData(c.DataHome), name)
			if _, e := os.Lstat(other); e == nil {
				return other
			}
		}
	}
	return path
}

func readConfigFile(c Config, name string) ([]byte, error) {
	p := configPath(c, name)
	if err := checkNewPath(p); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(p); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, errors.New("配置路径必须是普通文件 " + p)
	}
	return os.ReadFile(p)
}

func isSteam(p string) bool {
	for _, name := range steamNames {
		if isExe(p, name) {
			return true
		}
	}
	return false
}
func steamIn(dir string) string {
	for _, name := range steamNames {
		if candidate := filepath.Join(dir, name); isExe(candidate, name) {
			return candidate
		}
	}
	return ""
}
func systemSteam(exe string) bool {
	return linux && (strings.HasPrefix(exe, "/usr/") || strings.HasPrefix(exe, "/bin/"))
}
func steamBase(steam, library string) string {
	if library != "" {
		return library
	}
	if systemSteam(steam) {
		home, _ := os.UserHomeDir()
		for _, dir := range []string{filepath.Join(home, ".local", "share", "Steam"), filepath.Join(home, ".steam", "steamcmd"), filepath.Join(home, "Steam")} {
			if st, err := os.Stat(filepath.Join(dir, "steamapps")); err == nil && st.IsDir() && !reparse(dir) {
				return dir
			}
		}
		return ""
	}
	if steam != "" {
		return filepath.Dir(steam)
	}
	return ""
}

func (p Paths) resolve() Paths {
	for _, v := range []*string{&p.Root, &p.Steam, &p.Workshop, &p.Exe, &p.Mods, &p.Saves, &p.Logs, &p.ConfigDir, &p.DataHome, &p.SteamLibrary} {
		*v = cleanPath(*v)
	}
	if samePath(filepath.Base(p.Root), serverName) {
		if st, err := os.Stat(p.Root); err != nil || !st.IsDir() {
			p.Root = filepath.Dir(p.Root)
		}
	}
	if p.Steam == "" {
		for cur := p.Root; filepath.IsAbs(cur) && !strings.HasPrefix(cur, "\\"); cur = filepath.Dir(cur) {
			p.Steam = steamIn(cur)
			if p.Steam != "" || cur == filepath.Dir(cur) {
				break
			}
		}
		if p.Steam == "" && os.Getenv("STEAMCMD_DIR") != "" {
			p.Steam = steamIn(os.Getenv("STEAMCMD_DIR"))
		}
	} else if st, err := os.Stat(p.Steam); err == nil && st.IsDir() {
		dir := p.Steam
		if p.Steam = steamIn(dir); p.Steam == "" {
			p.Steam = filepath.Join(dir, steamName)
		}
	}
	if base := steamBase(p.Steam, p.SteamLibrary); base != "" {
		if p.Root == "" {
			p.Root = filepath.Join(base, "steamapps", "common", "Barotrauma Dedicated Server")
		}
		if p.Workshop == "" {
			p.Workshop = filepath.Join(base, "steamapps", "workshop", "content", "602960")
		}
	}
	if linux && p.Root != "" {
		p.DataHome = dataHome(p.DataHome)
		if filepath.IsAbs(p.DataHome) {
			dir := gameData(p.DataHome)
			if p.Saves == "" {
				p.Saves = filepath.Join(dir, "Multiplayer")
				var c Config
				p.apply(&c)
				if b, err := readConfigFile(c, "config_player.xml"); err == nil {
					doc := etree.NewDocument()
					if doc.ReadFromBytes(b) == nil && doc.Root() != nil {
						if save := attr(doc.Root(), "savepath"); save != "" {
							if !filepath.IsAbs(save) {
								save = filepath.Join(c.Root, save)
							}
							p.Saves = filepath.Join(save, "Multiplayer")
						}
					}
				}
			}
			if p.Mods == "" {
				candidate := filepath.Join(dir, "WorkshopMods", "Installed")
				if st, err := os.Stat(candidate); err == nil && st.IsDir() && !reparse(candidate) {
					p.Mods = candidate
				}
			}
		}
	}
	return p
}
func (p Paths) defaultSaves() bool {
	return linux && filepath.IsAbs(p.DataHome) && p.Saves == filepath.Join(gameData(p.DataHome), "Multiplayer")
}
func (p Paths) locations() []string {
	return []string{p.Root, p.Exe, p.Steam, p.Workshop, p.Mods, p.Saves, p.Logs, p.ConfigDir, p.DataHome, p.SteamLibrary}
}
func (p Paths) validate() error {
	for _, s := range p.locations() {
		if s == "" {
			continue
		}
		if !filepath.IsAbs(s) || strings.HasPrefix(s, "\\") {
			return errors.New("请使用本机绝对路径 " + s)
		}
		if err := checkNewPath(s); err != nil {
			return err
		}
	}
	for _, s := range []string{p.Root, p.Mods, p.Saves, p.Logs, p.ConfigDir, p.SteamLibrary} {
		if s != "" {
			i, e := os.Stat(s)
			if os.IsNotExist(e) && s == p.Saves && p.defaultSaves() {
				continue
			}
			if e != nil || !i.IsDir() || reparse(s) {
				return errors.New("目录不存在或不可用 " + s)
			}
		}
	}
	if p.Root != "" && !isExe(filepath.Join(p.Root, serverName), serverName) {
		return errors.New("服务端根目录中未找到可执行的 " + serverName)
	}
	if p.Exe != "" && !isExe(p.Exe, serverName) || p.Steam != "" && !isSteam(p.Steam) {
		return errors.New("程序路径无效，请核对 SteamCMD 和自定义启动程序的文件名及执行权限")
	}
	for _, dir := range []string{p.Workshop, p.DataHome} {
		if dir != "" {
			if i, e := os.Stat(dir); e == nil && !i.IsDir() {
				return errors.New("目录不能是文件 " + dir)
			}
		}
	}
	if p.Workshop != "" && (samePath(p.Workshop, filepath.Join(p.Root, "LocalMods")) || samePath(p.Workshop, p.Mods)) {
		return errors.New("工坊下载目录应与游戏加载的模组目录分开")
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
	if p.defaultSaves() {
		if e := makePrivateDir(p.Saves); e != nil {
			return e
		}
	}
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
	base := steamBase(c.Steam, c.SteamLibrary)
	if base == "" {
		return ""
	}
	return filepath.Join(base, "steamapps", "workshop", "content", "602960")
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
	if err := checkNewPath(root); err != nil {
		return nil, err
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
		if !reparse(filepath.Join(root, d.Name(), "filelist.xml")) {
			ids = append(ids, d.Name())
		}
	}
	slices.Sort(ids)
	return ids, nil
}
