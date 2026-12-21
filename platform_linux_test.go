package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestLinuxPanelLock(t *testing.T) {
	t.Chdir(t.TempDir())
	old := unix.Umask(0077)
	defer unix.Umask(old)
	unlock, err := lockPanel()
	if err != nil {
		t.Fatal(err)
	}
	if second, err := lockPanel(); err == nil {
		second()
		t.Error("duplicate instance accepted")
	}
	unlock()
	unlock, err = lockPanel()
	if err != nil {
		t.Fatal("released lock still held", err)
	}
	unlock()
}

func TestLinuxSecrets(t *testing.T) {
	fixture(t)
	if st, err := os.Stat(secretPath); err != nil || st.Size() != 32 || st.Mode().Perm() != 0600 {
		t.Fatal("private file", st, err)
	}
	const input = "private-demo-key-only"
	if err := configure(Request{Config: a.c, Value: input}); err != nil {
		t.Fatal(err)
	}
	first := a.login.Key
	second, err := protect(input, false)
	if err != nil || strings.Contains(first, input) || first == second {
		t.Fatal("key storage", err)
	}
	if _, err := protect(first+"a", true); err == nil {
		t.Fatal("invalid authentication tag")
	}
	if _, err := protect("\"legacyDPAPI\"", true); err == nil {
		t.Fatal("foreign ciphertext")
	}
	event("终端", "password=sensitive-demo")
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := initDB(); err != nil {
		t.Fatal(err)
	}
	if got, err := protect(a.login.Key, true); err != nil || got != input {
		t.Fatal("key after restart", err)
	}
	if got := history(0, "sensitive-demo", "", 1); len(got) != 1 {
		t.Fatal("private log after restart")
	}
	if err := os.Chmod(secretPath, 0644); err != nil {
		t.Fatal(err)
	}
	if err := initSecrets(); err == nil {
		t.Fatal("world-readable key accepted")
	}
	if err := os.Rename(secretPath, secretPath+".bak"); err != nil {
		t.Fatal(err)
	}
	if err := initSecrets(); err == nil {
		t.Fatal("silently regenerated lost key")
	}
	if err := os.Symlink("abyss.key.bak", secretPath); err != nil {
		t.Fatal(err)
	}
	if err := initSecrets(); err == nil {
		t.Fatal("symlinked key accepted")
	}
}

