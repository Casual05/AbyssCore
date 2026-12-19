package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func epTestTar(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for k, b := range files {
		if e := tw.WriteHeader(&tar.Header{Name: k, Size: int64(len(b)), Mode: 0644}); e != nil {
			t.Fatal(e)
		}
		if _, e := tw.Write(b); e != nil {
			t.Fatal(e)
		}
	}
	if tw.Close() != nil || gz.Close() != nil {
		t.Fatal("tar close")
	}
	return buf.Bytes()
}

// Only read file resources; never load the patch or run the server.
func epFixture(t *testing.T) (epPackage, []byte) {
	t.Helper()
	asset := os.Getenv("EP_TEST_ARCHIVE")
	fixture(t)
	var raw []byte
	if asset != "" {
		var e error
		raw, e = os.ReadFile(asset)
		if e != nil {
			t.Fatal(e)
		}
	} else {
		path := filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll")
		dll, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		v, e := epVersion(path)
		if e != nil {
			t.Fatal(e)
		}
		files := map[string][]byte{}
		for name := range epAllowed {
			files[name] = []byte("sample " + name)
		}
		files[epDLL] = dll
		files[epDeps] = []byte(fmt.Sprintf(`{"runtimeTarget":{"name":"net/win-x64"},"targets":{"net/win-x64":{"DedicatedServer/%s":{}}}}`, v))
		raw = epTestTar(t, files)
	}
	pkg, e := readEP(raw)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("verified package", pkg.Version, len(pkg.Files))
	putFile(t, filepath.Join(a.c.Root, "DedicatedServer.exe"), "do not run")
	putFile(t, filepath.Join(a.c.Root, epDLL), string(pkg.Files[epDLL])+"original")
	putFile(t, filepath.Join(a.c.Root, "BarotraumaCore.dll"), "old")
	return pkg, raw
}

func TestEPRelease(t *testing.T) {
	pkg, raw := epFixture(t)
	hash := digest(raw)
	old := epClient
	t.Cleanup(func() { epClient = old })
	downloads := 0
	epClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 200}
		switch r.URL.String() {
		case epAPI:
			res.StatusCode = 403
			res.Body = io.NopCloser(strings.NewReader(""))
		case epBase + "expanded_assets/Release":
			tags := `<clipboard-copy aria-label="Copy to clipboard digest for BarotraumaEP-windows-Server-x64_workshop.tar.gz" value="sha256:` + strings.Repeat("0", 64) + `"></clipboard-copy><clipboard-copy aria-label="Copy to clipboard digest for ` + epAsset + `" value="sha256:` + hash + `"></clipboard-copy>`
			res.Body = io.NopCloser(strings.NewReader(tags))
		case epDownload:
			downloads++
			res.Body = io.NopCloser(bytes.NewReader(raw))
		default:
			t.Fatal("unexpected URL")
		}
		return res, nil
	})}
	root := a.c.Root
	s := epLocal(a.c)
	check := func(op string) error { return runEP(Request{Op: op, Name: s.Backup}, &s, func(string) {}) }
	if e := check("ep.check"); e != nil || s.Installed || s.Local != pkg.Version || s.Remote != s.Local || s.Hash != hash {
		t.Fatal(s, e)
	}
	if _, e := os.Stat(filepath.Join(root, epBackupDir)); !os.IsNotExist(e) {
		t.Fatal("check wrote to install directory")
	}
	if e := runEP(Request{Op: "ep.install", Hash: strings.Repeat("0", 64)}, &s, func(string) {}); e == nil || !strings.Contains(e.Error(), "发布已变化") {
		t.Fatal("accepted a release change after confirmation", e)
	}
	s.Local = "0.0.1.2"
	if e := check("ep.install"); e == nil || !strings.Contains(e.Error(), "版本不匹配") {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(root, epBackupDir)); !os.IsNotExist(e) {
		t.Fatal("mismatch created backup")
	}
	if external() {
		t.Skip("external server present")
	}
	s = epLocal(a.c)
	if e := check("ep.install"); e != nil || !s.Installed {
		t.Fatal(s, e)
	}
	s = epLocal(a.c)
	origBackup := s.Backup
	if origBackup == "" {
		t.Fatal("missing backup")
	}
	if e := check("ep.install"); e != nil || !s.Installed || downloads != 1 {
		t.Fatal(s, e, downloads)
	}
	if s.Backup != origBackup {
		t.Fatal("overwrote existing backup")
	}
	if e := check("ep.rollback"); e != nil {
		t.Fatal(e)
	}
	original, e := os.ReadFile(filepath.Join(root, epDLL))
	if e != nil || !bytes.Equal(original, append(bytes.Clone(pkg.Files[epDLL]), "original"...)) {
		t.Fatal("rollback")
	}
	if _, e = os.Stat(filepath.Join(root, "HttpContent")); !os.IsNotExist(e) {
		t.Fatal("HTTP files remained")
	}
	if _, e = epArchive(context.Background(), strings.Repeat("e", 64)); e == nil {
		t.Fatal("bad digest accepted")
	}
}

