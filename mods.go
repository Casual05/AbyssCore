package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"
	"golang.org/x/sys/windows"
)

type WorkshopItem struct {
	Publishedfileid, Title  string
	Time_updated            int64
	Consumer_app_id, Result int
}
type ModProgress struct {
	Phase                                         string
	Total, Done, Skipped, Updated, PendingInstall int
	Unverified                                    []string
	Failed                                        []string
}

func operation(op string) string {
	if op == "rollback" {
		return "回滚"
	}
	if op == "sync" {
		return "同步"
	}
	return "更新"
}

func modFingerprint(p string) string {
	st, e := os.Stat(p)
	if e != nil {
		return ""
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return ""
	}
	return digest(append(b, []byte(strconv.FormatInt(st.ModTime().UnixNano(), 10))...))
}

type modReceipt struct {
	Fingerprint string
	Timestamp   int64
}

func receiptKey(p string) string {
	return "workshop-" + digest([]byte(strings.ToLower(filepath.Clean(p))))
}

func installedTime(p, fp, raw string) int64 {
	var r modReceipt
	if fp != "" && load(receiptKey(p), &r) == nil && r.Fingerprint == fp && r.Timestamp > 0 {
		return r.Timestamp
	}
	return parseInstalled(raw)
}

var gameDate = regexp.MustCompile(`^(\d{4})Y (\d\d)M (\d\d)D (\d\d)HR (\d\d)MIN (\d\d)SEC UTC(?:([+-])(\d\d?)(?::(\d\d))?)?$`)

func parseInstalled(raw string) int64 {
	if n, e := strconv.ParseInt(raw, 10, 64); e == nil && n > 0 && n <= time.Now().Unix()+300 {
		return n
	}
	m := gameDate.FindStringSubmatch(raw)
	if m == nil {
		return 0
	}
	num := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
	offset := num(8)*3600 + num(9)*60
	if m[7] == "-" {
		offset = -offset
	}
	t, e := time.ParseInLocation("2006Y 01M 02D 15HR 04MIN 05SEC", strings.Split(raw, " UTC")[0], time.FixedZone("", offset))
	if e != nil || t.After(time.Now().Add(5*time.Minute)) {
		return 0
	}
	return t.Unix()
}

