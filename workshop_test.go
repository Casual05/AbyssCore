package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func workshopReply(id string, stamp int64) *http.Response {
	body := fmt.Sprintf(`{"response":{"publishedfiledetails":[{"publishedfileid":"%s","result":1,"consumer_app_id":602960,"time_updated":%d}]}}`, id, stamp)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}
func mockWorkshop(t *testing.T, fn transport) {
	t.Helper()
	prev := steamAPIClient
	steamAPIClient = &http.Client{Transport: fn}
	t.Cleanup(func() { steamAPIClient = prev })
}
func TestWorkshopBackground(t *testing.T) {
	fixture(t)
	a.demo = false
	defer func() { a.demo = true }()
	putFile(t, filepath.Join(localMods(), "303", "filelist.xml"), "<contentpackage/>")
	putFile(t, filepath.Join(localMods(), "custom", "filelist.xml"), `<contentpackage steamworkshopid="302"/>`)
	putFile(t, filepath.Join(localMods(), "Workshop-302", "filelist.xml"), "<contentpackage/>")
	calls := []string{}
	var fail bool
	mockWorkshop(t, func(r *http.Request) (*http.Response, error) {
		if e := r.ParseForm(); e != nil {
			return nil, e
		}
		id := r.PostForm.Get("publishedfileids[0]")
		if r.PostForm.Get("itemcount") != "1" || len(r.PostForm) != 2 {
			t.Errorf("expected a single query, got %v", r.PostForm)
		}
		calls = append(calls, id)
		if fail {
			return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return workshopReply(id, int64(300+len(calls))), nil
	})
	check := func(now time.Time, force bool) bool {
		a.Lock()
		checkWorkshop(now, force)
		done := a.work.done
		if done != nil {
			checkWorkshop(now, true)
			if a.work.done != done {
				a.Unlock()
				t.Fatal("overlapping manual check")
			}
		}
		a.Unlock()
		if done == nil {
			return false
		}
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("stalled")
		}
		a.Lock()
		a.Unlock()
		return true
	}
	if !check(time.Now(), false) || !slices.Equal(calls, []string{"302", "303"}) {
		t.Fatal(calls)
	}
	w := a.work
	if w.CheckedAt == 0 || w.NextAt-w.CheckedAt != 1800 || w.Error != "" {
		t.Fatal(w)
	}
	for range 3 {
		if _, err := mods(Request{Op: "mods"}); err != nil {
			t.Fatal(err)
		}
		if _, err := action(Request{Op: "workshop.status"}); err != nil {
			t.Fatal(err)
		}
	}
	a.work = nil // restart reads the saved metadata, even with no browser attached
	if check(time.Unix(w.NextAt-1, 0), false) || len(calls) != 2 {
		t.Fatal("requeried before expiry", calls)
	}
	if rows, err := cachedWorkshop([]string{"303"}); err != nil || rows[0].Time_updated != 302 || len(calls) != 2 {
		t.Fatal(rows, err, calls)
	}
	if !check(time.Unix(w.NextAt, 0), false) || len(calls) != 4 {
		t.Fatal("missed scheduled check")
	}
	if !check(time.Now(), true) || len(calls) != 6 {
		t.Fatal("manual check did not bypass cache")
	}
	fail = true
	if !check(time.Now(), true) || a.work.Error == "" || a.work.Entries["303"].Updated != 306 || len(calls) != 7 {
		t.Fatal("lost cache during outage", a.work)
	}
	if check(time.Now(), false) {
		t.Fatal("retry loop")
	}
}
func TestWorkshopHTTPSerial(t *testing.T) {
	fixture(t)
	var active, calls atomic.Int32
	mockWorkshop(t, func(r *http.Request) (*http.Response, error) {
		if active.Add(1) > 1 {
			t.Error("overlapping Steam requests")
		}
		defer active.Add(-1)
		time.Sleep(25 * time.Millisecond)
		if calls.Add(1) == 1 {
			return nil, os.ErrDeadlineExceeded
		}
		_ = r.ParseForm()
		return workshopReply(r.PostForm.Get("publishedfileids[0]"), 300), nil
	})
	var wg sync.WaitGroup
	for _, id := range []string{"201", "202", "203"} {
		wg.Go(func() {
			if _, err := fetchWorkshop([]string{id}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 4 {
		t.Fatal("expected 3 serial queries and one retry", calls.Load())
	}
	if _, err := fetchWorkshop([]string{"201", "202"}); err == nil {
		t.Fatal("accepted batch http request")
	}
}
func TestBatchInactive(t *testing.T) {
	fixture(t)
	for _, id := range []string{"303", "404"} {
		putFile(t, filepath.Join(localMods(), id, "filelist.xml"), "<contentpackage/>")
	}
	view, err := mods(Request{})
	if err != nil {
		t.Fatal(err)
	}
	data := view.(J)
	path := func(name string) string { return filepath.ToSlash(filepath.Join(localMods(), name, "filelist.xml")) }
	q := Request{Op: "mods.delete", Hash: data["hash"].(string), Fields: map[string]string{}}
	for _, n := range []string{"303", "404", "Sonar"} {
		q.Fields[path(n)] = data["items"].(map[string]*Mod)[path(n)].Fingerprint
	}
	if err = deleteMod(q); err == nil {
		t.Fatal("deleted active item")
	}
	delete(q.Fields, path("Sonar"))
	original := q.Fields[path("404")]
	q.Fields[path("404")] = "changed"
	if err = deleteMod(q); err == nil {
		t.Fatal("stale fingerprint allowed")
	}
	for _, n := range []string{"303", "404", "Sonar"} {
		if _, err = os.Stat(path(n)); err != nil {
			t.Fatal(err)
		}
	}
	q.Fields[path("404")] = original
	if err = deleteMod(q); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"303", "404"} {
		if _, err = os.Stat(path(n)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("still present", n, err)
		}
	}
	if _, err = os.Stat(path("Sonar")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(a.c.Root, ".abyss-trash"))
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
}
func TestWorkshopLiveQuery(t *testing.T) {
	if os.Getenv("ABYSS_WORKSHOP_LIVE") != "1" {
		t.Skip("opt-in Steam network test")
	}
	rows, err := fetchWorkshop([]string{"3629459376"})
	if err != nil || len(rows) != 1 || workshopTime(rows[0]) <= 0 {
		t.Fatal(err, rows)
	}
	t.Log("Steam published file details", rows[0].Publishedfileid, rows[0].Time_updated)
}