func TestEPFailure(t *testing.T) {
	pkg, raw := epFixture(t)
	if external() {
		t.Skip("external server present")
	}
	r, e := os.OpenRoot(a.c.Root)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	n := 0
	_, e = installEP(r, pkg, digest(raw), func(r *os.Root, name string, b []byte) error {
		n++
		if n == 4 {
			return errors.New("simulated file lock")
		}
		return epWrite(r, name, b)
	})
	if e == nil || !strings.Contains(e.Error(), "已恢复原文件") {
		t.Fatal(e)
	}
	old, _, e := epRead(r, "BarotraumaCore.dll")
	if e != nil || string(old) != "old" {
		t.Fatal("overwritten original")
	}
	if _, e := r.Stat("BarotraumaCore.pdb"); !os.IsNotExist(e) {
		t.Fatal("new files were not removed")
	}
	if err := epGuard(a.c.Root); err != nil {
		t.Fatal(err)
	}
	b, e := installEP(r, pkg, digest(raw), epWrite)
	if e != nil {
		t.Fatal(e)
	}
	putFile(t, filepath.Join(a.c.Root, epBackupDir, b.ID, "BarotraumaCore.dll"), "modified")
	if e = epRestore(r, b); e == nil {
		t.Fatal("accepted corrupt backup")
	}
	if remaining, e := epChanges(r, pkg); e != nil || len(remaining) > 0 {
		t.Fatal("partial restoration")
	}
}

func TestEPGuardrails(t *testing.T) {
	fixture(t)
	for _, path := range []string{"../DedicatedServer.dll", "serversettings.xml", "DedicatedServer.exe", "Data/clientpermissions.xml", "HttpContent/../secret"} {
		if _, e := readEP(epTestTar(t, map[string][]byte{path: []byte("x")})); e == nil || !strings.Contains(e.Error(), "非预期") {
			t.Fatal(path, e)
		}
	}
	if _, e := epAction(Request{Op: "ep.install"}); e == nil {
		t.Fatal("allowed demo install")
	}
	a.demo = false
	defer func() { a.demo = true }()
	putFile(t, filepath.Join(a.c.Root, "DedicatedServer.exe"), "test")
	if _, e := epAction(Request{Op: "ep.install", Value: "other"}); e == nil {
		t.Fatal("accepted wrong target")
	}
	if err := save(epKey(a.c.Root), epBackup{ID: "unfinished", Pending: true}); err != nil {
		t.Fatal(err)
	}
	if epGuard(a.c.Root) == nil {
		t.Fatal("ignored interrupted install")
	}
	if _, e := epAction(Request{Op: "ep.check", Value: a.c.Root}); e == nil {
		t.Fatal("pending")
	}
}

func TestEPLive(t *testing.T) {
	if os.Getenv("EP_TEST_LIVE") != "1" {
		t.Skip("opt-in GitHub check")
	}
	fixture(t)
	ctx := context.Background()
	h, e := epReleaseDigest(ctx)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := epArchive(ctx, h)
	if e != nil {
		t.Fatal(e)
	}
	p, e := readEP(raw)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("GitHub Release", p.Version, len(p.Files), h)
}

func TestEPAPIDigest(t *testing.T) {
	old := epClient
	t.Cleanup(func() { epClient = old })
	hash := strings.Repeat("a", 64)
	epClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != epAPI {
			t.Fatal("unexpected fallback")
		}
		body := fmt.Sprintf(`{"tag_name":"Release","assets":[{"name":"%s","digest":"sha256:%s","browser_download_url":"%s"}]}`, epAsset, hash, epDownload)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if got, e := epReleaseDigest(context.Background()); e != nil || got != hash {
		t.Fatal(got, e)
	}
}

func TestEPVersions(t *testing.T) {
	pkg, _ := epFixture(t)
	r, err := os.OpenRoot(a.c.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	// A stale result from a prior check must never authorize a write.
	putFile(t, filepath.Join(a.c.Root, epDLL), "invalid assembly")
	if s := epLocal(a.c); !s.Failed || s.Local != "" || !strings.Contains(s.Message, epDLL) {
		t.Fatal(s)
	}
	if _, e := installEP(r, pkg, "", epWrite); e == nil || !strings.Contains(e.Error(), "不匹配") {
		t.Fatal(e)
	}
	if _, e := r.Stat(epBackupDir); !os.IsNotExist(e) {
		t.Fatal("created backup for unreadable DLL")
	}
	for _, test := range []struct{ platform, version string }{{"linux-x64", pkg.Version}, {"win-x64", "0.0.0.1"}} {
		pkg.Files[epDeps] = []byte(fmt.Sprintf(`{"runtimeTarget":{"name":"net/%[1]s"},"targets":{"net/%[1]s":{"DedicatedServer/%[2]s":{}}}}`, test.platform, test.version))
		if _, e := readEP(epTestTar(t, pkg.Files)); e == nil || !strings.Contains(e.Error(), "依赖清单") {
			t.Fatal(e)
		}
	}
}

func TestEPResumeRestore(t *testing.T) {
	pkg, raw := epFixture(t)
	if external() {
		t.Skip("external server present")
	}
	r, err := os.OpenRoot(a.c.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, err := installEP(r, pkg, digest(raw), epWrite)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(a.c.Root, "BarotraumaCore.dll"), "after another update")
	if err = epRestore(r, b); err == nil || !strings.Contains(err.Error(), "其他程序修改") {
		t.Fatal(err)
	}
	if err = epGuard(a.c.Root); err != nil {
		t.Fatal(err)
	}
	// Simulate interruption after one original has already been restored.
	putFile(t, filepath.Join(a.c.Root, "BarotraumaCore.dll"), "old")
	b.Pending = true
	if err = save(epKey(a.c.Root), b); err != nil {
		t.Fatal(err)
	}
	if epGuard(a.c.Root) == nil {
		t.Fatal("allowed startup during pending restore")
	}
	status := epLocal(a.c)
	if !status.Pending || status.Backup != b.ID {
		t.Fatal(status)
	}
	if err = runEP(Request{Op: "ep.rollback", Name: b.ID}, &status, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if err = epGuard(a.c.Root); err != nil {
		t.Fatal(err)
	}
	for _, c := range b.Changes {
		if _, h, e := epRead(r, c.Name); e != nil || h != c.Before {
			t.Fatal("failed to restore", c.Name, e)
		}
	}
}
