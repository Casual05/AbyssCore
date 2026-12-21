package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	platformName = "Linux"
	serverName   = "DedicatedServer"
	steamName    = "steamcmd.sh"
	epPlatform   = "linux"
	epRID        = "linux-x64"
)

var steamNames = []string{steamName, "steamcmd"}

// Lock the directory inode itself. Different spellings of -home cannot
// acquire a second lock, and there is no stale PID file after a crash.
func lockPanel() (func(), error) {
	unix.Umask(0077)
	f, err := os.Open(".")
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

func openBrowser(url string) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return
	}
	cmd := exec.Command("xdg-open", url)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

func setAutoPanel(enabled bool) error {
	if enabled {
		return errors.New("Linux 开机启动请使用发布包中的 abyss-core.service")
	}
	return nil
}

func canExecute(p string, st os.FileInfo) bool {
	return st.Mode().Perm()&0111 != 0 && unix.Access(p, unix.X_OK) == nil && !reparse(p)
}

// Refuse a linked ancestor as well as a linked leaf. A missing suffix is
// acceptable only to callers about to create a directory.
func checkLinuxPath(p string, allowMissing bool) error {
	if p == "" {
		return errInvalid
	}
	full, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	for cur := full; ; cur = filepath.Dir(cur) {
		st, err := os.Lstat(cur)
		if err != nil {
			if !allowMissing || !os.IsNotExist(err) {
				return err
			}
		} else if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("路径含符号链接，请改用 realpath 的真实路径 · %s", cur)
		}
		if cur == "/" {
			return nil
		}
	}
}

func reparse(p string) bool       { return checkLinuxPath(p, false) != nil }
func checkNewPath(p string) error { return checkLinuxPath(p, true) }

func prepareGame(cmd *exec.Cmd, c Config) error {
	// An unavailable Steam library or optional import folder should not
	// prevent starting an already installed server.
	p := paths(c)
	p.Steam, p.SteamLibrary, p.Workshop, p.Mods = "", "", "", ""
	if e := p.validate(); e != nil {
		return e
	}
	home := dataHome(c.DataHome)
	if home == "" {
		return errors.New("请设置 XDG_DATA_HOME 或为运行账户设置 HOME")
	}
	if e := makePrivateDir(gameData(home)); e != nil {
		return e
	}
	cmd.Env = append(cmd.Environ(), "XDG_DATA_HOME="+home, "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "TERM=xterm-256color")
	return nil
}

func prepareSteam(cmd *exec.Cmd, c Config) {
	cmd.Dir = filepath.Dir(c.Steam)
	if c.SteamLibrary != "" {
		cmd.Dir = c.SteamLibrary
	} else if systemSteam(c.Steam) {
		cmd.Dir, _ = os.UserHomeDir()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGame(cmd) }
}

func killGame(cmd *exec.Cmd) error {
	if cmd.Process == nil || cmd.Process.Pid <= 1 {
		return os.ErrProcessDone
	}
	err := unix.Kill(-cmd.Process.Pid, unix.SIGKILL)
	if err == unix.ESRCH {
		return os.ErrProcessDone
	}
	return err
}

func externalAt(root, target string) bool {
	if root == "" {
		return false
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return true
	}
	for _, ent := range entries {
		pid, err := strconv.Atoi(ent.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		dir := "/proc/" + ent.Name()
		exe, _ := os.Readlink(dir + "/exe")
		exe = strings.TrimSuffix(exe, " (deleted)")
		if exe == target || exe == filepath.Join(root, serverName) {
			return true
		}
		cwd, err := os.Readlink(dir + "/cwd")
		if err != nil || cwd != root {
			continue
		}
		// A script or dotnet host has a different /proc/PID/exe. Only
		// inspect processes in this installation's working directory.
		if filepath.Base(exe) == serverName {
			return true
		}
		raw, _ := os.ReadFile(dir + "/cmdline")
		args := strings.Split(string(raw), "\x00")
		for _, arg := range args[:min(3, len(args))] {
			if filepath.Base(arg) == serverName || filepath.Base(arg) == epDLL {
				return true
			}
		}
	}
	return false
}
