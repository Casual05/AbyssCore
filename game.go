package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/shirou/gopsutil/v4/process"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

type Game struct {
	liveOriginal  map[int64]privateLine
	perf          Performance
	pty           bool
	style         string
	cmd           *exec.Cmd
	in            io.WriteCloser
	proc          *process.Process
	started       time.Time
	state         string
	failures      []time.Time
	next          time.Time
	stop, restart bool
	players       map[string]int64
	offsets       map[string]int64
	cpu           float64
	mem           uint64
	secret        string
	recent        map[string]observation
	inputFailed   bool
}
type observation struct {
	src string
	t   int64
}

func fake() {
	fmt.Println("\x1b[96mAbyss test server ready\x1b[0m")
	fmt.Println("[SV] [Lua] \x1b[33m中文模组加载完成\x1b[0m")
	fmt.Println("Round started.")
	fmt.Println("Diver joined the server")
	s := bufio.NewScanner(os.Stdin)
	for s.Scan() {
		switch strings.TrimSpace(s.Text()) {
		case "exit":
			fmt.Println("Round ended.")
			return
		case "crash":
			os.Exit(2)
		case "clientlist":
			fmt.Println("***************\n1 : Diver\n***************")
		default:
			fmt.Println("模拟回执 · " + s.Text())
		}
	}
}
func gameExe() string {
	if a.c.Exe != "" {
		return a.c.Exe
	}
	return filepath.Join(a.c.Root, "DedicatedServer.exe")
}
func isExe(p, n string) bool {
	s, e := os.Stat(p)
	return e == nil && s.Mode().IsRegular() && filepath.IsAbs(p) && strings.EqualFold(filepath.Base(p), n)
}
func external() bool {
	ps, _ := process.Processes()
	for _, p := range ps {
		if s, _ := p.Name(); strings.EqualFold(s, "DedicatedServer.exe") {
			return true
		}
	}
	return false
}
func start() error {
	g := &a.game
	if g.cmd != nil || a.busy != "" {
		return errors.New("服务正在运行或维护")
	}
	if e := activatePaths(); e != nil {
		return e
	}
	if !a.demo {
		if e := epGuard(a.c.Root); e != nil {
			return e
		}
	}
	var cmd *exec.Cmd
	if a.demo {
		exe, _ := os.Executable()
		cmd = exec.Command(exe, "--fake-child")
	} else {
		if !isExe(gameExe(), "DedicatedServer.exe") || !filepath.IsAbs(a.c.Root) {
			return errors.New("请先在面板设置中指定服务端目录和 DedicatedServer.exe")
		}
		if external() {
			return errors.New("检测到外部 DedicatedServer.exe，已阻止重复启动")
		}
		cmd = exec.Command(gameExe())
		if a.c.PlainPipe {
			cmd.Args = append(cmd.Args, "-simpleio")
		}
		cmd.Dir = a.c.Root
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	readSecret()
	g.recent = map[string]observation{}
	g.inputFailed = false
	g.offsets = map[string]int64{}
	tail(true)
	var in io.WriteCloser
	var rd io.ReadCloser
	var wait func() error
	var e error
	g.pty = false
	g.style = ""
	in, rd, wait, e = startPTY(cmd)
	g.pty = e == nil
	if !g.pty {
		event("系统", "终端不可用，已切换到管道，游戏可能忽略输入 · "+e.Error())
		in, e = cmd.StdinPipe()
		if e != nil {
			return e
		}
		reader, wr := io.Pipe()
		rd = reader
		cmd.Stdout = wr
		cmd.Stderr = wr
		cmd.Env = append(cmd.Environ(), "DOTNET_SYSTEM_CONSOLE_ALLOW_ANSI_COLOR_REDIRECTION=1")
		if e = cmd.Start(); e != nil {
			in.Close()
			reader.Close()
			wr.Close()
			return e
		}
		wait = func() error { err := cmd.Wait(); wr.Close(); return err }
	}
	g.cmd = cmd
	g.proc, _ = process.NewProcess(int32(cmd.Process.Pid))
	g.in = in
	g.started = time.Now()
	g.perf = Performance{Threshold: lowTPS, Status: "等待性能采样"}
	if a.demo {
		g.perf.Status = "模拟模式没有游戏性能接口"
	}
	g.state = "运行中"
	g.next = time.Time{}
	g.stop = false
	g.restart = false
	g.players = map[string]int64{}
	g.cpu = 0
	g.mem = 0
	mode := "管道"
	if g.pty {
		mode = "彩色终端"
		if a.c.PlainPipe && !a.demo {
			mode = "兼容终端 · -simpleio"
		}
	}
	event("系统", fmt.Sprintf("进程启动 · PID %d · %s", cmd.Process.Pid, mode))
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		defer rd.Close()
		readConsole(rd, func(l string) {
			a.Lock()
			event("终端", l)
			a.Unlock()
		})
	}()
	go func() {
		err := wait()
		<-drained
		a.Lock()
		defer a.Unlock()
		tail(false)
		g.cmd = nil
		g.proc = nil
		g.state = "已停止"
		g.players = nil
		g.cpu = 0
		g.mem = 0
		if e := activatePaths(); e != nil {
			event("系统", "待应用路径无效 "+e.Error())
		}
		if g.stop {
			event("系统", "服务已停止")
			if g.restart {
				g.next = time.Now()
			}
			return
		}
		g.state = "异常退出"
		event("系统", fmt.Sprint("进程异常退出 ", err))
		if a.c.CrashAI {
			go analyze("崩溃")
		}
		if a.c.Recovery {
			now := time.Now()
			for len(g.failures) > 0 && now.Sub(g.failures[0]) > 10*time.Minute {
				g.failures = g.failures[1:]
			}
			if len(g.failures) < 3 {
				d := []int{10, 30, 90}[len(g.failures)]
				g.next = now.Add(time.Duration(d) * time.Second)
				g.failures = append(g.failures, now)
				event("系统", fmt.Sprintf("%d 秒后尝试恢复", d))
			} else {
				event("系统", "连续崩溃，已暂停恢复")
			}
		}
	}()
	return nil
}
func command(v string) error {
	g := &a.game
	if g.cmd == nil {
		return errors.New("服务未运行")
	}
	if strings.ContainsAny(v, "\r\n\x00") || len(v) > 2048 || strings.TrimSpace(v) == "" {
		return errInvalid
	}
	if strings.EqualFold(strings.TrimSpace(v), "exit") {
		g.stop = true
		g.state = "停止中"
	}
	in := g.in
	if g.inputFailed {
		return errors.New("游戏输入通道不可用")
	}
	end := "\r\n"
	if g.pty {
		end = "\r"
	}
	go func() {
		n, e := io.WriteString(in, v+end)
		a.Lock()
		defer a.Unlock()
		if a.game.in != in || a.game.cmd == nil {
			return
		}
		if e != nil || n != len(v+end) {
			a.game.inputFailed = true
			event("系统", "命令写入失败，请核对游戏输入通道")
			return
		}
		event("输入", v)
	}()
	return nil
}
func stop(restart, force bool) error {
	g := &a.game
	g.next = time.Time{}
	if g.cmd == nil {
		g.state = "已停止"
		return nil
	}
	g.stop = true
	g.restart = restart
	g.state = "停止中"
	if force {
		return g.cmd.Process.Kill()
	}
	return command("exit")
}

