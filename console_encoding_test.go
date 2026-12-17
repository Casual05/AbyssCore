package main

import (
	"strings"
	"testing"
)

func TestTerminalEncoding(t *testing.T) {
	fixture(t)
	gbk := "\xd6\xd0\xce\xc4\xb2\xe2\xca\xd4"
	if logText(gbk) != "中文测试" || logText("中文 ✅") != "中文 ✅" {
		t.Fatal("encoding")
	}
	s := strings.Repeat("a", 65535) + "中文"
	lines := []string{}
	readConsole(strings.NewReader(s+"\r\n"+gbk+"\nlast"), func(l string) { lines = append(lines, logText(l)) })
	if len(lines) != 3 || lines[0] != s || lines[1] != "中文测试" || lines[2] != "last" {
		t.Fatal("split line")
	}
	event("终端", "\x1b[31m[SV] "+gbk+"\x1b[0m")
	styled := "pass\x1b[32mword=demo\x1b[0m"
	event("终端", styled)
	rows := history(0, "中文测试", "", 10)
	if len(rows) != 1 || rows[0].Msg != "[SV] 中文测试" || !strings.Contains(rows[0].ANSI, "\x1b[31m") {
		t.Fatal(rows)
	}
	rows = history(0, "password", "", 10)
	if len(rows) != 1 || rows[0].Msg != "password=demo" || rows[0].ANSI != styled {
		t.Fatal("missing text or color", rows)
	}
	event("终端", "\x1b[2J\x1b[33mRound started.\x1b[0m")
	if len(history(0, "Round", "开局", 1)) != 1 {
		t.Fatal("classification")
	}
	_, e := a.db.Exec("INSERT INTO events(t,src,kind,msg) VALUES(1,'终端','信息',?)", gbk)
	if e != nil || history(0, "", "", 1)[0].Msg != "中文测试" {
		t.Fatal("legacy", e)
	}
}

func TestPrivateLogUpgrade(t *testing.T) {
	fixture(t)
	// Recreate the previous event schema in the temporary test database.
	if _, err := a.db.Exec("ALTER TABLE events DROP COLUMN sealed"); err != nil {
		t.Fatal(err)
	}
	for _, msg := range []string{redactedLine, "password=\xd6\xd0\xce\xc4"} {
		if _, err := a.db.Exec("INSERT INTO events(t,src,kind,msg) VALUES(1,'终端','信息',?)", msg); err != nil {
			t.Fatal(err)
		}
	}
	reopen := func() {
		t.Helper()
		if err := a.db.Close(); err != nil {
			t.Fatal(err)
		}
		if err := initDB(); err != nil {
			t.Fatal(err)
		}
	}
	reopen()
	event("终端", "password=新记录")
	reopen()
	rows := history(0, "", "", 10)
	if len(rows) != 3 || rows[0].Msg != redactedLine || rows[1].Msg != "password=中文" || rows[2].Msg != "password=新记录" {
		t.Fatal(rows)
	}
}
