package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// .NET can ask for the cursor position before it will read a command. Respond
// while reading bytes, even if the request is split or has no trailing newline.
// This is a log viewer, so it reports a fixed position, not a screen buffer.
type linuxConsole struct {
	master  *os.File
	writeMu sync.Mutex
	matched int
}

const cursorQuery = "\x1b[6n"
const cursorReply = "\x1b[1;1R"

func (c *linuxConsole) Read(p []byte) (int, error) {
	n, err := c.master.Read(p)
	for _, b := range p[:n] {
		if b == cursorQuery[c.matched] {
			c.matched++
			if c.matched == len(cursorQuery) {
				c.matched = 0
				if _, e := c.Write([]byte(cursorReply)); e != nil {
					return n, e
				}
			}
		} else if b == cursorQuery[0] {
			c.matched = 1
		} else {
			c.matched = 0
		}
	}
	return n, err
}

func (c *linuxConsole) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.master.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return 0, err
	}
	return c.master.Write(p)
}

func (c *linuxConsole) Close() error { return c.master.Close() }

func launchConsole(cmd *exec.Cmd) (io.WriteCloser, io.ReadCloser, func() error, bool, error) {
	fail := func(err error) (io.WriteCloser, io.ReadCloser, func() error, bool, error) {
		return nil, nil, nil, false, fmt.Errorf("无法以 Linux PTY 启动服务端，请检查 /dev/pts、执行权限和运行库 · %w", err)
	}
	master, slave, err := pty.Open()
	if err != nil {
		return fail(err)
	}
	defer master.Close()
	defer slave.Close()
	if err = pty.Setsize(slave, &pty.Winsize{Cols: 512, Rows: 100}); err != nil {
		return fail(err)
	}
	attr, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err != nil {
		return fail(err)
	}
	// Keep canonical input and CR -> LF for line-oriented servers. Avoid
	// echoing submitted commands, which the panel already records separately.
	attr.Lflag &^= unix.ECHO | unix.ECHONL
	attr.Iflag |= unix.ICRNL
	if err = unix.IoctlSetTermios(int(slave.Fd()), unix.TCSETS, attr); err != nil {
		return fail(err)
	}
	// creack/pty uses Fd(), which makes the master blocking. Reopen the
	// duplicate with Go's poller so deadlines also work on a stalled child.
	fd, err := unix.FcntlInt(master.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return fail(err)
	}
	if err = unix.SetNonblock(fd, true); err != nil {
		unix.Close(fd)
		return fail(err)
	}
	term := &linuxConsole{master: os.NewFile(uintptr(fd), "abyss-pty")}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	// setsid makes the child both session leader and process group leader.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err = cmd.Start(); err != nil {
		term.Close()
		return fail(err)
	}
	wait := func() error {
		err := cmd.Wait()
		// A wrapper may have exited before its children. End the dedicated
		// group, but let the console reader drain buffered final output.
		_ = killGame(cmd)
		_ = term.master.SetReadDeadline(time.Now().Add(2 * time.Second))
		return err
	}
	return term, term, wait, true, nil
}
