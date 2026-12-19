package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type epChange struct{ Name, Before, After string }
type epBackup struct {
	ID, Version, Hash string
	Changes           []epChange
	Pending           bool `json:",omitempty"`
	CreatedHTTP       bool
}

const epBackupDir = ".abyss-ep-backups"

func epKey(root string) string {
	return "ep-backup-" + digest([]byte(strings.ToLower(filepath.Clean(root))))
}
func lastEP(root string) (epBackup, error) {
	var b epBackup
	e := load(epKey(root), &b)
	return b, e
}
func epGuard(root string) error {
	b, e := lastEP(root)
	if e != nil {
		return e
	}
	if b.Pending {
		return errors.New("EP 安装中断，请先在面板设置中恢复 EP 备份")
	}
	return nil
}

func epTarget(c Config) (string, error) {
	if !filepath.IsAbs(c.Root) || !isExe(filepath.Join(c.Root, "DedicatedServer.exe"), "DedicatedServer.exe") {
		return "", errors.New("请先保存有效的游戏服务端根目录")
	}
	if c.Exe != "" && !strings.EqualFold(filepath.Clean(c.Exe), filepath.Join(c.Root, "DedicatedServer.exe")) {
		return "", errors.New("自定义启动程序不在游戏根目录，请先确认并切换到根目录启动器")
	}
	return c.Root, nil
}

