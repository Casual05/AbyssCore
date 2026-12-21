package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Chdir(home)
	a.demo = true
	a.login = Login{}
	a.game = Game{}
	a.busy = ""
	a.ep = epStatus{}
	a.work = nil
	a.watcher = nil
	clear(a.sessions)
	clear(a.tries)
	if e := initDB(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := a.db.Close(); e != nil {
			t.Error(e)
		}
		// Windows may defer removal of SQLite WAL files after Close.
		data := filepath.Join(home, "data")
		for tries := 0; tries < 10; tries++ {
			if err := os.RemoveAll(data); err == nil {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		// testing.TempDir still owns the parent and reports any remaining error.
	})
	demoFiles()
}
func TestEvents(t *testing.T) {
	fixture(t)
	a.game.players = map[string]int64{}
	a.game.secret = "roompass"
	messages := []string{"Round started.", "小明已加入服务器", "Diver joined the server", "Diver has died (Cause of death: 缺氧)", "小明已离开服务器", "round ended.", "password=hidden", "roompass", "Bearer abc", "api_key: test", "sk-123456789"}
	for _, s := range messages {
		event("终端", s)
	}
	event("游戏", "小明已加入服务器")
	rows := history(0, "", "", 100)
	if len(rows) != len(messages) || len(a.game.players) != 1 {
		t.Fatal(rows)
	}
	for i, v := range rows {
		if v.Msg != messages[i] {
			t.Fatal(v)
		}
	}
	r := report()
	if r["rounds"].([]J)[0]["peak"] != 2 || r["causes"].(map[string]int)["缺氧"] != 1 {
		t.Fatal(r)
	}
}

