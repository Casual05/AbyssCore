package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/windows"
)

const (
	platformName = "Windows"
	serverName   = "DedicatedServer.exe"
	steamName    = "steamcmd.exe"
	epPlatform   = "windows"
	epRID        = "win-x64"
)

var steamNames = []string{steamName}

func lockPanel() (func(), error) {
	wd, e := os.Getwd()
	if e != nil {
		return nil, e
	}
	name, _ := windows.UTF16PtrFromString(fmt.Sprintf("Global\\Abyss-%x", sha256.Sum256([]byte(strings.ToLower(wd)))))
	h, e := windows.CreateMutex(nil, false, name)
	if e != nil {
		return nil, e
	}
	return func() { windows.CloseHandle(h) }, nil
}

func openBrowser(url string) {
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

func checkNewPath(p string) error {
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		return nil
	}
	if reparse(p) {
		return errors.New("路径不可用或包含重解析点 " + p)
	}
	return nil
}
func prepareData() error                             { return nil }
func initSecrets() error                             { return nil }
func checkPlatformPackage(_ map[string][]byte) error { return nil }
func canExecute(_ string, _ os.FileInfo) bool        { return true }
func killGame(cmd *exec.Cmd) error                   { return cmd.Process.Kill() }
func prepareGame(_ *exec.Cmd, _ Config) error        { return nil }
func prepareSteam(cmd *exec.Cmd, c Config)           { cmd.Dir = filepath.Dir(c.Steam) }
func setAutoPanel(enabled bool) error {
	exe, _ := os.Executable()
	args := []string{"/Delete", "/TN", "AbyssCore", "/F"}
	if enabled {
		args = []string{"/Create", "/TN", "AbyssCore", "/TR", "\"" + exe + "\" -quiet", "/SC", "ONSTART", "/RU", os.Getenv("USERNAME"), "/NP", "/F"}
	}
	if e := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "schtasks.exe"), args...).Run(); e != nil {
		return errors.New("任务计划注册失败，请在云服本地检查账户权限")
	}
	return nil
}

func externalAt(_, _ string) bool {
	ps, _ := process.Processes()
	for _, p := range ps {
		if s, _ := p.Name(); strings.EqualFold(s, serverName) {
			return true
		}
	}
	return false
}
func reparse(p string) bool {
	u, e := windows.UTF16PtrFromString(p)
	if e != nil {
		return true
	}
	a, e := windows.GetFileAttributes(u)
	return e != nil || a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func protect(s string, decrypt bool) (string, error) {
	b := []byte(s)
	if decrypt {
		if e := json.Unmarshal(b, &b); e != nil {
			return "", e
		}
	}
	if len(b) == 0 {
		return "", errInvalid
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var e error
	if decrypt {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return "", e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	v := unsafe.Slice(out.Data, out.Size)
	if decrypt {
		return string(v), nil
	}
	raw, _ := json.Marshal(v)
	return string(raw), nil
}

// GetFileVersionInfo reads the Windows VERSIONINFO resource without
// loading or executing the managed assembly.
func epVersion(path string) (string, error) {
	invalid := errors.New("无法读取 DedicatedServer.dll 的四段文件版本")
	n, e := windows.GetFileVersionInfoSize(path, nil)
	if e != nil || n == 0 || n > 4<<20 {
		return "", invalid
	}
	buf := make([]byte, n)
	if windows.GetFileVersionInfo(path, 0, n, unsafe.Pointer(&buf[0])) != nil {
		return "", invalid
	}
	var info *windows.VS_FIXEDFILEINFO
	var size uint32
	if windows.VerQueryValue(unsafe.Pointer(&buf[0]), "\\", unsafe.Pointer(&info), &size) != nil || info == nil || size < uint32(unsafe.Sizeof(*info)) || info.Signature != 0xFEEF04BD || info.FileVersionMS == 0 {
		return "", invalid
	}
	hi, lo := info.FileVersionMS, info.FileVersionLS
	return fmt.Sprintf("%d.%d.%d.%d", hi>>16, hi&65535, lo>>16, lo&65535), nil
}