// Check existing parents before creating a file, including junctions.
// All subsequent reads and writes are also confined by os.Root.
func epSafe(root, name string) error {
	if !filepath.IsLocal(name) {
		return errInvalid
	}
	p := root
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		p = filepath.Join(p, part)
		_, e := os.Lstat(p)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		if reparse(p) {
			return fmt.Errorf("拒绝通过链接写入 %s", name)
		}
	}
	return nil
}
func epRead(r *os.Root, name string) ([]byte, string, error) {
	if e := epSafe(r.Name(), name); e != nil {
		return nil, "", e
	}
	f, e := r.Open(name)
	if os.IsNotExist(e) {
		return nil, "", nil
	}
	if e != nil {
		return nil, "", e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > epMaxArchive {
		return nil, "", fmt.Errorf("无法安全备份 %s", name)
	}
	b, e := io.ReadAll(io.LimitReader(f, epMaxArchive+1))
	if e != nil || int64(len(b)) != st.Size() {
		return nil, "", fmt.Errorf("读取 %s 失败", name)
	}
	return b, digest(b), nil
}

func epWrite(r *os.Root, name string, b []byte) error {
	if e := epSafe(r.Name(), name); e != nil {
		return e
	}
	if e := r.MkdirAll(filepath.Dir(name), 0700); e != nil {
		return e
	}
	tmp := filepath.Join(filepath.Dir(name), ".ep-"+token()[:16]+".tmp")
	f, e := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer r.Remove(tmp)
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	// Windows filter drivers can reject handle-relative Rename. Use the
	// same-directory atomic replace used by settings, after rechecking both paths.
	if e = epSafe(r.Name(), tmp); e != nil {
		return e
	}
	if e = epSafe(r.Name(), name); e != nil {
		return e
	}
	return os.Rename(filepath.Join(r.Name(), tmp), filepath.Join(r.Name(), name))
}

func epChanges(r *os.Root, p epPackage) ([]epChange, error) {
	var changes []epChange
	for name, payload := range p.Files {
		if !epAllowed[name] {
			return nil, errInvalid
		}
		_, before, e := epRead(r, name)
		if e != nil {
			return nil, e
		}
		after := digest(payload)
		if before != after {
			changes = append(changes, epChange{name, before, after})
		}
	}
	// Write the main assembly last, so a failed dependency write does not
	// leave a new server assembly with old dependencies.
	slices.SortFunc(changes, func(a, b epChange) int {
		if a.Name == b.Name {
			return 0
		}
		if a.Name == epDLL {
			return 1
		}
		if b.Name == epDLL {
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return changes, nil
}

func epRestore(r *os.Root, b epBackup) error {
	if !single(b.ID) || len(b.Changes) == 0 {
		return errors.New("没有可用的 EP 备份")
	}
	// Check the complete rollback plan before touching any live file.
	for _, c := range b.Changes {
		if !epAllowed[c.Name] {
			return errInvalid
		}
		_, now, e := epRead(r, c.Name)
		if e != nil {
			return e
		}
		if now != c.Before && now != c.After {
			return fmt.Errorf("%s 已被其他程序修改，已停止回滚", c.Name)
		}
		if c.Before != "" {
			_, hash, e := epRead(r, filepath.Join(epBackupDir, b.ID, c.Name))
			if e != nil || hash != c.Before {
				return fmt.Errorf("备份缺失或已变化 · %s", c.Name)
			}
		}
	}
	b.Pending = true
	if e := save(epKey(r.Name()), b); e != nil {
		return e
	}
	for _, c := range b.Changes {
		_, now, e := epRead(r, c.Name)
		if e != nil {
			return e
		}
		if now == c.Before {
			continue
		}
		if now != c.After {
			return fmt.Errorf("%s 已变化，已中止恢复", c.Name)
		}
		if c.Before == "" {
			if e = r.Remove(c.Name); e != nil {
				return e
			}
		} else {
			original, hash, e := epRead(r, filepath.Join(epBackupDir, b.ID, c.Name))
			if e != nil || hash != c.Before {
				return errors.New("恢复时备份校验失败")
			}
			if e = epWrite(r, c.Name, original); e != nil {
				return e
			}
		}
	}
	for _, c := range b.Changes {
		if _, h, err := epRead(r, c.Name); err != nil || h != c.Before {
			return fmt.Errorf("恢复后文件校验失败 · %s", c.Name)
		}
	}
	if b.CreatedHTTP {
		// Remove only an empty directory that did not exist before installation.
		if info, err := r.Lstat("HttpContent"); err == nil && info.IsDir() && !reparse(filepath.Join(r.Name(), "HttpContent")) {
			_ = r.Remove("HttpContent")
		}
	}
	return save(epKey(r.Name()), nil)
}

func installEP(r *os.Root, p epPackage, hash string, write func(*os.Root, string, []byte) error) (epBackup, error) {
	var b epBackup
	root := r.Name()
	if e := epGuard(root); e != nil {
		return b, e
	}
	local, e := epVersion(filepath.Join(root, epDLL))
	if e != nil || local != p.Version || p.Version == "" {
		return b, errors.New("服务端和 EP 版本不匹配或无法确认，未覆盖文件")
	}
	changes, e := epChanges(r, p)
	if e != nil || len(changes) == 0 {
		return b, e
	}
	b = epBackup{ID: stamp(), Version: p.Version, Hash: hash, Changes: changes}
	_, err := r.Stat("HttpContent")
	b.CreatedHTTP = os.IsNotExist(err)
	dir := filepath.Join(epBackupDir, b.ID)
	if e = epSafe(root, dir); e != nil {
		return b, e
	}
	if e = r.MkdirAll(epBackupDir, 0700); e != nil {
		return b, e
	}
	if e = r.Mkdir(dir, 0700); e != nil {
		return b, e
	}
	for _, c := range changes {
		if c.Before == "" {
			continue
		}
		data, h, err := epRead(r, c.Name)
		if err != nil || h != c.Before {
			return b, fmt.Errorf("备份前文件已变化 · %s", c.Name)
		}
		name := filepath.Join(dir, c.Name)
		if e = epWrite(r, name, data); e != nil {
			return b, e
		}
		if _, h, err = epRead(r, name); err != nil || h != c.Before {
			return b, fmt.Errorf("备份校验失败 · %s", c.Name)
		}
	}
	raw, _ := json.MarshalIndent(b, "", "  ")
	if e = epWrite(r, filepath.Join(dir, "manifest.json"), raw); e != nil {
		return b, e
	}
	if external() {
		return b, locked
	}
	old, e := lastEP(root)
	if e != nil {
		return b, e
	}
	// The database tracks pending work. The on-disk manifest describes the immutable backup.
	b.Pending = true
	if e = save(epKey(root), b); e != nil {
		return b, e
	}
	apply := func() error {
		for _, c := range changes {
			if _, h, err := epRead(r, c.Name); err != nil || h != c.Before {
				return fmt.Errorf("安装前文件已变化 · %s", c.Name)
			}
			if e := write(r, c.Name, p.Files[c.Name]); e != nil {
				return e
			}
		}
		if remaining, err := epChanges(r, p); err != nil || len(remaining) != 0 {
			return errors.New("写入后校验未通过")
		}
		b.Pending = false
		return save(epKey(root), b)
	}
	if e = apply(); e != nil {
		if back := epRestore(r, b); back != nil {
			return b, fmt.Errorf("安装失败 %v，恢复未完成 %w，请保留备份 %s", e, back, dir)
		}
		if old.ID != "" {
			if err := save(epKey(root), old); err != nil {
				return b, err
			}
		}
		return b, fmt.Errorf("安装失败，已恢复原文件 · %w", e)
	}
	return b, nil
}