func TestPrivateLogs(t *testing.T) {
	fixture(t)
	a.game.secret = "old-room-value"
	event("终端", "ordinary message")
	event("游戏", "Warning: old-room-value")
	event("输入", "password test-value")
	event("终端", "\x1b[32mtoken=test-value\x1b[0m")
	var count int
	err := a.db.QueryRow("SELECT count(*) FROM events WHERE msg=? AND ansi='' AND sealed<>''", redactedLine).Scan(&count)
	if err != nil || count != 3 {
		t.Fatal("expected private text and ANSI to be stored only as ciphertext", count, err)
	}

	a.game.secret = "new-room-value"
	logs := snapshot(0)["logs"].([]Entry)
	if len(logs) != 4 || logs[1].Msg != "Warning: old-room-value" || logs[2].Msg != "password test-value" || logs[3].Msg != "token=test-value" {
		t.Fatal(logs)
	}
	if rows := history(0, "OLD-ROOM", "", 1); len(rows) != 1 || rows[0] != logs[1] {
		t.Fatal("limit applied before matching", rows)
	}
	found, err := action(Request{Op: "logs", Value: "old-room", Name: "警告"})
	if err != nil || len(found.([]Entry)) != 1 || found.([]Entry)[0] != logs[1] {
		t.Fatal(found, err)
	}
	if rows := history(0, redactedLine, "", 10); len(rows) != 0 {
		t.Fatal("matched placeholder instead of original", rows)
	}

	// Unsealed legacy data still needs a second check before going to AI.
	for _, msg := range []string{"new-room-value", "password=legacy", "dummy-api-value", redactedLine} {
		if _, err := a.db.Exec("INSERT INTO events(t,src,kind,msg) VALUES(?,'终端','信息',?)", time.Now().Unix(), msg); err != nil {
			t.Fatal(err)
		}
	}
	if lines := analysisLines("ai", "dummy-api-value"); len(lines) != 1 || !strings.HasSuffix(lines[0], " ordinary message") {
		t.Fatal(lines)
	}
	if _, err := a.db.Exec("UPDATE events SET sealed='invalid' WHERE id=?", logs[3].ID); err != nil {
		t.Fatal(err)
	}
	if rows := history(logs[2].ID, "", "", 10); len(rows) == 0 || rows[0].Msg != redactedLine || rows[0].ANSI != "" {
		t.Fatal("could not read log with unavailable ciphertext", rows)
	}
}
func TestLogCalendar(t *testing.T) {
	fixture(t)
	for _, stamp := range []string{
		"2023-12-31 23:59:59", "2024-01-01 00:00:00", "2024-02-29 00:00:00",
		"2024-02-29 23:59:59", "2024-03-01 00:00:00", "2025-01-01 00:00:00",
	} {
		date, err := time.ParseInLocation(time.DateTime, stamp, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		event("终端", "Warning: token="+stamp)
		if _, err := a.db.Exec("UPDATE events SET t=? WHERE id=(SELECT max(id) FROM events)", date.Unix()); err != nil {
			t.Fatal(err)
		}
	}
	days, err := logDays()
	if err != nil || !slices.Equal(days, []string{"2025-01-01", "2024-03-01", "2024-02-29", "2024-01-01", "2023-12-31"}) {
		t.Fatal(days, err)
	}
	for period, want := range map[string]int{"": 6, "2024": 4, "2024-02": 2, "2024-02-29": 2, "2024-03": 1, "2024-04": 0} {
		page, err := logPage(Request{Period: period})
		if err != nil || len(page["items"].([]datedEntry)) != want {
			t.Fatal(period, page, err)
		}
	}
	for _, bad := range []string{"2023-02-29", "2024-13", "2024-02-00", "2024-1", "abc"} {
		if _, err := logPage(Request{Period: bad}); err == nil {
			t.Fatal("invalid date accepted", bad)
		}
	}
	// Recent traffic must not hide matches from an older day.
	if _, err = a.db.Exec(`WITH RECURSIVE seq(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM seq WHERE n<1501)
		INSERT INTO events(t,src,kind,msg) SELECT ?, '游戏','信息','test' FROM seq`, time.Date(2025, 12, 1, 10, 0, 0, 0, time.Local).Unix()); err != nil {
		t.Fatal(err)
	}
	result, err := action(Request{Op: "logs.page", Period: "2024-02-29", Value: "23:59", Name: "警告"})
	if err != nil {
		t.Fatal(err)
	}
	items := result.(J)["items"].([]datedEntry)
	if len(items) != 1 || items[0].Day != "2024-02-29" || items[0].Clock != "23:59:59" || !strings.Contains(items[0].Msg, "token=") {
		t.Fatal(items)
	}
	q := Request{Period: "2025-12", Name: "信息"}
	total := 0
	for {
		page, err := logPage(q)
		if err != nil {
			t.Fatal(err)
		}
		rows := page["items"].([]datedEntry)
		if len(rows) == 0 || len(rows) > logPageSize {
			t.Fatal("unexpected page size", len(rows))
		}
		for _, row := range rows {
			if q.Before != 0 && row.ID >= q.Before {
				t.Fatal("overlapping results", q.Before, row.ID)
			}
			q.Before = row.ID
			total++
		}
		if !page["more"].(bool) {
			break
		}
	}
	if total != 1501 {
		t.Fatal("missing results", total)
	}
}

func TestConfigAndRecovery(t *testing.T) {
	fixture(t)
	p := filepath.Join(a.c.Root, "serversettings.xml")
	original := "<serversettings ServerName=\"test\" password=\"sample\"><!--custom--><mod attr=\"ok\"/></serversettings>"
	os.WriteFile(p, []byte(original), 0600)
	v, e := settings(Request{})
	if e != nil {
		t.Fatal(e)
	}
	if v.(J)["fields"].(map[string]string)["password"] != "" {
		t.Fatal("exposed")
	}
	q := Request{Op: "settings.save", Hash: v.(J)["hash"].(string), Fields: map[string]string{"ServerName": "修改 & 保留"}}
	if _, e = settings(q); e != nil {
		t.Fatal(e)
	}
	if _, e = settings(q); e == nil {
		t.Fatal("accepted stale write")
	}
	b, _ := os.ReadFile(p)
	for _, s := range []string{"sample", "<!--custom-->", "attr=\"ok\"", "&amp;"} {
		if !bytes.Contains(b, []byte(s)) {
			t.Fatal(string(b))
		}
	}
	if e = backup(); e != nil {
		t.Fatal(e)
	}
	s, _ := saves()
	n := s.(J)["backups"].([]string)[0]
	savePath := filepath.Join(a.c.Saves, "Demo.save")
	os.WriteFile(savePath, []byte("other"), 0600)
	if e = restore(n); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(savePath)
	if string(b) != "simulation" {
		t.Fatal(string(b))
	}
}
func TestPack(t *testing.T) {
	fixture(t)
	a.Lock()
	w := httptest.NewRecorder()
	e := exportPack(w, httptest.NewRequest("GET", "/api/pack", nil))
	a.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "/api/upload?name=Bundle", w.Body)
	a.Lock()
	e = upload(httptest.NewRecorder(), r)
	a.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(localMods(), "Bundle-mod-001", "filelist.xml")); e != nil {
		t.Fatal(e)
	}
	f, _ := os.Create("bad.zip")
	z := zip.NewWriter(f)
	z.Create("../outside")
	z.Close()
	f.Close()
	if unzip("bad.zip", "folder") == nil {
		t.Fatal("expected reject")
	}
	items := map[string]*Mod{"A": {}, "B": {}}
	inspectOrder(items, []string{"A", "B"}, map[string][]string{"A": {"B"}, "B": {"A"}})
	if len(items["A"].Warnings) < 2 {
		t.Fatal(items)
	}
}
func TestAuth(t *testing.T) {
	fixture(t)
	call := func(ip, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://localhost/api/auth", strings.NewReader(body))
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("X-Abyss", "1")
		r.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		api(w, r)
		return w
	}
	payload := "{\"Op\":\"setup\",\"Password\":\"testing123456\"}"
	if call("192.0.2.1", payload).Code != 400 {
		t.Fatal("remote setup")
	}
	w := call("127.0.0.1", payload)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly {
		t.Fatal("cookie")
	}
	raw, _ := json.Marshal(a.login)
	if bytes.Contains(raw, []byte("testing123456")) {
		t.Fatal("password storage")
	}
	if login := call("127.0.0.1", "{\"Op\":\"login\",\"Password\":\"testing123456\"}"); login.Code != 200 {
		t.Fatal("local login after initialization", login.Body.String())
	}
	for range 5 {
		call("127.0.0.1", "{}")
	}
	if !time.Now().Before(a.tries["127.0.0.1"].Until) {
		t.Fatal("limit")
	}
}
func TestLocalKey(t *testing.T) {
	fixture(t)
	encoded, err := protect("test-only-local-dummy", false)
	if err != nil {
		t.Fatal(err)
	}
	v, err := protect(encoded, true)
	if err != nil || v != "test-only-local-dummy" {
		t.Fatal("local key round trip", err)
	}
}
func TestModRollback(t *testing.T) {
	fixture(t)
	for _, p := range []string{"old", "new"} {
		os.Mkdir(p, 0700)
		os.WriteFile(filepath.Join(p, "filelist.xml"), []byte("<contentpackage name=\""+p+"\"/>"), 0600)
	}
	if err := swapMod("old", "new", "backup"); err != nil {
		t.Fatal(err)
	}
	if err := swapMod("old", "backup", "history"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile("old/filelist.xml")
	if !strings.Contains(string(b), "old") {
		t.Fatal(string(b))
	}
}
func TestTail(t *testing.T) {
	fixture(t)
	a.demo = false
	defer func() { a.demo = true }()
	a.game.offsets = map[string]int64{}
	dir := filepath.Join(a.c.Root, "ServerLogs")
	os.MkdirAll(dir, 0700)
	p := filepath.Join(dir, "run.txt")
	os.WriteFile(p, []byte("existing\n"), 0600)
	tail(true)
	os.WriteFile(p, []byte("existing\nnew\npartial"), 0600)
	tail(false)
	tail(false)
	os.WriteFile(p, []byte("existing\nnew\npartial line\n"), 0600)
	tail(false)
	os.WriteFile(p, []byte("rotated\n"), 0600)
	tail(false)
	rows := history(0, "", "", 10)
	if len(rows) != 3 || rows[1].Msg != "partial line" {
		t.Fatal(rows)
	}
}