const redactedLine = "[已过滤敏感行]"

type privateLine struct{ Msg, ANSI string }

var secretRE = regexp.MustCompile("(?i)(password|passwd|pwd|token|secret|authorization|bearer|api[-_ ]?key|密码|密钥|oc_sk_|sk-[a-z0-9]{8})")
var joinRE = regexp.MustCompile("(?i)^(.{1,80}?)(已加入服务器|已离开服务器| joined the server| has joined the server| left the server| has left the server| disconnected from the server)")

func redact(s string) string {
	if secretRE.MatchString(s) || a.game.secret != "" && strings.Contains(s, a.game.secret) {
		return redactedLine
	}
	return s
}
func classify(s string) string {
	l := strings.ToLower(s)
	switch {
	case l == "round started." || l == "round started" || l == "回合开始":
		return "开局"
	case l == "round ended." || l == "round ended" || l == "回合结束":
		return "局末"
	case strings.Contains(l, " has died") || strings.Contains(l, "死因:"):
		return "死亡"
	case strings.Contains(l, "error") || strings.Contains(l, "exception") || strings.Contains(l, "异常") || strings.Contains(l, "错误"):
		return "错误"
	case strings.Contains(l, "warning") || strings.Contains(l, "警告"):
		return "警告"
	}
	if m := joinRE.FindStringSubmatch(l); len(m) > 0 {
		if strings.Contains(m[2], "joined") || strings.Contains(m[2], "加入") {
			return "加入"
		}
		return "离开"
	}
	return "信息"
}
func event(src, s string) {
	s = logText(s)
	ansi := ""
	if src == "终端" || src == "工坊" {
		state := ""
		if src == "终端" {
			state = a.game.style
		}
		s, ansi, state = terminalLine(s, state)
		if src == "终端" {
			a.game.style = state
		}
	}
	s = strings.TrimSpace(s)
	if src == "终端" && (s == "Redirected input is detected but is not supported by this application. Input will be ignored." || s == "Output redirection detected; colored text and command input will be disabled.") {
		a.game.inputFailed = true
	}
	if s == "" {
		return
	}
	kind := "信息"
	if src == "终端" || src == "游戏" || src == "系统" {
		kind = classify(s)
	}
	now := time.Now().Unix()
	if src == "性能" || (src == "终端" || src == "游戏") && slowWarning.MatchString(s) {
		kind = "低 TPS"
	}
	if (src == "游戏" || src == "终端") && kind != "信息" {
		if a.game.recent == nil {
			a.game.recent = map[string]observation{}
		}
		cache := a.game.recent
		key := digest([]byte(s))
		if prev, ok := cache[key]; ok && now-prev.t <= 6 && prev.src != src {
			delete(cache, key)
			return
		}
		if len(cache) > 2048 {
			clear(cache)
		}
		cache[key] = observation{src, now}
	}
	if m := joinRE.FindStringSubmatch(s); m != nil && a.game.players != nil {
		if kind == "加入" {
			a.game.players[m[1]] = now
		} else if kind == "离开" {
			delete(a.game.players, m[1])
		}
	}
	// Keep both text representations out of the plaintext log columns.
	var sealed string
	original := privateLine{Msg: s, ANSI: ansi}
	if clean := redact(s); clean != s {
		raw, _ := json.Marshal(original)
		var err error
		sealed, err = protect(string(raw), false)
		if err != nil {
			fmt.Println("日志加密失败，仅保存占位符", err)
		}
		s, ansi = clean, ""
	}
	res, e := a.db.Exec("INSERT INTO events(t,src,kind,msg,ansi,sealed) VALUES(?,?,?,?,?,?)", now, src, kind, s, ansi, sealed)
	if e != nil {
		fmt.Println("日志保存失败", e)
	} else {
		// The logged-in live console receives verbatim text, independently of
		// the DPAPI round trip used by history. Keep only a short fallback.
		if original.Msg != s && sealed == "" {
			if a.game.liveOriginal == nil {
				a.game.liveOriginal = map[int64]privateLine{}
			}
			id, _ := res.LastInsertId()
			for old := range a.game.liveOriginal {
				if old <= id-32 {
					delete(a.game.liveOriginal, old)
				}
			}
			a.game.liveOriginal[id] = original
		}
		a.logBytes += int64(32 + len(src) + len(kind) + len(s) + len(ansi) + len(sealed))
		if err := trimLogs(); err != nil {
			fmt.Println("日志滚动失败", err)
		}
	}
	if kind == "局末" && a.c.RoundAI {
		go analyze("局末")
	}
}
func tail(init bool) {
	if a.demo || a.c.Root == "" {
		return
	}
	root := a.c.Logs
	if root == "" {
		root = filepath.Join(a.c.Root, "ServerLogs")
	}
	filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".txt") {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return nil
		}
		o := a.game.offsets
		if init {
			o[p] = info.Size()
			return nil
		}
		if o[p] == info.Size() {
			return nil
		}
		if o[p] > info.Size() {
			o[p] = 0
		}
		f, e := os.Open(p)
		if e != nil {
			return nil
		}
		defer f.Close()
		f.Seek(o[p], 0)
		b := bufio.NewReader(io.LimitReader(f, 512<<10))
		for {
			l, e := b.ReadString('\n')
			if e != nil {
				break
			}
			o[p] += int64(len(l))
			l = strings.TrimSpace(l)
			if len(l) > 15 && l[0] == '[' && l[len(l)-1] == ']' {
				continue
			}
			event("游戏", l)
		}
		return nil
	})
}