func reparse(p string) bool {
	u, e := windows.UTF16PtrFromString(p)
	if e != nil {
		return true
	}
	a, e := windows.GetFileAttributes(u)
	return e != nil || a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// A delete is a same-volume move out of the game's search path. Never
// accept a destination or an arbitrary filesystem path from the browser.
func deleteMod(q Request) error {
	if !idle() {
		return locked
	}
	v, e := mods(Request{})
	if e != nil {
		return e
	}
	view := v.(J)
	m := view["items"].(map[string]*Mod)[q.Value]
	if m == nil || !m.Present || q.Hash != view["hash"] || q.Name == "" || m.Fingerprint != q.Name {
		return errors.New("模组或配置已变化，请刷新后重试")
	}
	src := filepath.Dir(m.Path)
	base := localMods()
	if !m.Local {
		base = a.c.Mods
	}
	if base == "" || !strings.EqualFold(filepath.Dir(src), base) || reparse(base) || reparse(src) || reparse(m.Path) {
		return errInvalid
	}
	d, h, e := xmlFile("config_player.xml")
	if e != nil {
		return e
	}
	if h != q.Hash {
		return errors.New("启用配置已变化，请刷新")
	}
	for _, path := range view["order"].([]string) {
		if strings.EqualFold(m.Path, path) {
			return errors.New("启用中的模组不能删除")
		}
	}
	for _, el := range d.FindElements("//*[@path]") {
		p := attr(el, "path")
		if !filepath.IsAbs(p) {
			p = filepath.Join(a.c.Root, p)
		}
		if rel, e := filepath.Rel(src, p); e == nil && filepath.IsLocal(rel) {
			return errors.New("仍在使用，请先取消启用并保存加载顺序")
		}
		x, ex := os.Stat(p)
		y, ey := os.Stat(m.Path)
		if ex == nil && ey == nil && os.SameFile(x, y) {
			return errors.New("该模组仍在使用")
		}
	}
	trash := filepath.Join(a.c.Root, ".abyss-trash")
	if !m.Local {
		trash = filepath.Join(base, ".abyss-trash")
	}
	if e = os.MkdirAll(trash, 0700); e != nil {
		return e
	}
	if reparse(trash) {
		return errInvalid
	}
	return os.Rename(src, filepath.Join(trash, stamp()+"-"+filepath.Base(src)))
}

func fetchWorkshop(ids []string) ([]WorkshopItem, error) {
	v, e := workshopInfo(Request{Op: "check", Order: ids})
	if e != nil {
		return nil, e
	}
	return v.([]WorkshopItem), nil
}

func manifest(path, id string) (string, int64, error) {
	p := filepath.Join(path, "filelist.xml")
	d := etree.NewDocument()
	if d.ReadFromFile(p) != nil || d.Root() == nil || !strings.EqualFold(d.Root().Tag, "contentpackage") || strings.EqualFold(attr(d.Root(), "corepackage"), "true") {
		return "", 0, errors.New("模组清单无效")
	}
	if got := attr(d.Root(), "steamworkshopid"); got != "" && got != "0" && got != id {
		return "", 0, errors.New("工坊 ID 不匹配")
	}
	fp := modFingerprint(p)
	if fp == "" {
		return "", 0, errors.New("无法核对清单")
	}
	return fp, installedTime(p, fp, attr(d.Root(), "installtime")), nil
}

// Read only WorkshopItemsInstalled. Details for an available update
// must never be mistaken for the version already in Steam's cache.
var acfTokens = regexp.MustCompile(`"([^"]*)"|[{}]`)

func cacheTimes(root string) map[string]int64 {
	out := map[string]int64{}
	if filepath.Base(root) != "602960" {
		return out
	}
	f, e := os.Open(filepath.Join(filepath.Dir(filepath.Dir(root)), "appworkshop_602960.acf"))
	if e != nil {
		return out
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 16<<20))
	if e != nil {
		return out
	}
	stack := []string{}
	key := ""
	for _, m := range acfTokens.FindAllStringSubmatch(string(b), -1) {
		switch m[0] {
		case "{":
			stack = append(stack, key)
			key = ""
		case "}":
			if len(stack) == 0 {
				return nil
			}
			stack = stack[:len(stack)-1]
			key = ""
		default:
			if key == "" {
				key = m[1]
				continue
			}
			if len(stack) == 3 && strings.EqualFold(stack[1], "WorkshopItemsInstalled") && strings.EqualFold(key, "timeupdated") {
				out[stack[2]], _ = strconv.ParseInt(m[1], 10, 64)
			}
			key = ""
		}
	}
	if len(stack) != 0 {
		return nil
	}
	return out
}

func samePackage(src, dst string) bool {
	// Local-only config files may be present. Do not replace them just
	// because a previous release did not yet write installation receipts.
	return filepath.WalkDir(src, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return errInvalid
		}
		rel, e := filepath.Rel(src, p)
		if e != nil {
			return e
		}
		a, e := os.Open(p)
		if e != nil {
			return e
		}
		defer a.Close()
		b, e := os.Open(filepath.Join(dst, rel))
		if e != nil {
			return e
		}
		defer b.Close()
		x, y := make([]byte, 64<<10), make([]byte, 64<<10)
		for {
			n, ex := io.ReadFull(a, x)
			k, ey := io.ReadFull(b, y)
			if n != k || !bytes.Equal(x[:n], y[:k]) || ex != ey {
				return errInvalid
			}
			if ex == io.EOF || ex == io.ErrUnexpectedEOF {
				return nil
			}
			if ex != nil {
				return ex
			}
		}
	}) == nil
}

func recordVersion(dir string, ts int64) error {
	if ts <= 0 {
		return nil
	}
	p := filepath.Join(dir, "filelist.xml")
	return save(receiptKey(p), modReceipt{modFingerprint(p), ts})
}

