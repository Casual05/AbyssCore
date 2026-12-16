package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerFields(t *testing.T) {
	fixture(t)
	v, e := settings(Request{})
	if e != nil {
		t.Fatal(e)
	}
	fields := v.(J)["fields"].(map[string]string)
	if len(fields) != 124 || fields["campaign_OxygenMultiplier"] != "0.4" {
		t.Fatal(len(fields))
	}
	_, e = settings(Request{Op: "settings.save", Hash: v.(J)["hash"].(string), Fields: map[string]string{"campaign_OxygenMultiplier": "0.73", "BanAfterWrongPassword": "True"}})
	if e != nil {
		t.Fatal(e)
	}
	d, _, e := xmlFile("serversettings.xml")
	if e != nil || d.Root().SelectElement("campaignsettings").SelectAttrValue("OxygenMultiplier", "") != "0.73" || d.Root().SelectAttrValue("BanAfterWrongPassword", "") != "True" {
		t.Fatal(e)
	}
}
func TestSteamLayout(t *testing.T) {
	fixture(t)
	base := filepath.Join(t.TempDir(), "steamcmd")
	root := filepath.Join(base, "steamapps", "common", "Barotrauma Dedicated Server")
	steam := filepath.Join(base, "steamcmd.exe")
	cache := filepath.Join(base, "steamapps", "workshop", "content", "602960")
	os.MkdirAll(root, 0700)
	os.WriteFile(steam, nil, 0600)
	os.WriteFile(filepath.Join(root, "DedicatedServer.exe"), nil, 0600)
	p := Paths{Root: root}.resolve()
	if p.Steam != steam || p.Workshop != cache || p.validate() != nil {
		t.Fatal(p)
	}
	if (Paths{Steam: steam}.resolve()) != p {
		t.Fatal("reverse resolution")
	}
	alt := filepath.Join(base, "other")
	if (Paths{Steam: steam, Workshop: alt}.resolve()).Workshop != alt {
		t.Fatal("override")
	}
	a.demo = false
	defer func() { a.demo = true }()
	a.game.cmd = &exec.Cmd{}
	if _, e := savePaths(Config{Root: root}); e != nil || a.c.Root == root {
		t.Fatal(e)
	}
	a.game.cmd = nil
	if e := activatePaths(); e != nil || paths(a.c) != p {
		t.Fatal(e)
	}
	os.MkdirAll(filepath.Join(cache, "123"), 0700)
	os.WriteFile(filepath.Join(cache, "123", "filelist.xml"), []byte("<contentpackage name=\"A\"/>"), 0600)
	ids, e := cached(a.c)
	if e != nil || len(ids) != 1 || ids[0] != "123" {
		t.Fatal(ids, e)
	}
	a.demo = true
	os.MkdirAll(filepath.Join(localMods(), "123"), 0700)
	os.WriteFile(filepath.Join(localMods(), "123", "filelist.xml"), []byte("<contentpackage name=\"A\"/>"), 0600)
	os.WriteFile(filepath.Join(root, "config_player.xml"), []byte("<config><contentpackages><regularpackages/></contentpackages></config>"), 0600)
	data, e := mods(Request{})
	if e != nil {
		t.Fatal(e)
	}
	key := filepath.ToSlash(filepath.Join(localMods(), "123", "filelist.xml"))
	if data.(J)["items"].(map[string]*Mod)[key].ID != "123" {
		t.Fatal("numeric folder id")
	}
	_, e = mods(Request{Op: "mods.save", Order: []string{key}, Hash: data.(J)["hash"].(string)})
	if e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(root, "config_player.xml"))
	if !strings.Contains(string(b), "LocalMods/123/filelist.xml") || strings.Contains(string(b), "steamapps") {
		t.Fatal(string(b))
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestGoRequests(t *testing.T) {
	fixture(t)
	session := savedSession()
	if session == "" || savedSession() != session {
		t.Fatal("unstable session")
	}
	status := 400
	c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		var b J
		json.NewDecoder(r.Body).Decode(&b)
		if b["model"] != "kimi-k3" || r.Header.Get("x-opencode-session") != session || !strings.HasPrefix(r.UserAgent(), "AbyssCore/") || r.URL.String() != goBase+"/openai/v1/chat/completions" {
			t.Fatal("missing Go metadata")
		}
		resp := "{\"error\":{\"message\":\"invalid model dummy-value\"}}"
		if status == 200 {
			resp = "{\"choices\":[{\"message\":{\"content\":\"ok\"}}]}"
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(resp))}, nil
	})}
	call := func() (string, error) {
		return goCall(c, " opencode-go/kimi-k3 ", "dummy-value", session, []string{"test"})
	}
	if _, e := call(); e == nil || !strings.Contains(e.Error(), "invalid model") || strings.Contains(e.Error(), "dummy-value") {
		t.Fatal(e)
	}
	status = 200
	if v, e := call(); e != nil || v != "ok" {
		t.Fatal(v, e)
	}
}
func TestTLSLogging(t *testing.T) {
	var b bytes.Buffer
	l := serverLog{&b}
	for _, addr := range []string{"127.0.0.1:50834: EOF", "[::1]:20: EOF", "127.0.0.1:8: remote error: tls: unknown certificate", "192.0.2.3:8: EOF"} {
		l.Write([]byte("http: TLS handshake error from " + addr + "\n"))
	}
	if strings.Count(b.String(), "handshake") != 2 || !strings.Contains(b.String(), "unknown certificate") || !strings.Contains(b.String(), "192.0.2.3") {
		t.Fatal(b.String())
	}
}