func TestLinuxLayout(t *testing.T) {
	fixture(t)
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("STEAMCMD_DIR", "")
	root := a.c.Root
	exe := filepath.Join(root, serverName)
	putFile(t, exe, "test")
	if (Paths{Root: root}.resolve()).validate() == nil {
		t.Fatal("accepted a non-executable")
	}
	if err := os.Chmod(exe, 0700); err != nil {
		t.Fatal(err)
	}
	if isExe(exe, "dedicatedserver") {
		t.Fatal("case folded launcher name")
	}
	named := filepath.Join(base, serverName)
	if err := os.Mkdir(named, 0700); err != nil {
		t.Fatal(err)
	}
	if got := (Paths{Root: named}).resolve().Root; got != named {
		t.Fatalf("mistook the install directory for its executable: %q", got)
	}
	p := Paths{Root: exe}.resolve()
	if p.Root != root || p.DataHome != filepath.Join(base, ".local", "share") || !p.defaultSaves() {
		t.Fatal(p)
	}
	xdg := filepath.Join(base, "xdg")
	t.Setenv("XDG_DATA_HOME", xdg)
	installed := filepath.Join(gameData(xdg), "WorkshopMods", "Installed")
	if err := os.MkdirAll(installed, 0700); err != nil {
		t.Fatal(err)
	}
	p = Paths{Root: root}.resolve()
	if p.DataHome != xdg || p.Mods != installed || p.Saves != filepath.Join(gameData(xdg), "Multiplayer") {
		t.Fatal(p)
	}
	if _, err := os.Stat(p.Saves); !os.IsNotExist(err) {
		t.Fatal("detect modified files")
	}
	a.demo = false
	if _, err := savePaths(Config{Root: root}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(a.c.Saves); err != nil || !st.IsDir() {
		t.Fatal("missing default folder")
	}
	putFile(t, filepath.Join(gameData(xdg), "Data", "clientpermissions.xml"), "<ClientPermissions/>")
	if v, err := savedPermissions(); err != nil || v.(J)["missing"] != nil {
		t.Fatal("XDG fallback", v, err)
	}
	config := filepath.Join(base, "config")
	putFile(t, filepath.Join(config, "serversettings.xml"), "<serversettings ServerName=\"Separate\"/>")
	putFile(t, filepath.Join(config, "config_player.xml"), "<config savepath=\"Custom Saves\"/>")
	alt := Paths{Root: root, ConfigDir: config}.resolve()
	if alt.Saves != filepath.Join(root, "Custom Saves", "Multiplayer") {
		t.Fatal("custom save path", alt)
	}
	alt.apply(&a.c)
	v, err := settings(Request{})
	if err != nil || v.(J)["fields"].(map[string]string)["ServerName"] != "Separate" {
		t.Fatal(err)
	}
	if _, err := settings(Request{Op: "settings.save", Hash: v.(J)["hash"].(string), Fields: map[string]string{"ServerName": "Saved"}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(config, "serversettings.xml")); !strings.Contains(string(b), "Saved") {
		t.Fatal("wrong configuration destination")
	}
	if b, _ := os.ReadFile(filepath.Join(root, "serversettings.xml")); strings.Contains(string(b), "Saved") {
		t.Fatal("modified default configuration")
	}
}

func TestLinuxPathsAndSymlinks(t *testing.T) {
	fixture(t)
	dir := t.TempDir()
	link := filepath.Join(dir, "linked")
	if err := os.Symlink(a.c.Saves, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Join(link, "Demo.save"), filepath.Join(link, "new", "folder")} {
		if !reparse(path) || checkNewPath(path) == nil {
			t.Fatal("followed link", path)
		}
	}
	if err := checkBackupRoot(Config{Saves: a.c.Saves, Backups: filepath.Join(link, "new")}); err == nil {
		t.Fatal("linked backup path")
	}
	upper := a.c
	lower := a.c
	lower.Root = strings.ToLower(upper.Root) + "/test"
	upper.Root = strings.ToLower(upper.Root) + "/Test"
	if epKey(upper.Root) == epKey(lower.Root) || workshopKey(upper) == workshopKey(lower) || receiptKey(upper.Root) == receiptKey(lower.Root) {
		t.Fatal("cache collision")
	}
	putFile(t, filepath.Join(a.c.Saves, "demo.save"), "different")
	putFile(t, filepath.Join(a.c.Saves, "demo_CharacterData.xml"), "<lower/>")
	if err := backup(); err != nil {
		t.Fatal(err)
	}
	records, err := campaignArchives(a.c)
	if err != nil || len(records) != 1 {
		t.Fatal("archive", err)
	}
	putFile(t, filepath.Join(a.c.Saves, "demo.save"), "changed")
	if err := restore(records[0].Name); err != nil {
		t.Fatal(err)
	}
	checkFile(t, filepath.Join(a.c.Saves, "demo.save"), "different")
	checkFile(t, filepath.Join(a.c.Saves, "Demo.save"), "simulation")
	checkFile(t, filepath.Join(a.c.Saves, "demo_CharacterData.xml"), "<lower/>")
	checkFile(t, filepath.Join(a.c.Saves, "Demo_CharacterData.xml"), "<CharacterData/>")
	putFile(t, filepath.Join(localMods(), "sonar", "filelist.xml"), "<contentpackage name=\"lower\"/>")
	view, err := mods(Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.(J)["items"].(map[string]*Mod)) != 3 {
		t.Fatal("mod names collided")
	}
}

func TestLinuxSteamCommand(t *testing.T) {
	fixture(t)
	a.demo = false
	a.shutdown = context.Background()
	base := t.TempDir()
	exe := filepath.Join(base, "bin", "steamcmd")
	library := filepath.Join(base, "Steam Library")
	workshop := filepath.Join(base, "custom", "steamapps", "workshop", "content", "602960")
	if err := os.MkdirAll(library, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ABYSS_TEST_WORKSHOP", workshop)
	script := "#!/bin/sh\npwd > ran-in\nprintf '%s\\n' \"$@\" > args\n" +
		"if [ \"$1\" = +force_install_dir ] && [ \"$3\" = +login ] && [ \"$5\" = +app_update ]; then echo \"$ABYSS_TEST_UPDATE\"; exit 0; fi\n" +
		"mkdir -p \"$ABYSS_TEST_WORKSHOP/115\"\n" +
		"echo '<contentpackage name=\"from-explicit-cache\" steamworkshopid=\"115\"/>' > \"$ABYSS_TEST_WORKSHOP/115/filelist.xml\"\n" +
		"printf '\\033[32mSuccess.\\033[0m Downloaded item 115 to \"\\033[1m%s/115\\033[0m\"\\n' \"$ABYSS_TEST_WORKSHOP\"\n"
	putFile(t, exe, script)
	if err := os.Chmod(exe, 0700); err != nil {
		t.Fatal(err)
	}
	putLauncher(t)
	if _, err := savePaths(Config{Root: a.c.Root, Steam: filepath.Dir(exe), SteamLibrary: library, Workshop: workshop}); err != nil {
		t.Fatal(err)
	}
	if a.c.Steam != exe || workshopPath(a.c) != workshop {
		t.Fatal(a.c)
	}
	run := func(req Request) {
		a.Lock()
		err := steam(req)
		a.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		waitForGame(t, func() bool { return a.busy == "" })
	}
	for _, test := range []struct{ output, want string }{
		{"Success! App '1026340' fully installed.", "服务端更新命令完成"},
		{"\x1b[0;32mSuccess!\x1b[0m App '1026340' fully installed.", "服务端更新命令完成"},
		{"Success! App '1026340' already up to date.", "服务端更新命令完成"},
		{"Error! App '1026340' state is 0x2 after update job.", "SteamCMD 返回错误"},
		{"Success! App '1026340' fully installed.\n\x1b[31mError!\x1b[0m App '1026340' state is 0x2 after update job.", "SteamCMD 返回错误"},
		{"ERROR! Failed to install app '1026340' (Missing configuration)", "SteamCMD 返回错误"},
		{"Success! App '602960' fully installed.", "SteamCMD 未确认服务端更新成功"},
		{"Unloading Steam API...OK", "SteamCMD 未确认服务端更新成功"},
	} {
		t.Setenv("ABYSS_TEST_UPDATE", test.output)
		run(Request{Op: "update"})
		last := history(0, "", "", 1)
		if len(last) != 1 || !strings.Contains(last[0].Msg, test.want) {
			t.Fatalf("SteamCMD %q: got %v, expected %q", test.output, last, test.want)
		}
	}
	checkFile(t, filepath.Join(library, "ran-in"), library+"\n")
	checkFile(t, filepath.Join(library, "args"), "+force_install_dir\n"+a.c.Root+"\n+login\nanonymous\n+app_update\n1026340\nvalidate\n+quit\n")
	w := currentWorkshop()
	w.Entries["115"] = workshopEntry{200, time.Now().Unix()}
	run(Request{Op: "workshop", Order: []string{"115"}})
	if a.progress.Updated != 1 || len(a.progress.Failed) != 0 {
		t.Fatalf("explicit cache not installed: %+v", a.progress)
	}
	if _, err := os.Stat(filepath.Join(localMods(), "115", "filelist.xml")); err != nil {
		t.Fatal(err)
	}
	checkFile(t, filepath.Join(library, "args"), "+force_install_dir\n"+library+"\n+login\nanonymous\n+workshop_download_item\n602960\n115\n+quit\n")
	// The selected cache contains an older copy, but Steam reported
	// downloading into a different library. Do not overwrite the game.
	t.Setenv("ABYSS_TEST_WORKSHOP", filepath.Join(base, "second"))
	putFile(t, filepath.Join(workshop, "115", "filelist.xml"), "<contentpackage name=\"stale\"/>")
	w.Entries["115"] = workshopEntry{300, time.Now().Unix()}
	run(Request{Op: "workshop", Order: []string{"115"}})
	if a.progress.Updated != 0 || len(a.progress.Failed) != 1 || !strings.Contains(a.progress.Failed[0], "实际下载") {
		t.Fatalf("unexpected result for wrong download path: %+v", a.progress)
	}
	checkFile(t, filepath.Join(localMods(), "115", "filelist.xml"), "<contentpackage name=\"from-explicit-cache\" steamworkshopid=\"115\"/>\n")
}

func TestLinuxRejectsLinkedModContents(t *testing.T) {
	fixture(t)
	root := localMods()
	dst := filepath.Join(root, "123")
	src := filepath.Join(t.TempDir(), "123")
	bak := filepath.Join(t.TempDir(), "old")
	putFile(t, filepath.Join(dst, "filelist.xml"), "<contentpackage name=\"original\"/>")
	putFile(t, filepath.Join(src, "filelist.xml"), "<contentpackage name=\"replacement\"/>")
	putFile(t, filepath.Join(src, "assets", "cover.txt"), "cover")
	if err := os.Symlink("cover.txt", filepath.Join(src, "assets", "link.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := installPackage(root, dst, src, bak, "123", 0); err == nil {
		t.Fatal("copied linked workshop file")
	}
	if err := swapMod(dst, src, bak); err == nil {
		t.Fatal("restored a backup containing a symlink")
	}
	checkFile(t, filepath.Join(dst, "filelist.xml"), "<contentpackage name=\"original\"/>")
}

func TestLinuxRejectsMigratedWindowsPaths(t *testing.T) {
	fixture(t)
	const root = "D:\\games\\baro"
	if err := save("config", Config{Root: root, AutoGame: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := initDB(); err == nil || !strings.Contains(err.Error(), "-home") {
		t.Fatal("foreign config accepted", err)
	}
	var stored Config
	if err := load("config", &stored); err != nil || stored.Root != root || !stored.AutoGame {
		t.Fatal("foreign config was changed", err)
	}
}