func installPackage(root, dst, src, bak, id string, ts int64) (bool, error) {
	if _, _, e := manifest(src, id); e != nil {
		return false, e
	}
	if samePackage(src, dst) {
		return true, recordVersion(dst, ts)
	}
	tmp, e := os.MkdirTemp(root, ".stage-")
	if e != nil {
		return false, e
	}
	defer os.RemoveAll(tmp)
	if e = os.CopyFS(tmp, os.DirFS(src)); e != nil {
		return false, e
	}
	if _, _, e = manifest(tmp, id); e != nil {
		return false, e
	}
	if _, e = os.Stat(bak); e == nil {
		if e = os.Rename(bak, bak+"-"+stamp()); e != nil {
			return false, e
		}
	} else if !os.IsNotExist(e) {
		return false, e
	}
	if e = swapMod(dst, tmp, bak); e != nil {
		return false, e
	}
	return false, recordVersion(dst, ts)
}

var itemResult = regexp.MustCompile(`(?i)(success\.\s+downloaded|error!\s+download) item\s+(\d+)\b`)

type steamRunner func(func(string), ...string) error

func maintainMods(c Config, q Request, run steamRunner, fetch func([]string) ([]WorkshopItem, error)) {
	root := filepath.Join(c.Root, "LocalMods")
	cache := workshopPath(c)
	steamCache := workshopPath(Config{Steam: c.Steam})
	backups := filepath.Join(c.Root, ".abyss-backups")
	progress := ModProgress{Total: len(q.Order)}
	publish := func(phase string) {
		progress.Phase = phase
		v := progress
		v.Failed = slices.Clone(progress.Failed)
		v.Unverified = slices.Clone(progress.Unverified)
		a.Lock()
		a.progress = &v
		a.Unlock()
	}
	finish := func(id string, skip bool, e error) {
		progress.Done++
		if e != nil {
			progress.Failed = append(progress.Failed, id+" · "+e.Error())
		} else if skip {
			progress.Skipped++
		} else {
			progress.Updated++
		}
		publish(progress.Phase)
	}
	defer func() {
		publish("已完成")
		a.Lock()
		defer a.Unlock()
		event("工坊", fmt.Sprintf("模组%s完成%d/%d，%d个模组%s失败", operation(q.Op), progress.Done-len(progress.Failed), progress.Total, len(progress.Failed), operation(q.Op)))
	}()
	for _, dir := range []string{root, backups} {
		if e := os.MkdirAll(dir, 0700); e != nil || reparse(dir) {
			for _, id := range q.Order {
				finish(id, false, errors.New("无法安全访问模组或备份目录"))
			}
			return
		}
	}
	targets := map[string]string{}
	dirs, _ := os.ReadDir(root)
	for _, dir := range dirs {
		if !dir.IsDir() || strings.HasPrefix(dir.Name(), ".") {
			continue
		}
		path := filepath.Join(root, dir.Name())
		id := folderID(dir.Name())
		if id == "" {
			d := etree.NewDocument()
			if d.ReadFromFile(filepath.Join(path, "filelist.xml")) != nil || d.Root() == nil {
				continue
			}
			id = attr(d.Root(), "steamworkshopid")
		}
		if _, found := targets[id]; found {
			targets[id] = ""
		} else {
			targets[id] = path
		}
	}
	for _, id := range q.Order {
		if _, ok := targets[id]; !ok {
			targets[id] = modTarget(root, id)
		}
	}
	times := cacheTimes(cache)
	remote := map[string]int64{}
	if q.Op == "workshop" {
		for i := 0; i < len(q.Order); i += 100 {
			publish(fmt.Sprintf("检查工坊版本 %d/%d", i, len(q.Order)))
			rows, e := fetch(q.Order[i:min(i+100, len(q.Order))])
			if e != nil {
				break
			}
			for _, r := range rows {
				if r.Result == 1 && r.Consumer_app_id == 602960 && r.Time_updated > 0 {
					remote[r.Publishedfileid] = r.Time_updated
				} else {
					remote[r.Publishedfileid] = -1
				}
			}
		}
	}
	publish("比对本地与缓存")
	need := []string{}
	install := func(id, base string, ts int64) {
		skip, e := installPackage(root, targets[id], filepath.Join(base, id), filepath.Join(backups, id), id, ts)
		finish(id, skip, e)
	}
	for _, id := range q.Order {
		dst := targets[id]
		if dst == "" {
			finish(id, false, errors.New("LocalMods 有多个同 ID 副本，请先处理重复项"))
			continue
		}
		bak := filepath.Join(backups, id)
		_, err := os.Lstat(dst)
		exists := !os.IsNotExist(err)
		if exists && reparse(dst) {
			finish(id, false, errInvalid)
			continue
		}
		if q.Op == "rollback" {
			if _, _, e := manifest(bak, id); e != nil {
				finish(id, false, e)
				continue
			}
			e := swapMod(dst, bak, bak+"-"+stamp())
			if e == nil {
				save(receiptKey(filepath.Join(dst, "filelist.xml")), nil)
			}
			finish(id, false, e)
			continue
		}
		src := filepath.Join(cache, id)
		_, cached, cacheErr := manifest(src, id)
		if times[id] > 0 {
			cached = times[id]
		}
		if q.Op == "sync" {
			install(id, cache, cached)
			continue
		}
		ts := remote[id]
		if ts < 0 {
			finish(id, false, errors.New("工坊项目不可用或不属于潜渊症"))
			continue
		}
		if exists {
			if ts == 0 {
				finish(id, false, errors.New("未能查询工坊版本，已保留原包"))
				continue
			}
			_, installed, e := manifest(dst, id)
			if e != nil {
				finish(id, false, e)
				continue
			}
			if installed == 0 && !q.VerifyUnknown {
				// A copied ZIP can have a new timestamp but old contents. Only
				// recognize it if a verified cache matches, or ask for a separate check.
				st, err := os.Stat(filepath.Join(dst, "filelist.xml"))
				if err == nil && st.ModTime().Unix() >= ts {
					if cacheErr == nil && cached >= ts && samePackage(src, dst) {
						finish(id, true, recordVersion(dst, ts))
					} else {
						progress.Unverified = append(progress.Unverified, id)
						finish(id, true, nil)
					}
					continue
				}
			}
			if installed >= ts {
				finish(id, true, nil)
				continue
			}
		}
		if ts > 0 && cacheErr == nil && cached >= ts {
			install(id, cache, ts)
			continue
		}
		need = append(need, id)
	}
	for i := 0; i < len(need); i += 32 {
		batch := need[i:min(i+32, len(need))]
		args := []string{"+login", "anonymous"}
		for _, id := range batch {
			args = append(args, "+workshop_download_item", "602960", id)
		}
		results := map[string]bool{}
		publish(fmt.Sprintf("SteamCMD 下载 %d/%d", i, len(need)))
		err := run(func(l string) {
			m := itemResult.FindStringSubmatch(l)
			if m == nil || !slices.Contains(batch, m[2]) {
				return
			}
			results[m[2]] = strings.HasPrefix(strings.ToLower(m[1]), "success")
			progress.PendingInstall = len(results)
			publish(fmt.Sprintf("SteamCMD 下载 %d/%d", i+len(results), len(need)))
		}, append(args, "+quit")...)
		publish("校验与安装")
		acf := cacheTimes(steamCache)
		for _, id := range batch {
			if _, seen := results[id]; seen {
				progress.PendingInstall--
			}
			if !results[id] {
				e := errors.New("SteamCMD 未确认下载成功")
				if err != nil {
					e = fmt.Errorf("下载失败 · %w", err)
				}
				finish(id, false, e)
				continue
			}
			ts := remote[id]
			if acf[id] > 0 && acf[id] < ts {
				finish(id, false, errors.New("Steam 缓存版本落后，已保留原包"))
				continue
			}
			if ts == 0 {
				ts = acf[id]
			}
			install(id, steamCache, ts)
		}
	}
}
