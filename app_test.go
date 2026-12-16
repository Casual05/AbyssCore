package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	a.demo = true
	a.login = Login{}
	a.game = Game{}
	a.busy = ""
	clear(a.sessions)
	clear(a.tries)
	if e := initDB(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.db.Close() })
	demoFiles()
}
func TestEvents(t *testing.T) {
	fixture(t)
	a.game.players = map[string]int64{}
	a.game.secret = "roompass"
	for _, s := range []string{"Round started.", "小明已加入服务器", "Diver joined the server", "Diver has died (Cause of death: 缺氧)", "小明已离开服务器", "round ended.", "password=hidden", "roompass", "Bearer abc", "api_key: test", "sk-123456789"} {
		event("终端", s)
	}
	event("游戏", "小明已加入服务器")
	rows := history(0, "", "", 100)
	if len(rows) != 11 || len(a.game.players) != 1 {
		t.Fatal(rows)
	}
	for _, v := range rows[6:] {
		if v.Msg != "[已过滤敏感行]" {
			t.Fatal(v)
		}
	}
	r := report()
	if r["rounds"].([]J)[0]["peak"] != 2 || r["causes"].(map[string]int)["缺氧"] != 1 {
		t.Fatal(r)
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
	for range 5 {
		call("127.0.0.1", "{}")
	}
	if !time.Now().Before(a.tries["127.0.0.1"].Until) {
		t.Fatal("limit")
	}
}
func TestLocalKey(t *testing.T) {
	encoded, err := protect("test-only-local-dummy", false)
	if err != nil {
		t.Fatal(err)
	}
	v, err := protect(encoded, true)
	if err != nil || v != "test-only-local-dummy" {
		t.Fatal("DPAPI round trip", err)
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
