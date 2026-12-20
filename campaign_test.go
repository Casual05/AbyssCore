package main

import (
	"archive/zip"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func campaignFind(t *testing.T, name string) campaignFile {
	t.Helper()
	files, e := scanCampaigns(a.c)
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range files {
		if f.Name == name {
			return f
		}
	}
	t.Fatal("missing", name)
	return campaignFile{}
}
func archiveList(t *testing.T, n int) []campaignArchive {
	t.Helper()
	rows, e := campaignArchives(a.c)
	if e != nil || len(rows) != n {
		t.Fatal(e, n, rows)
	}
	return rows
}
func checkFile(t *testing.T, p, want string) {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil || string(b) != want {
		t.Fatal(p, e, string(b))
	}
}
func TestCampaignPair(t *testing.T) {
	fixture(t)
	c := a.c
	n := "1.1 深海"
	file := n + ".save"
	xml := n + characterSuffix
	path := func(name string) string { return filepath.Join(c.Saves, name) }
	putFile(t, path(file), "main")
	putFile(t, path(xml), "<characters/>")
	for _, s := range []string{"." + file + ".bk0", "." + file + ".bk1", "." + xml + ".bk2", xml + ".bk3", "unrelated.xml", "1.1.save", "1.1_CharacterData.xml"} {
		putFile(t, path(s), "leave")
	}
	f := campaignFind(t, file)
	if f.XML != xml || f.Size != 4 || f.XMLSize != 13 {
		t.Fatal(f)
	}
	if e := runCampaign(c, Request{Op: "backup", Name: file, Hash: f.Fingerprint}); e != nil {
		t.Fatal(e)
	}
	r := archiveList(t, 1)[0]
	if r.Campaign != file || r.Kind != "单独备份" {
		t.Fatal(r)
	}
	all, e := readCampaignArchive(c, r.Name, r.Fingerprint)
	if e != nil || len(all) != 2 || string(all[file]) != "main" || string(all[xml]) != "<characters/>" {
		t.Fatal(all, e)
	}
	w := httptest.NewRecorder()
	a.Lock()
	download(w, httptest.NewRequest("GET", "/api/download?name="+url.QueryEscape(r.Name), nil))
	a.Unlock()
	if w.Code != 200 || w.Body.Len() != int(r.Size) {
		t.Fatal(w.Code, w.Body.Len())
	}
	putFile(t, path(xml), "changed")
	if e = runCampaign(c, Request{Op: "saves.delete", Name: file, Hash: f.Fingerprint}); e == nil {
		t.Fatal("allowed stale delete")
	}
	checkFile(t, path(file), "main")
	if e = restore(r.Name); e != nil {
		t.Fatal(e)
	}
	checkFile(t, path(xml), "<characters/>")
	archiveList(t, 2)
	f = campaignFind(t, file)
	if e = runCampaign(c, Request{Op: "saves.delete", Name: file, Hash: f.Fingerprint}); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path(file)); !os.IsNotExist(e) {
		t.Fatal("still present")
	}
	if _, e = os.Stat(path(xml)); !os.IsNotExist(e) {
		t.Fatal("character file still present")
	}
	for _, n := range []string{"." + file + ".bk0", "." + file + ".bk1", "." + xml + ".bk2", xml + ".bk3", "unrelated.xml", "1.1.save", "1.1_CharacterData.xml"} {
		checkFile(t, path(n), "leave")
	}
	var deleted campaignArchive
	for _, v := range archiveList(t, 3) {
		if v.Kind == "删除前备份" {
			deleted = v
		}
	}
	if deleted.Campaign != file {
		t.Fatal(deleted)
	}
	if e = restore(deleted.Name); e != nil {
		t.Fatal(e)
	}
	checkFile(t, path(file), "main")
	checkFile(t, path(xml), "<characters/>")
	if e = backup(); e != nil {
		t.Fatal(e)
	}
	for _, v := range archiveList(t, 4) {
		if v.Campaign == "" {
			zipped, e := readCampaignArchive(c, v.Name, "")
			if e != nil || len(zipped) != 6 {
				t.Fatal(e, len(zipped))
			}
			for name := range zipped {
				if strings.Contains(name, ".bk") {
					t.Fatal(name)
				}
			}
		}
	}
}

