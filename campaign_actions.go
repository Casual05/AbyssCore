package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func configureBackups(q Request) error {
	if a.busy != "" || campaignStatus().Busy {
		return errors.New("请等待当前任务完成")
	}
	c := a.c
	if c.Saves == "" || q.Value != c.Saves {
		return errors.New("存档路径已变化，请刷新")
	}
	c.Backups = cleanPath(q.Config.Backups)
	c.AutoBackup = q.Config.AutoBackup
	if q.Config.AutoBackupKeep < 0 || q.Config.AutoBackupKeep > 10000 {
		return errors.New("自动备份保留份数应在 1 到 10000 之间")
	}
	if q.Config.AutoBackupKeep != 0 {
		c.AutoBackupKeep = q.Config.AutoBackupKeep
	}
	lower := keepCount(c) < keepCount(a.c) && c.Backups == a.c.Backups
	if a.demo && c.Backups != "" {
		return errors.New("模拟环境仅使用隔离备份目录")
	}
	if e := checkBackupRoot(c); e != nil {
		return e
	}
	if e := os.MkdirAll(backupRoot(c), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(backupRoot(c), ".write-test-*")
	if e != nil {
		return fmt.Errorf("备份目录不可写 · %w", e)
	}
	f.Close()
	if e = os.Remove(f.Name()); e != nil {
		return e
	}
	if e = save("config", c); e != nil {
		return e
	}
	reset := c.AutoBackup != a.c.AutoBackup || c.Backups != a.c.Backups
	a.c = c
	if reset {
		resetCampaignWatch(c)
	}
	if lower {
		if err := pruneAllCampaigns(c); err != nil {
			return fmt.Errorf("设置已保存，部分旧自动备份未能清理 · %w", err)
		}
	}
	return nil
}

// Accept legacy save-only archives as well as exact campaign/character pairs.
// Reject all paths, duplicate names, unrelated XML and native backup files.
func readCampaignArchive(c Config, key, fp string) (map[string][]byte, error) {
	path, group, e := archivePath(c, key)
	if e != nil {
		return nil, e
	}
	st, e := os.Stat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || fp != "" && fp != archiveFingerprint(path, st) {
		return nil, errors.New("备份已变化，请刷新后重试")
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		return nil, e
	}
	defer z.Close()
	if len(z.File) == 0 || len(z.File) > 10000 {
		return nil, errInvalid
	}
	matched := map[string]bool{}
	seen := map[string]bool{}
	var total uint64
	for _, v := range z.File {
		k := strings.ToLower(v.Name)
		if !single(v.Name) || seen[k] || !v.Mode().IsRegular() || v.UncompressedSize64 == 0 || v.UncompressedSize64 > maxSaveFile {
			return nil, errInvalid
		}
		total += v.UncompressedSize64
		if total > maxSaveSet {
			return nil, errors.New("备份解压后超过 512 MB")
		}
		seen[k] = true
		if stem := saveStem(v.Name); stem != "" {
			if group != "" && !strings.EqualFold(group, v.Name) {
				return nil, errors.New("专属备份与存档名称不符")
			}
			matched[strings.ToLower(stem+characterSuffix)] = true
		}
	}
	all := map[string][]byte{}
	for _, v := range z.File {
		if saveStem(v.Name) == "" && !matched[strings.ToLower(v.Name)] {
			return nil, errors.New("备份包含非存档文件或未配对的角色 XML")
		}
		r, e := v.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(r, int64(v.UncompressedSize64)+1))
		r.Close()
		if e != nil || len(b) != int(v.UncompressedSize64) {
			return nil, errors.New("备份解压校验失败")
		}
		all[v.Name] = b
	}
	return all, nil
}