type Entry struct {
	ANSI           string `json:",omitempty"`
	ID, T          int64
	Src, Kind, Msg string
}

func history(after int64, search, kind string, n int) []Entry {
	out, _ := readEntries("id>?", []any{after}, "id DESC", search, kind, n)
	slices.Reverse(out)
	return out
}

func readEntries(where string, args []any, order, search, kind string, n int) ([]Entry, error) {
	// Apply the limit after matching decrypted rows so unrelated private
	// entries cannot crowd out older search results.
	q := `SELECT id,t,src,kind,msg,ansi,sealed FROM events
		WHERE ` + where + ` AND (?='' OR kind=?)
		AND (?='' OR sealed<>'' OR instr(lower(msg),lower(?))>0)
		ORDER BY ` + order
	rows, e := a.db.Query(q, append(args, kind, kind, search, search)...)
	out := []Entry{}
	if e != nil {
		return out, e
	}
	defer rows.Close()
	search = strings.ToLower(search)
	for len(out) < n && rows.Next() {
		var x Entry
		var sealed string
		if err := rows.Scan(&x.ID, &x.T, &x.Src, &x.Kind, &x.Msg, &x.ANSI, &sealed); err != nil {
			return out, err
		}
		originalLine(&x, sealed)
		if sealed != "" && search != "" && !strings.Contains(strings.ToLower(x.Msg), search) {
			continue
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Jump between occupied days via the time index, without reading message bodies.
func logDays() ([]string, error) {
	days := []string{}
	before := int64(1<<63 - 1)
	for {
		var t int64
		err := a.db.QueryRow("SELECT t FROM events WHERE t<? ORDER BY t DESC LIMIT 1", before).Scan(&t)
		if err == sql.ErrNoRows {
			return days, nil
		}
		if err != nil {
			return nil, err
		}
		date := time.Unix(t, 0)
		days = append(days, date.Format(time.DateOnly))
		before = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.Local).Unix()
	}
}

const logPageSize = 200

type datedEntry struct {
	Entry
	Day, Clock string
}

func logPage(q Request) (J, error) {
	where := "1"
	var args []any
	if q.Period != "" {
		layout := map[int]string{4: "2006", 7: "2006-01", 10: time.DateOnly}[len(q.Period)]
		start, err := time.ParseInLocation(layout, q.Period, time.Local)
		if err != nil || layout == "" {
			return nil, errInvalid
		}
		var end time.Time
		switch layout {
		case "2006":
			end = start.AddDate(1, 0, 0)
		case "2006-01":
			end = start.AddDate(0, 1, 0)
		default:
			end = start.AddDate(0, 0, 1)
		}
		where = "t>=? AND t<?"
		args = append(args, start.Unix(), end.Unix())
	}
	if q.Before > 0 {
		where += " AND (t,id)<(SELECT t,id FROM events WHERE id=?)"
		args = append(args, q.Before)
	}
	entries, err := readEntries(where, args, "t DESC,id DESC", q.Value, q.Name, logPageSize+1)
	if err != nil {
		return nil, err
	}
	items := make([]datedEntry, min(len(entries), logPageSize))
	for i := range items {
		t := time.Unix(entries[i].T, 0)
		items[i] = datedEntry{entries[i], t.Format(time.DateOnly), t.Format(time.TimeOnly)}
	}
	page := J{"items": items, "more": len(entries) > logPageSize}
	if q.Before == 0 {
		page["dates"], err = logDays()
	}
	return page, err
}
func snapshot(last int64) J {
	g := &a.game
	state := g.state
	if state == "" {
		state = "已停止"
	}
	var pid, up int
	if g.cmd != nil {
		pid = g.cmd.Process.Pid
		up = int(time.Since(g.started).Seconds())
	}
	var logs []Entry
	if last == 0 {
		logs = history(0, "", "", 300)
	} else {
		logs, _ = readEntries("id>?", []any{last}, "id ASC", "", "", 300)
	}
	for i, l := range logs {
		if line, ok := g.liveOriginal[l.ID]; ok {
			logs[i].Msg, logs[i].ANSI = line.Msg, line.ANSI
		}
	}
	perf := g.perf
	perf.Points = slices.Clone(perf.Points)
	if len(logs) > 0 {
		last = logs[len(logs)-1].ID
	}
	return J{"saveWatch": campaignStatus(), "workshop": workshopProgress(), "ep": a.ep, "perf": perf, "logBytes": a.logBytes, "progress": a.progress, "state": state, "inputFailed": g.inputFailed, "pid": pid, "up": up, "cpu": g.cpu, "mem": g.mem, "players": maps.Clone(g.players), "logs": logs, "last": last, "busy": a.busy, "retry": max(0, int(time.Until(g.next).Seconds()))}
}
func schedule() {
	a.Lock()
	if a.c.AutoGame {
		if e := start(); e != nil {
			event("系统", e.Error())
		}
	}
	a.Unlock()
	prev := ""
	for t := range time.Tick(2 * time.Second) {
		a.Lock()
		checkWorkshop(t, false)
		g := &a.game
		if g.proc != nil {
			cpu, _ := g.proc.Percent(0)
			g.cpu = cpu / float64(runtime.NumCPU())
			if m, e := g.proc.MemoryInfo(); e == nil {
				g.mem = m.RSS >> 20
			}
		}
		if g.cmd != nil {
			pollTPS()
			tail(false)
		}
		if !g.next.IsZero() && t.After(g.next) && a.busy == "" {
			g.next = time.Time{}
			if e := start(); e != nil {
				event("系统", e.Error())
			}
		}
		stamp := t.Format("2006-01-02 15:04")
		if stamp != prev {
			if prev == "" || stamp[11:] == "00:00" {
				a.db.Exec("DELETE FROM events WHERE t<?", t.AddDate(0, 0, -a.c.Days).Unix())
				if e := recountLogs(); e != nil {
					fmt.Println("日志清理失败", e)
				}
				for k, v := range a.sessions {
					if t.After(v) {
						delete(a.sessions, k)
					}
				}
			}
			prev = stamp
			runTasks(t)
		}
		a.Unlock()
	}
}
