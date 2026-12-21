package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in only. Use a disposable Linux host with an isolated network and a
// fresh, trusted Steam installation. The game binds its normal game ports.
// No commands or writes target the source installation.
func TestLinuxDedicatedServer(t *testing.T) {
	src := os.Getenv("ABYSS_TEST_LINUX_SERVER")
	if src == "" {
		t.Skip("requires a fresh Linux server and an isolated test host")
	}
	if !filepath.IsAbs(src) || !isExe(filepath.Join(src, serverName), serverName) {
		t.Fatal("ABYSS_TEST_LINUX_SERVER must point to a clean Linux dedicated server")
	}
	if _, err := os.Lstat(filepath.Join(src, "serversettings.xml")); !os.IsNotExist(err) {
		t.Fatal("use a separate clean installation with no serversettings.xml")
	}
	if os.Geteuid() == 0 {
		t.Fatal("use a regular account in an isolated environment")
	}
	server, err := os.OpenRoot(src)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := fs.WalkDir(server.FS(), ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() && !e.Type().IsRegular() {
			return errInvalid
		}
		return nil
	}); err != nil {
		t.Fatal("source contains a link or non-regular file", err)
	}
	fixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("STEAMCMD_DIR", "")
	root := filepath.Join(home, "Linux test server")
	if err := os.CopyFS(root, server.FS()); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"linux64/steamclient.so", "steamclient.so"} {
		lib := filepath.Join(root, rel)
		if st, e := os.Lstat(lib); e == nil && st.Mode().IsRegular() {
			sdk := filepath.Join(home, ".steam", "sdk64")
			if err := os.MkdirAll(sdk, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(lib, filepath.Join(sdk, "steamclient.so")); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	a.demo = false
	a.c.AutoBackup = false
	a.c.Recovery = false
	a.c.CrashAI = false
	if _, err := savePaths(Config{Root: root, DataHome: filepath.Join(home, "xdg")}); err != nil {
		t.Fatal(err)
	}
	c := a.c
	if s := epLocal(c); s.Local == "" {
		t.Fatal(s.Message)
	} else {
		t.Log("Local version", s.Local)
	}
	t.Cleanup(func() {
		a.Lock()
		if t.Failed() {
			for _, e := range history(0, "", "", 25) {
				if e.Src == "终端" || e.Src == "系统" {
					t.Logf("%s %.320q", e.Src, redact(e.Msg))
				}
			}
		}
		if a.game.cmd != nil {
			_ = stop(false, true)
		}
		a.Unlock()
		waitForGame(t, func() bool { return a.game.cmd == nil })
	})
	call := func(q Request) any {
		t.Helper()
		a.Lock()
		defer a.Unlock()
		v, err := action(q)
		if err != nil {
			t.Fatal(q.Op, err)
		}
		return v
	}

	var last int64
	poll := func() (string, bool) {
		a.Lock()
		defer a.Unlock()
		var out strings.Builder
		for _, e := range history(last, "", "", 100) {
			last = e.ID
			if e.Src == "终端" {
				out.WriteString(e.Msg)
				out.WriteByte('\n')
			}
		}
		return out.String(), a.game.cmd != nil
	}
	launch := func(patched bool) {
		t.Helper()
		poll()
		call(Request{Op: "start"})
		t.Logf("launched, patched=%t", patched)
		started := time.Now()
		var lastQuery time.Time
		ready, answered := false, false
		for time.Since(started) < 5*time.Minute {
			time.Sleep(time.Second)
			lines, alive := poll()
			if !alive {
				t.Fatal("server stopped before responding")
			}
			if !lastQuery.IsZero() && strings.Contains(lines, "********") {
				answered = true
				break
			}
			ready = ready || strings.Contains(lines, "Server started") || strings.Contains(lines, "服务器已启动")
			if (ready || time.Since(started) > 70*time.Second) && time.Since(lastQuery) > 18*time.Second {
				call(Request{Op: "send", Value: "clientlist"})
				lastQuery = time.Now()
			}
		}
		if !answered {
			t.Fatal("no clientlist result from the server")
		}
		t.Logf("clientlist answered, patched=%t, elapsed=%v", patched, time.Since(started).Round(time.Second))
	}
	halt := func() {
		t.Helper()
		call(Request{Op: "stop"})
		end := time.Now().Add(45 * time.Second)
		for time.Now().Before(end) {
			if _, alive := poll(); !alive {
				if externalAt(root, filepath.Join(root, serverName)) {
					t.Fatal("server process still running")
				}
				t.Log("exit completed")
				return
			}
			time.Sleep(time.Second)
		}
		t.Fatal("server did not exit gracefully")
	}
	launch(false)
	halt()
	conf := call(Request{Op: "settings"}).(J)
	call(Request{Op: "settings.save", Hash: conf["hash"].(string), Fields: map[string]string{"ServerName": "Abyss Linux Test", "IsPublic": "False", "SaveServerLogs": "True"}})
	if call(Request{Op: "overview"}).(J)["ServerName"] != "Abyss Linux Test" {
		t.Fatal("settings not applied")
	}
	call(Request{Op: "mods"})
	t.Log("XML and package list read, server name saved")
	archive := os.Getenv("ABYSS_TEST_LINUX_EP")
	if archive == "" {
		return
	}
	if !filepath.IsAbs(archive) {
		t.Fatal("use an absolute path to the EP archive")
	}
	raw, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	hash := digest(raw)
	if hash != os.Getenv("ABYSS_TEST_LINUX_EP_SHA256") {
		t.Fatal("specify the matching published SHA-256 before executing EP")
	}
	pkg, err := readEP(raw)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Version != epLocal(c).Local {
		t.Fatal("game and EP versions differ")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	b, err := installEP(dir, pkg, hash, epWrite)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("EP patch installed, changed files", len(b.Changes))
	launch(true)
	if d, e := perfSettings(c); e == nil && strings.EqualFold(attr(d.Root(), "enabled"), "false") {
		halt()
		call(Request{Op: "perf.enable"})
		t.Log("enabled local performance endpoint")
		launch(true)
	}
	var sample performanceSample
	var status string
	for i := 0; i < 15; i++ {
		time.Sleep(time.Second)
		sample, status = readTPS(c)
		if status == "" {
			break
		}
	}
	if status != "" {
		t.Error("performance endpoint", status)
	} else {
		t.Logf("TPS data received, rate %.1f, target %d, in round %t", *sample.UpdatesPerSecond, sample.TargetUpdateRate, sample.RoundStarted)
	}
	halt()
	s := epLocal(c)
	if err := runEP(Request{Op: "ep.rollback", Name: b.ID}, &s, func(string) {}); err != nil {
		t.Fatal(err)
	}
	for _, item := range b.Changes {
		_, now, err := epRead(dir, item.Name)
		if err != nil || now != item.Before {
			t.Fatalf("restore mismatch: %s, %v", item.Name, err)
		}
	}
	t.Log("all changed files verified after rollback")
	launch(false)
	halt()
}
