package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Emulate a .NET console waiting for the cursor response before reading a line.
// This runs as a separate process with a real controlling terminal.
func TestPTYChild(t *testing.T) {
	if os.Getenv("ABYSS_PTY_CHILD") != "1" {
		return
	}
	attr, err := unix.IoctlGetTermios(0, unix.TCGETS)
	if err != nil || attr.Lflag&unix.ECHO != 0 {
		t.Fatal("stdin is not a no-echo tty", err)
	}
	win, err := unix.IoctlGetWinsize(1, unix.TIOCGWINSZ)
	if err != nil || win.Col != 512 || win.Row != 100 {
		t.Fatal("wrong window size", err)
	}
	if grp, err := unix.IoctlGetInt(0, unix.TIOCGPGRP); err != nil || grp != os.Getpid() {
		t.Fatal("not the foreground process group", grp, err)
	}
	raw := *attr
	raw.Lflag &^= unix.ICANON
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(0, unix.TCSETS, &raw); err != nil {
		t.Fatal(err)
	}
	fmt.Print("\x1b[")
	time.Sleep(40 * time.Millisecond)
	fmt.Print("6n", cursorQuery)
	answer := make([]byte, len(cursorReply)*2)
	if _, err := io.ReadFull(os.Stdin, answer); err != nil || string(answer) != cursorReply+cursorReply {
		t.Fatal("bad cursor reply", string(answer), err)
	}
	if err := unix.IoctlSetTermios(0, unix.TCSETS, attr); err != nil {
		t.Fatal(err)
	}
	fmt.Println("ready")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil || line != "say 中文\n" {
		t.Fatal("command lost", line, err)
	}
	fmt.Print("final line")
	os.Exit(0)
}

func TestLinuxPTY(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPTYChild$")
	cmd.Env = append(os.Environ(), "ABYSS_PTY_CHILD=1")
	in, rd, wait, ok, err := launchConsole(cmd)
	if err != nil || !ok {
		t.Fatal("PTY startup", err)
	}
	defer rd.Close()
	var lines []string
	readConsole(rd, func(line string) {
		plain, _, _ := terminalLine(line, "")
		lines = append(lines, plain)
		if plain == "ready" {
			if _, err := io.WriteString(in, "say 中文\r"); err != nil {
				t.Error(err)
			}
		}
	})
	if err := wait(); err != nil || strings.Join(lines, "|") != "ready|final line" {
		t.Fatal("PTY query/command/drain", lines, err)
	}
	if _, _, _, _, err := launchConsole(exec.Command("/missing/DedicatedServer")); err == nil {
		t.Fatal("unexpected pipe fallback")
	}
}

func waitForGame(t *testing.T, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		a.Lock()
		ok := check()
		a.Unlock()
		if ok {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	a.Lock()
	defer a.Unlock()
	t.Fatal("timeout waiting for game", a.game.state, history(0, "", "", 20))
}

func TestLinuxGameLifecycle(t *testing.T) {
	fixture(t)
	a.demo = false
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	exe := filepath.Join(a.c.Root, serverName)
	script := "#!/bin/sh\n" +
		"[ -t 0 ] && [ -t 1 ] && [ -t 2 ] || exit 80\n" +
		"echo \"READY $XDG_DATA_HOME $LANG $TERM\"\n" +
		"while read -r s; do case \"$s\" in exit) echo bye; exit 0;; crash) exit 2;; *) echo \"reply $s\";; esac; done\n"
	if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := savePaths(Config{Root: a.c.Root}); err != nil {
		t.Fatal(err)
	}
	call := func(op, value string) error {
		a.Lock()
		defer a.Unlock()
		_, err := action(Request{Op: op, Value: value})
		return err
	}
	t.Cleanup(func() {
		a.Lock()
		_ = stop(false, true)
		a.Unlock()
		waitForGame(t, func() bool { return a.game.cmd == nil })
	})
	if err := call("start", ""); err != nil {
		t.Fatal(err)
	}
	waitForGame(t, func() bool {
		return len(history(0, "READY "+home+" C.UTF-8 xterm-256color", "", 1)) != 0 && external()
	})
	if err := call("start", ""); err == nil {
		t.Fatal("duplicate launch")
	}
	if err := call("send", "clientlist"); err != nil {
		t.Fatal(err)
	}
	waitForGame(t, func() bool { return len(history(0, "reply clientlist", "", 1)) == 1 })
	if err := call("restart", ""); err != nil {
		t.Fatal(err)
	}
	waitForGame(t, func() bool { return a.game.cmd == nil && !a.game.next.IsZero() && len(history(0, "bye", "", 1)) == 1 })
	if err := call("start", ""); err != nil {
		t.Fatal(err)
	}
	if err := call("send", "crash"); err != nil {
		t.Fatal(err)
	}
	waitForGame(t, func() bool { return a.game.cmd == nil && len(a.game.failures) == 1 && !a.game.next.IsZero() })
	if err := call("stop", ""); err != nil {
		t.Fatal(err)
	}
	if !a.game.next.IsZero() {
		t.Fatal("cancel recovery")
	}
	if err := call("start", ""); err != nil {
		t.Fatal(err)
	}
	if err := call("kill", ""); err != nil {
		t.Fatal(err)
	}
	waitForGame(t, func() bool { return a.game.cmd == nil && a.game.next.IsZero() && !external() })
}

func TestLinuxKillGroup(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "sleep 90 & echo $!; wait")
	_, rd, wait, _, err := launchConsole(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	defer killGame(cmd)
	line, err := bufio.NewReader(rd).ReadString('\n')
	pid, parseErr := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || parseErr != nil || pid <= 1 {
		t.Fatal(line, err, parseErr)
	}
	if err := killGame(cmd); err != nil {
		t.Fatal(err)
	}
	if err := wait(); err == nil {
		t.Fatal("expected a killed child process")
	}
	// An orphan may briefly wait to be reaped by init.
	for i := 0; i < 100; i++ {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if os.IsNotExist(err) || strings.Contains(string(b), ") Z ") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("child survived process group shutdown")
}