// Stage on the save volume, then swap only the requested files. On failure,
// restore the originals in reverse order. Keep recovery data if rollback fails.
func commitCampaign(c Config, existing []campaignFile, files map[string][]byte, remove bool) error {
	if c.Saves == "" || reparse(c.Saves) {
		return errInvalid
	}
	stage, e := os.MkdirTemp(c.Saves, ".abyss-stage-")
	if e != nil {
		return e
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(stage)
		}
	}()
	old := map[string]bool{}
	for _, f := range existing {
		for _, n := range f.members() {
			old[strings.ToLower(n)] = true
		}
	}
	type change struct {
		target, prior, next string
		moved, written      bool
	}
	changes := []change{}
	for n, b := range files {
		if !single(n) {
			return errInvalid
		}
		p := filepath.Join(c.Saves, n)
		_, err := os.Lstat(p)
		exists := err == nil
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if exists != old[strings.ToLower(n)] || exists && reparse(p) {
			return fmt.Errorf("存档已改变或存在未配对角色文件，未覆盖 · %s", n)
		}
		if remove && !exists {
			return errInvalid
		}
		m := change{target: p, prior: filepath.Join(stage, "old-"+n), next: filepath.Join(stage, "new-"+n)}
		if !remove {
			if e = os.WriteFile(m.next, b, 0600); e != nil {
				return e
			}
		}
		changes = append(changes, m)
	}
	if e = unchanged(c, existing); e != nil {
		return e
	}
	apply := func() error {
		for i := range changes {
			m := &changes[i]
			if old[strings.ToLower(filepath.Base(m.target))] {
				if reparse(m.target) {
					return errInvalid
				}
				if err := os.Rename(m.target, m.prior); err != nil {
					return err
				}
				m.moved = true
			}
			if !remove {
				if err := os.Rename(m.next, m.target); err != nil {
					return err
				}
				m.written = true
			}
		}
		return nil
	}
	if e = apply(); e != nil {
		for i := len(changes) - 1; i >= 0; i-- {
			m := changes[i]
			if m.written && os.Remove(m.target) != nil {
				keep = true
				continue
			}
			if m.moved && os.Rename(m.prior, m.target) != nil {
				keep = true
			}
		}
		if keep {
			return fmt.Errorf("文件操作失败，原件暂存于 %s，请检查操作前备份 · %w", stage, e)
		}
		return e
	}
	return nil
}
func runCampaign(c Config, q Request) error {
	files, e := scanCampaigns(c)
	if e != nil {
		return e
	}
	if q.Value != "" && q.Value != c.Saves {
		return errors.New("存档路径已变化，请刷新")
	}
	switch q.Op {
	case "backup", "saves.delete":
		if q.Name == "" {
			if q.Op != "backup" {
				return errInvalid
			}
			_, e = writeCampaignArchive(c, files, "全部", false)
			return e
		}
		for _, f := range files {
			if f.Name != q.Name {
				continue
			}
			if q.Hash == "" || f.Fingerprint != q.Hash {
				return errors.New("存档已更新，请刷新后重新确认")
			}
			selected := []campaignFile{f}
			if q.Op == "backup" {
				_, e = writeCampaignArchive(c, selected, "手动", true)
				return e
			}
			key, e := writeCampaignArchive(c, selected, "删除前", true)
			if e != nil {
				return fmt.Errorf("未能创建删除前备份，存档已保留 · %w", e)
			}
			// Verify the complete ZIP and its checksums before removing the live pair.
			deletion, e := readCampaignArchive(c, key, "")
			if e != nil {
				return fmt.Errorf("删除前备份校验失败，存档已保留 · %w", e)
			}
			return commitCampaign(c, selected, deletion, true)
		}
		return errors.New("存档不存在，请刷新")
	case "restore":
		all, e := readCampaignArchive(c, q.Name, q.Hash)
		if e != nil {
			return e
		}
		targets := map[string]bool{}
		for n := range all {
			targets[strings.ToLower(n)] = true
		}
		existing := []campaignFile{}
		for _, f := range files {
			if targets[strings.ToLower(f.Name)] {
				existing = append(existing, f)
			}
		}
		if len(existing) > 0 {
			if _, e = writeCampaignArchive(c, existing, "恢复前", len(existing) == 1); e != nil {
				return fmt.Errorf("未能备份现有存档，已停止恢复 · %w", e)
			}
		}
		return commitCampaign(c, existing, all, false)
	}
	return errInvalid
}
func backup() error {
	if !idle() || campaignStatus().Busy {
		return locked
	}
	return runCampaign(a.c, Request{Op: "backup"})
}
func restore(n string) error {
	if !idle() || campaignStatus().Busy {
		return locked
	}
	return runCampaign(a.c, Request{Op: "restore", Name: n})
}
func manualCampaign(q Request) (any, error) {
	if !idle() || campaignStatus().Busy {
		return nil, locked
	}
	c := a.c
	a.busy = "战役存档维护"
	a.Unlock()
	defer func() { a.Lock(); a.busy = "" }()
	err := runCampaign(c, q)
	return true, err
}
