package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Count the stored UTF-8 payload, including ANSI and encrypted columns.
// The allowance covers the timestamp, separators and CRLF in a text export.
// SQLite reuses freed pages; this is not a limit on the entire database file.
const eventBytes = "32+length(cast(src as blob))+length(cast(kind as blob))+length(cast(msg as blob))+length(cast(ansi as blob))+length(cast(sealed as blob))"

func recountLogs() error {
	if err := a.db.QueryRow("SELECT coalesce(sum(" + eventBytes + "),0) FROM events").Scan(&a.logBytes); err != nil {
		return err
	}
	return trimLogs()
}

func trimLogs() error {
	limit := int64(a.c.LogMB) << 20
	if limit <= 0 || a.logBytes <= limit {
		return nil
	}
	// Free a small margin to avoid a delete on every insert.
	rows, e := a.db.Query("SELECT id," + eventBytes + " FROM events ORDER BY id")
	if e != nil {
		return e
	}
	var id, removed, n int64
	for a.logBytes-removed > limit-limit/100 && rows.Next() {
		if e = rows.Scan(&id, &n); e != nil {
			rows.Close()
			return e
		}
		removed += n
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	if _, e = a.db.Exec("DELETE FROM events WHERE id<=?", id); e == nil {
		a.logBytes -= removed
	}
	return e
}

func originalLine(x *Entry, sealed string) {
	if sealed != "" {
		var line privateLine
		if raw, err := protect(sealed, true); err == nil && json.Unmarshal([]byte(raw), &line) == nil {
			x.Msg, x.ANSI = line.Msg, line.ANSI
		}
	} else {
		x.Msg = logText(x.Msg)
	}
}

func downloadLogs(w http.ResponseWriter, r *http.Request) {
	low := r.URL.Query().Get("low") == "1"
	a.Unlock()
	defer a.Lock()
	// Use a separate read-only WAL snapshot. Slow downloads must never hold
	// the panel mutex or occupy the only writer connection.
	db, e := sql.Open("sqlite", "file:data/panel.db?mode=ro")
	if e != nil {
		http.Error(w, "日志不可用", 500)
		return
	}
	defer db.Close()
	q := "SELECT t,src,kind,msg,sealed FROM events e"
	name := "abyss"
	if low {
		name += "-low-tps"
		q += " WHERE EXISTS(SELECT 1 FROM events l WHERE l.kind='低 TPS' AND l.t BETWEEN e.t-30 AND e.t+30)"
	}
	rows, e := db.QueryContext(r.Context(), q+" ORDER BY id")
	if e != nil {
		http.Error(w, "无法读取日志", 500)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+name+"-"+time.Now().Format("20060102-150405")+".txt")
	b := bufio.NewWriter(w)
	for rows.Next() {
		var x Entry
		var sealed string
		if rows.Scan(&x.T, &x.Src, &x.Kind, &x.Msg, &sealed) != nil {
			panic(http.ErrAbortHandler)
		}
		originalLine(&x, sealed)
		if _, e = fmt.Fprintf(b, "[%s] [%s] [%s] %s\r\n", time.Unix(x.T, 0).Format(time.DateTime), x.Src, x.Kind, x.Msg); e != nil {
			return
		}
	}
	if rows.Err() != nil {
		panic(http.ErrAbortHandler)
	}
	b.Flush()
}