func TestCampaignWatch(t *testing.T) {
	fixture(t)
	start := time.Now()
	poll := func(sec int) { pollCampaigns(start.Add(time.Duration(sec) * time.Second)) }
	put := func(n, b string) { putFile(t, filepath.Join(a.c.Saves, n), b) }
	poll(0)
	archiveList(t, 0)
	put(".Demo.save.bk2", "old")
	put(".Demo_CharacterData.xml.bk1", "old")
	poll(2)
	poll(10)
	archiveList(t, 0)
	put("Demo.save", "round two")
	poll(12)
	poll(16)
	put("Demo_CharacterData.xml", "<two/>")
	poll(18)
	poll(22)
	archiveList(t, 0)
	poll(24)
	poll(26)
	r := archiveList(t, 1)[0]
	pair, e := readCampaignArchive(a.c, r.Name, r.Fingerprint)
	if e != nil || r.Kind != "自动备份" || string(pair["Demo.save"]) != "round two" || string(pair["Demo_CharacterData.xml"]) != "<two/>" {
		t.Fatal(e, r)
	}
	a.watcher = nil // restarting the process should not duplicate snapshots
	poll(30)
	poll(42)
	archiveList(t, 1)
	put("Demo_CharacterData.xml", "<three/>")
	poll(44)
	poll(50)
	poll(56)
	archiveList(t, 2)
	put("港口.save", "next")
	poll(58)
	put("港口_CharacterData.xml", "<ship/>")
	poll(62)
	poll(68)
	archiveList(t, 3)
	if e := os.Remove(filepath.Join(a.c.Saves, "Demo_CharacterData.xml")); e != nil {
		t.Fatal(e)
	}
	put("Demo.save", "round four")
	poll(70)
	poll(80)
	if campaignStatus().Error == "" {
		t.Fatal("missing pair not detected")
	}
	archiveList(t, 3)
	put("Demo_CharacterData.xml", "<four/>")
	poll(82)
	poll(88)
	archiveList(t, 4)
	a.c.AutoBackup = false
	put("Demo.save", "ignored")
	poll(96)
	poll(110)
	archiveList(t, 4)
}

func TestCampaignSafety(t *testing.T) {
	fixture(t)
	c := a.c
	f := campaignFind(t, "Demo.save")
	for _, key := range []string{"../file.zip", "a/b.zip", "campaigns/../../escape.zip", "campaigns/../file.zip", "campaigns/abc/other/save.zip", "campaigns/c:abc/x.zip", "x.xml", "other.zip:ads"} {
		if _, _, err := archivePath(c, key); err == nil {
			t.Fatal(key)
		}
	}
	putFile(t, filepath.Join(backupRoot(c), "invalid"), "ordinary file")
	bad := c
	bad.Backups = filepath.Join(backupRoot(c), "invalid")
	if err := runCampaign(bad, Request{Op: "saves.delete", Name: f.Name, Hash: f.Fingerprint}); err == nil {
		t.Fatal("deleted without backup")
	}
	checkFile(t, filepath.Join(c.Saves, "Demo.save"), "simulation")
	makeZip := func(names ...string) {
		f, e := os.Create(filepath.Join(backupRoot(c), "old.zip"))
		if e != nil {
			t.Fatal(e)
		}
		z := zip.NewWriter(f)
		for _, n := range names {
			w, e := z.Create(n)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = w.Write([]byte("older")); e != nil {
				t.Fatal(e)
			}
		}
		if z.Close() != nil || f.Close() != nil {
			t.Fatal("close")
		}
	}
	for _, names := range [][]string{{"../Demo.save"}, {"Demo.save", "Demo.SAVE"}, {"Demo.save", "someone_CharacterData.xml"}, {"Demo.save", "Demo.save.bk0"}, {"Demo.save", "settings.xml"}, {"Demo_CharacterData.xml"}} {
		makeZip(names...)
		if e := restore("old.zip"); e == nil {
			t.Fatal(names)
		}
		checkFile(t, filepath.Join(c.Saves, "Demo.save"), "simulation")
	}
	makeZip("Demo.save")
	if e := restore("old.zip"); e != nil {
		t.Fatal(e)
	}
	checkFile(t, filepath.Join(c.Saves, "Demo.save"), "older")
	checkFile(t, filepath.Join(c.Saves, "Demo_CharacterData.xml"), "<CharacterData/>")
	a.demo = false
	dir := filepath.Join(c.Root, "custom-archives")
	if e := configureBackups(Request{Value: c.Saves, Config: Config{Backups: dir, AutoBackup: true}}); e != nil {
		t.Fatal(e)
	}
	if e := runCampaign(a.c, Request{Op: "backup"}); e != nil {
		t.Fatal(e)
	}
	rows := archiveList(t, 1)
	if _, err := os.Stat(filepath.Join(dir, rows[0].Name)); err != nil {
		t.Fatal(err)
	}
	var saved Config
	if e := load("config", &saved); e != nil || saved.Backups != dir || !saved.AutoBackup {
		t.Fatal(e, saved)
	}
	if e := configureBackups(Request{Value: c.Saves, Config: Config{Backups: "relative"}}); e == nil {
		t.Fatal("relative directory")
	}
	a.demo = true
}

