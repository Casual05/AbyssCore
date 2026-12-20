package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func putFile(t *testing.T, p, s string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestFieldLimits(t *testing.T) {
	fixture(t)
	for k, v := range map[string]string{"port": "1", "queryport": "65535", "MaxLagCompensation": "500", "KickAFKTime": "86400", "KillDisconnectedTime": "0", "AutoRestartInterval": "30.5", "SelectedLevelDifficulty": "90", "TraitorsMinPlayerCount": "255", "RespawnInterval": "600", "MaxTransportTime": "0", "TraitorProbability": "0.75", "campaign_ShopPriceMultiplier": "0.1"} {
		if e := validateNumber(k, v); e != nil {
			t.Error(k, v, e)
		}
	}
	data, _ := settings(Request{})
	for k, v := range map[string]string{"port": "0", "queryport": "027015", "TickRate": "61", "MaxPlayers": "2.2", "MaxLagCompensation": "501", "KickAFKTime": "86401", "KillDisconnectedTime": "NaN", "SelectedLevelDifficulty": "101", "TraitorDangerLevel": "0", "RespawnInterval": "9", "StartWhenClientsReadyRatio": "2", "campaign_OxygenMultiplier": "0.19", "campaign_FuelMultiplier": "2.1", "campaign_RepairFailMultiplier": "-1", "MaxPacketAmount": "1199", "NewCampaignDefaultSalary": "101"} {
		if _, e := settings(Request{Op: "settings.save", Hash: data.(J)["hash"].(string), Fields: map[string]string{k: v}}); e == nil {
			t.Fatal("accepted", k, v)
		}
	}
}
func TestPermissionsFile(t *testing.T) {
	fixture(t)
	putFile(t, filepath.Join(a.c.Root, "Data", "clientpermissions.xml"), `<ClientPermissions>
 <Client name="船员" accountid="Steam_12345" permissions="All"><command name="help"/></Client>
 <Client name="工程师" steamid="42" permissions="ManageMoney, SellSubItems"/>
 <Client name="访客" endpoint="127.0.0.1" preset="Observer"/>
 </ClientPermissions>`)
	d, e := savedPermissions()
	if e != nil {
		t.Fatal(e)
	}
	r := d.(J)["list"].([]PermissionRecord)
	if len(r) != 3 || r[0].Account != "Steam_12345" || r[0].Commands[0] != "help" || r[1].Account != "42" || r[2].Preset != "Observer" {
		t.Fatal("invalid permissions list")
	}
}
func TestDeleteInactive(t *testing.T) {
	fixture(t)
	v, e := mods(Request{})
	if e != nil {
		t.Fatal(e)
	}
	data := v.(J)
	del := func(folder string) Request {
		p := filepath.ToSlash(filepath.Join(localMods(), folder, "filelist.xml"))
		return Request{Op: "mods.delete", Value: p, Name: data["items"].(map[string]*Mod)[p].Fingerprint, Hash: data["hash"].(string)}
	}
	if deleteMod(del("Sonar")) == nil {
		t.Fatal("removed enabled package")
	}
	q := del("Map")
	q.Value = "../elsewhere"
	if deleteMod(q) == nil {
		t.Fatal("accepted path")
	}
	q = del("Map")
	if e := deleteMod(q); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(q.Value); !os.IsNotExist(e) {
		t.Fatal("not removed")
	}
	if files, _ := os.ReadDir(filepath.Join(a.c.Root, ".abyss-trash")); len(files) != 1 {
		t.Fatal("no recovery copy")
	}
	if deleteMod(q) == nil {
		t.Fatal("stale request accepted")
	}
}

func TestIncrementalWorkshop(t *testing.T) {
	fixture(t)
	c := a.c
	c.Steam = filepath.Join(c.Root, "steamcmd.exe")
	cache := workshopPath(c)
	add := func(base, dir, id, ts string) {
		putFile(t, filepath.Join(base, dir, "filelist.xml"), fmt.Sprintf(`<contentpackage name="mod" steamworkshopid="%s" installtime="%s"/>`, id, ts))
	}
	add(localMods(), "Workshop-101", "101", "300")
	add(localMods(), "Custom", "102", "100")
	add(cache, "102", "102", "")
	add(cache, "103", "103", "")
	add(cache, "104", "104", "")
	putFile(t, filepath.Join(filepath.Dir(filepath.Dir(cache)), "appworkshop_602960.acf"), `"AppWorkshop" { "WorkshopItemsInstalled" { "102" { "manifest" "42" "timeupdated" "200" } } "WorkshopItemDetails" { "103" { "timeupdated" "300" } } }`)
	if cacheTimes(cache)["102"] != 200 || cacheTimes(cache)["103"] != 0 {
		t.Fatal("cache version")
	}
	fetch := func(ids []string) ([]WorkshopItem, error) {
		var out []WorkshopItem
		for _, id := range ids {
			out = append(out, WorkshopItem{Publishedfileid: id, Consumer_app_id: 602960, Result: 1, Time_updated: 200})
		}
		return out, nil
	}
	calls := 0
	run := func(line func(string), args ...string) error {
		calls++
		if len(args) != 6 || args[2] != "+workshop_download_item" || args[4] != fmt.Sprint(102+calls) || slices.Contains(args, "validate") {
			t.Fatal(args)
		}
		if calls == 1 {
			line("Success. Downloaded item 103 to test folder")
			return nil
		}
		if _, e := os.Stat(filepath.Join(localMods(), "103", "filelist.xml")); e != nil {
			t.Fatal("next download started before installing previous mod")
		}
		line("ERROR! Download item 104 failed (Failure).")
		return fmt.Errorf("failed")
	}
	q := Request{Op: "workshop", Order: []string{"101", "102", "103", "104"}}
	maintainMods(c, q, run, fetch)
	p := a.progress
	if calls != 2 || p.Skipped != 1 || p.Done != 4 || p.Updated != 2 || len(p.Failed) != 1 {
		t.Fatalf("%+v", p)
	}
	if _, e := os.Stat(filepath.Join(localMods(), "104")); !os.IsNotExist(e) {
		t.Fatal("installed stale cache")
	}
	if _, e := os.Stat(filepath.Join(c.Root, ".abyss-backups", "102", "filelist.xml")); e != nil {
		t.Fatal(e)
	}
	if _, ts, e := manifest(filepath.Join(localMods(), "Custom"), "102"); e != nil || ts != 200 {
		t.Fatal(ts, e)
	}
	q.Order = q.Order[:3]
	maintainMods(c, q, run, fetch)
	if calls != 2 || a.progress.Skipped != 3 {
		t.Fatal("repeated download", a.progress)
	}
	if entries := history(0, "", "", 50); len(entries) != 2 || entries[0].Msg != "模组更新完成3/4，1个模组更新失败" {
		t.Fatal(entries)
	}
	if parseInstalled("2025Y 01M 01D 08HR 00MIN 00SEC UTC+8") != 1735689600 {
		t.Fatal("time zone")
	}
}
func TestLogRollAndAnalysis(t *testing.T) {
	fixture(t)
	if a.c.LogMB != 50 {
		t.Fatal("default")
	}
	a.c.LogMB = 1
	event("终端", "oldest"+strings.Repeat("x", 700000))
	event("终端", "kept"+strings.Repeat("y", 400000))
	if a.logBytes > 1<<20 || len(history(0, "oldest", "", 1)) != 0 || len(history(0, "kept", "", 1)) != 1 {
		t.Fatal("rotation")
	}
	if _, e := a.db.Exec("UPDATE events SET t=1"); e != nil {
		t.Fatal(e)
	}
	event("游戏", "Diver joined the server")
	event("终端", "Error: mod load")
	event("终端", "Running slowly (35 updates/s)!")
	event("终端", "token=demo123")
	a.Lock()
	w := httptest.NewRecorder()
	downloadLogs(w, httptest.NewRequest("GET", "/api/logs.txt?low=1", nil))
	a.Unlock()
	if w.Code != 200 || strings.Contains(w.Body.String(), "kept") || !strings.Contains(w.Body.String(), "token=demo123") || !strings.Contains(w.Body.String(), "低 TPS") {
		t.Fatal(w.Code, w.Body.Len())
	}
	diary := strings.Join(analysisLines("全船日记", "fakekey"), " ")
	report := strings.Join(analysisLines("错误报告", "fakekey"), " ")
	if !strings.Contains(diary, "Diver") || strings.Contains(diary, "Error") || !strings.Contains(report, "mod load") || strings.Contains(report, "Diver") || strings.Contains(diary+report, "demo123") {
		t.Fatal(diary, report)
	}
}
func TestPerformance(t *testing.T) {
	fixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dummy" || r.URL.Path != "/api/performance" {
			http.Error(w, "bad", 403)
			return
		}
		fmt.Fprintf(w, `{"sampledAtUtc":"%s","updatesPerSecond":43.1,"targetUpdateRate":60,"networkTickRate":20,"roundStarted":true}`, time.Now().UTC().Format(time.RFC3339))
	}))
	defer srv.Close()
	putFile(t, perfFile(a.c), fmt.Sprintf(`<PerformanceHttp enabled="true" host="*" port="%d" TokenEnabled="true" token="dummy"/>`, srv.Listener.Addr().(*net.TCPAddr).Port))
	s, status := readTPS(a.c)
	if status != "" || *s.UpdatesPerSecond != 43.1 {
		t.Fatal(status)
	}
	p := &a.game.perf
	for _, sec := range []int64{100, 102, 104, 117, 117} {
		p.record(sec, *s.UpdatesPerSecond, true)
	}
	if len(p.Points) != 4 || len(history(0, "", "低 TPS", 10)) != 2 {
		t.Fatal(p)
	}
	p.record(118, 15, false)
	p.record(305, 60, true)
	if len(p.Points) != 1 || len(history(0, "", "低 TPS", 10)) != 2 {
		t.Fatal("retention or pause handling")
	}
}
func TestUnknownAndOfflineWorkshop(t *testing.T) {
	fixture(t)
	c := a.c
	c.Steam = filepath.Join(c.Root, "steamcmd.exe")
	pkg := filepath.Join(localMods(), "202", "filelist.xml")
	putFile(t, pkg, `<contentpackage name="custom"/>`)
	noDownload := func(func(string), ...string) error { t.Fatal("unexpected download"); return nil }
	q := Request{Op: "workshop", Order: []string{"202"}}
	maintainMods(c, q, noDownload, func([]string) ([]WorkshopItem, error) { return nil, fmt.Errorf("offline") })
	if len(a.progress.Failed) != 1 || a.progress.Skipped != 0 {
		t.Fatal(a.progress)
	}
	fetch := func([]string) ([]WorkshopItem, error) {
		return []WorkshopItem{{Publishedfileid: "202", Consumer_app_id: 602960, Result: 1, Time_updated: 200}}, nil
	}
	maintainMods(c, q, noDownload, fetch)
	if !slices.Equal(a.progress.Unverified, []string{"202"}) || a.progress.Skipped != 1 {
		t.Fatal(a.progress)
	}
	q.VerifyUnknown = true
	maintainMods(c, q, func(line func(string), args ...string) error {
		putFile(t, filepath.Join(workshopPath(c), "202", "filelist.xml"), `<contentpackage name="custom"/>`)
		line("Success. Downloaded item 202")
		return nil
	}, fetch)
	if a.progress.Skipped != 1 || len(a.progress.Unverified) != 0 {
		t.Fatal(a.progress)
	}
	if _, ts, e := manifest(filepath.Dir(pkg), "202"); ts != 200 || e != nil {
		t.Fatal(ts, e)
	}
}
func TestTPSOptIn(t *testing.T) {
	fixture(t)
	p := perfFile(a.c)
	putFile(t, p, `<PerformanceHttp enabled="false" port="8081" host="*" EnableManagement="true" custom="keep"/>`)
	a.demo = false
	defer func() { a.demo = true }()
	if external() {
		t.Skip("external server present")
	}
	if e := enableTPS(); e != nil {
		t.Fatal(e)
	}
	d, e := perfSettings(a.c)
	if e != nil {
		t.Fatal(e)
	}
	el := d.Root()
	if attr(el, "host") != "127.0.0.1" || attr(el, "TokenEnabled") != "true" || attr(el, "EnableManagement") != "false" || attr(el, "token") == "" || attr(el, "custom") != "keep" || attr(el, "port") != "8081" {
		t.Fatal("incorrect HTTP configuration")
	}
	if e := enableTPS(); e == nil {
		t.Fatal("changed existing enabled configuration")
	}
}
