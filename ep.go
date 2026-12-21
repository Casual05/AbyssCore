package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type epStatus struct {
	Root, Local, Remote, Hash, Phase, Message, Backup string
	Running, Failed, Installed, Pending               bool
}

func epLocal(c Config) epStatus {
	s := epStatus{Root: c.Root}
	if root, e := epTarget(c); e == nil {
		if err := epSafe(root, epDLL); err != nil {
			s.Message = err.Error()
		} else if s.Local, e = epVersion(filepath.Join(root, epDLL)); e != nil {
			s.Message = "无法确认本地版本，请检查根目录下的 DedicatedServer.dll"
		}
		b, err := lastEP(root)
		if err != nil {
			s.Message = "无法读取 EP 备份记录，请检查面板数据库"
		}
		s.Backup = b.ID
		s.Pending = b.Pending
	} else {
		s.Message = e.Error()
	}
	s.Failed = s.Message != ""
	return s
}

// Called with the panel mutex held. Work is asynchronous so network
// delays cannot block the console or the websocket.
func epAction(q Request) (any, error) {
	if q.Op == "ep.status" {
		if a.ep.Root == a.c.Root && a.ep.Root != "" {
			return a.ep, nil
		}
		return epLocal(a.c), nil
	}
	if a.demo {
		return nil, errors.New("模拟模式不安装真实补丁")
	}
	c := a.c
	root, e := epTarget(c)
	if e != nil {
		return nil, e
	}
	if root != q.Value {
		return nil, errors.New("服务端目录已改变，请刷新重试")
	}
	if _, pending := configuredPaths(); pending {
		return nil, errors.New("请等待保存的路径生效")
	}
	if a.busy != "" || (q.Op != "ep.check" && !idle()) {
		return nil, locked
	}
	if q.Op != "ep.rollback" {
		if e = epGuard(root); e != nil {
			return nil, e
		}
	} else {
		b, e := lastEP(root)
		if e != nil || b.ID == "" || q.Name != b.ID {
			return nil, errors.New("备份已变化，请刷新后重试")
		}
	}
	s := epLocal(c)
	s.Running = true
	s.Phase = "读取本地版本"
	a.ep = s
	a.busy = "BarotraumaEP · " + s.Phase
	go func() {
		progress := func(phase string) {
			s.Phase = phase
			a.Lock()
			a.ep = s
			a.busy = "BarotraumaEP · " + phase
			a.Unlock()
		}
		err := runEP(q, &s, progress)
		b, _ := lastEP(root)
		s.Pending = b.Pending
		s.Backup = b.ID
		s.Running = false
		s.Phase = ""
		if err != nil {
			s.Message = err.Error()
			s.Failed = true
		}
		a.Lock()
		defer a.Unlock()
		if samePath(root, a.c.Root) {
			a.ep = s
		}
		a.busy = ""
		event("EP", s.Message)
	}()
	return true, nil
}

func runEP(q Request, s *epStatus, progress func(string)) error {
	r, e := os.OpenRoot(s.Root)
	if e != nil {
		return e
	}
	defer r.Close()
	if q.Op == "ep.rollback" {
		progress("检查备份并恢复")
		b, e := lastEP(s.Root)
		if e != nil || b.ID != q.Name {
			return errors.New("无法确认备份")
		}
		if externalAt(s.Root, filepath.Join(s.Root, serverName)) {
			return locked
		}
		if !b.Pending && s.Local != b.Version {
			return errors.New("本地游戏版本已变化，不能跨版本回滚")
		}
		if e = epRestore(r, b); e != nil {
			return e
		}
		s.Local, _ = epVersion(filepath.Join(s.Root, epDLL))
		s.Failed = false
		s.Message = "已恢复 EP 安装前的文件"
		return nil
	}
	if s.Local == "" {
		if s.Message != "" {
			return errors.New(s.Message)
		}
		return errors.New("无法确认本地版本，请检查根目录下的 DedicatedServer.dll")
	}
	ctx, cancel := context.WithTimeout(a.shutdown, 2*time.Minute)
	defer cancel()
	progress("查询 GitHub Release")
	s.Hash, e = epReleaseDigest(ctx)
	if e != nil {
		return e
	}
	if q.Hash != "" && q.Hash != s.Hash {
		return errors.New("GitHub 发布已变化，请重新检查版本")
	}
	progress("下载并核验 " + platformName + " x64 标准包")
	data, e := epArchive(ctx, s.Hash)
	if e != nil {
		return e
	}
	progress("核对 DLL 与依赖清单")
	pkg, e := readEP(data)
	if e != nil {
		return e
	}
	s.Remote = pkg.Version
	if s.Local != s.Remote {
		return fmt.Errorf("版本不匹配 · 本地 %s，EP 需要 %s，未覆盖文件", s.Local, s.Remote)
	}
	changes, e := epChanges(r, pkg)
	if e != nil {
		return e
	}
	if len(changes) == 0 {
		s.Installed = true
		s.Message = "当前文件已与 EP Release 一致，无需重复安装"
		return nil
	}
	if q.Op == "ep.check" {
		s.Message = fmt.Sprintf("版本匹配 · 将新增或替换 %d 个文件", len(changes))
		return nil
	}
	if q.Op != "ep.install" {
		return errInvalid
	}
	progress("备份、安装并校验文件")
	if externalAt(s.Root, filepath.Join(s.Root, serverName)) {
		return locked
	}
	b, e := installEP(r, pkg, s.Hash, epWrite)
	if e != nil {
		return e
	}
	s.Installed = true
	s.Message = fmt.Sprintf("EP %s 安装完成 · 写入 %d 个文件，下次开服生效", s.Remote, len(b.Changes))
	return nil
}
