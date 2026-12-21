package main

import (
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

// Keep the terminal's read loop alive until ClosePseudoConsole flushes its final frame.
func startPTY(cmd *exec.Cmd) (*os.File, *os.File, func() error, error) {
	fail := func(e error) (*os.File, *os.File, func() error, error) { return nil, nil, nil, e }
	if e := windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole").Find(); e != nil {
		return fail(e)
	}
	src, input, e := os.Pipe()
	if e != nil {
		return fail(e)
	}
	defer src.Close()
	output, dst, e := os.Pipe()
	if e != nil {
		input.Close()
		return fail(e)
	}
	defer dst.Close()
	var h windows.Handle
	ok := false
	defer func() {
		if !ok {
			input.Close()
			output.Close()
			if h != 0 {
				windows.ClosePseudoConsole(h)
			}
		}
	}()
	if e = windows.CreatePseudoConsole(windows.Coord{X: 512, Y: 100}, windows.Handle(src.Fd()), windows.Handle(dst.Fd()), 0, &h); e != nil {
		return fail(e)
	}
	attrs, e := windows.NewProcThreadAttributeList(1)
	if e != nil {
		return fail(e)
	}
	defer attrs.Delete()
	// This attribute takes HPCON itself, not a pointer to the handle.
	if e = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&h)), unsafe.Sizeof(h)); e != nil {
		return fail(e)
	}
	var si windows.StartupInfoEx
	si.Flags = windows.STARTF_USESTDHANDLES
	si.Cb = uint32(unsafe.Sizeof(si))
	si.ProcThreadAttributeList = attrs.List()
	var pi windows.ProcessInformation
	app, e := windows.UTF16PtrFromString(cmd.Path)
	if e != nil {
		return fail(e)
	}
	args, e := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if e != nil {
		return fail(e)
	}
	var dir *uint16
	if cmd.Dir != "" {
		dir, e = windows.UTF16PtrFromString(cmd.Dir)
		if e != nil {
			return fail(e)
		}
	}
	if e = windows.CreateProcess(app, args, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, dir, &si.StartupInfo, &pi); e != nil {
		return fail(e)
	}
	defer windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)
	proc, e := os.FindProcess(int(pi.ProcessId))
	if e != nil {
		windows.TerminateProcess(pi.Process, 1)
		return fail(e)
	}
	cmd.Process = proc
	ok = true
	return input, output, func() error {
		state, err := proc.Wait()
		input.Close()
		windows.ClosePseudoConsole(h)
		if err == nil && !state.Success() {
			return &exec.ExitError{ProcessState: state}
		}
		return err
	}, nil
}

func launchConsole(cmd *exec.Cmd) (io.WriteCloser, io.ReadCloser, func() error, bool, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	input, output, wait, e := startPTY(cmd)
	if e == nil {
		return input, output, wait, true, nil
	}
	event("系统", "终端不可用，已切换到管道，游戏可能忽略输入 · "+e.Error())
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, nil, nil, false, e
	}
	reader, wr := io.Pipe()

	cmd.Stdout = wr
	cmd.Stderr = wr
	cmd.Env = append(cmd.Environ(), "DOTNET_SYSTEM_CONSOLE_ALLOW_ANSI_COLOR_REDIRECTION=1")
	if e = cmd.Start(); e != nil {
		in.Close()
		reader.Close()
		wr.Close()
		return nil, nil, nil, false, e
	}
	wait = func() error { err := cmd.Wait(); wr.Close(); return err }
	return in, reader, wait, false, nil
}