func TestCampaignRolling(t *testing.T) {
	fixture(t)
	a.c.AutoBackupKeep = 2
	start := time.Now()
	pollCampaigns(start)
	for i, name := range []string{"other.save", "Demo.save", "Demo.save", "Demo.save"} {
		now := start.Add(time.Duration(10*i+1) * time.Second)
		putFile(t, filepath.Join(a.c.Saves, name), strings.Repeat("round", i+1))
		pollCampaigns(now)
		pollCampaigns(now.Add(campaignQuietTime))
		time.Sleep(3 * time.Millisecond)
	}
	rows := archiveList(t, 3)
	var demo int
	for _, r := range rows {
		if r.Campaign == "Demo.save" {
			demo++
			b, err := readCampaignArchive(a.c, r.Name, r.Fingerprint)
			if err != nil || len(b["Demo.save"]) < 15 {
				t.Fatal(err, r)
			}
		}
	}
	if demo != 2 {
		t.Fatal(rows)
	}
	for _, kind := range []string{"手动", "删除前", "恢复前"} {
		if _, err := writeCampaignArchive(a.c, []campaignFile{campaignFind(t, "Demo.save")}, kind, true); err != nil {
			t.Fatal(err)
		}
	}
	foreign := filepath.Join(backupRoot(a.c), singleDir, "Demo", "自留-自动.zip")
	putFile(t, foreign, "keep")
	if err := configureBackups(Request{Value: a.c.Saves, Config: Config{AutoBackup: true, AutoBackupKeep: 1}}); err != nil {
		t.Fatal(err)
	}
	checkFile(t, foreign, "keep")
	rows = archiveList(t, 6)
	for _, r := range rows {
		if r.Campaign == "Demo.save" && automaticName.MatchString(filepath.Base(r.Name)) {
			b, err := readCampaignArchive(a.c, r.Name, r.Fingerprint)
			if err != nil || len(b["Demo.save"]) != 20 {
				t.Fatal(err, r)
			}
		}
	}
}

func BenchmarkCampaignArchives(b *testing.B) {
	c := Config{Backups: b.TempDir()}
	dir := filepath.Join(c.Backups, singleDir, "测试战役")
	if err := os.MkdirAll(dir, 0700); err != nil {
		b.Fatal(err)
	}
	for i := range 1000 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("20261220-120000.%03d-abcde-自动.zip", i)), nil, 0600); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if rows, err := campaignArchives(c); err != nil || len(rows) != 1000 {
			b.Fatal(err, len(rows))
		}
	}
}
