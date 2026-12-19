package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	epAsset       = "BarotraumaEP-windows-Server-x64.tar.gz"
	epBase        = "https://github.com/NotAlwaysTrue/BarotraumaEP/releases/"
	epDownload    = epBase + "download/Release/" + epAsset
	epAPI         = "https://api.github.com/repos/NotAlwaysTrue/BarotraumaEP/releases/tags/Release"
	epDLL         = "DedicatedServer.dll"
	epDeps        = "DedicatedServer.deps.json"
	epMaxArchive  = 64 << 20
	epMaxExpanded = 192 << 20
)

var epClient = &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	host := r.URL.Hostname()
	if len(via) > 5 || r.URL.Scheme != "https" || (host != "github.com" && host != "api.github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com") {
		return errors.New("非 GitHub 发布地址")
	}
	return nil
}}

type transientEP struct{ error }

func epGet(ctx context.Context, address string, limit int64) ([]byte, error) {
	for i := 0; ; i++ {
		b, e := epRequest(ctx, address, limit)
		if _, retry := e.(transientEP); !retry || i == 2 || address == epAPI {
			return b, e
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second << i):
		}
	}
}
func epRequest(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "AbyssCore-EP-Installer")
	req.Header.Set("Cache-Control", "no-cache")
	res, e := epClient.Do(req)
	if e != nil {
		var u *url.Error
		if errors.As(e, &u) {
			e = u.Err
		}
		return nil, transientEP{fmt.Errorf("连接 GitHub 失败 · %w", e)}
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return nil, transientEP{fmt.Errorf("GitHub HTTP %d", res.StatusCode)}
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return nil, errors.New("发布资源超过大小限制")
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil {
		return nil, transientEP{errors.New("GitHub 下载中断")}
	}
	if int64(len(b)) > limit {
		return nil, errors.New("发布资源过大或下载中断")
	}
	return b, nil
}

var epDigestRE = regexp.MustCompile("^sha256:([0-9a-f]{64})$")
var epClipboard = regexp.MustCompile(`<clipboard-copy\b[^>]*>`)
var epValue = regexp.MustCompile(`\bvalue="(sha256:[a-f0-9]{64})"`)

func epPageDigest(html string) string {
	for _, tag := range epClipboard.FindAllString(html, -1) {
		if strings.Contains(tag, `aria-label="Copy to clipboard digest for `+epAsset+`"`) {
			if m := epValue.FindStringSubmatch(tag); m != nil {
				return strings.TrimPrefix(m[1], "sha256:")
			}
		}
	}
	return ""
}
func epReleaseDigest(ctx context.Context) (string, error) {
	meta, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	b, e := epGet(meta, epAPI, 2<<20)
	if e == nil {
		var v struct {
			Tag    string `json:"tag_name"`
			Assets []struct {
				Name, Digest string
				URL          string `json:"browser_download_url"`
			}
		}
		if json.Unmarshal(b, &v) == nil && v.Tag == "Release" {
			for _, a := range v.Assets {
				if a.Name == epAsset && a.URL == epDownload {
					if m := epDigestRE.FindStringSubmatch(a.Digest); m != nil {
						return m[1], nil
					}
				}
			}
		}
	}
	// This repo reuses the Release tag. GitHub also publishes a digest
	// per file in the asset list, available when its REST quota is used up.
	b, e = epGet(ctx, epBase+"expanded_assets/Release", 2<<20)
	if e != nil {
		return "", e
	}
	if hash := epPageDigest(string(b)); hash != "" {
		return hash, nil
	}
	return "", errors.New("GitHub 未提供指定 Windows Server x64 标准包的 SHA-256，已中止")
}

func epArchive(ctx context.Context, hash string) ([]byte, error) {
	cache := filepath.Join("data", "ep-release.tar.gz")
	if st, e := os.Stat(cache); e == nil && st.Size() <= epMaxArchive {
		if b, e := os.ReadFile(cache); e == nil && digest(b) == hash {
			return b, nil
		}
	}
	b, e := epGet(ctx, epDownload, epMaxArchive)
	if e != nil {
		return nil, e
	}
	if digest(b) != hash {
		return nil, errors.New("补丁 SHA-256 不匹配，发布可能已变更，请重新检查")
	}
	// The cache is optional and never used without a fresh digest.
	_ = atomicWrite(cache, b)
	return b, nil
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

var epAllowed = map[string]bool{
	epDLL: true, epDeps: true, "DedicatedServer.pdb": true,
	"BarotraumaCore.dll": true, "BarotraumaCore.pdb": true,
	"Farseer.NetStandard.dll": true, "Farseer.NetStandard.pdb": true,
	"System.Collections.Immutable.dll": true, "System.Reflection.Metadata.dll": true,
	"HttpContent/index.html": true, "HttpContent/app.js": true, "HttpContent/management.js": true,
	"HttpContent/performance.js": true, "HttpContent/styles.css": true,
}

type epPackage struct {
	Version string
	Files   map[string][]byte
}

func readEP(data []byte) (epPackage, error) {
	var pkg epPackage
	gz, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return pkg, errors.New("补丁不是有效的 gzip 文件")
	}
	defer gz.Close()
	limited := &io.LimitedReader{R: gz, N: epMaxExpanded + 1}
	tr := tar.NewReader(limited)
	pkg.Files = map[string][]byte{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return pkg, errors.New("补丁归档损坏")
		}
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag == tar.TypeDir && (name == "" || name == "HttpContent/" || name == "HttpContent") {
			continue
		}
		if h.Typeflag != tar.TypeReg || !epAllowed[name] || pkg.Files[name] != nil || h.Size < 1 || h.Size > epMaxArchive {
			return pkg, errors.New("补丁包含非预期文件、链接或重复路径，拒绝覆盖")
		}
		b, err := io.ReadAll(tr)
		if err != nil || int64(len(b)) != h.Size {
			return pkg, errors.New("补丁文件不完整")
		}
		pkg.Files[name] = b
	}
	if _, e = io.Copy(io.Discard, limited); e != nil || limited.N <= 0 {
		return pkg, errors.New("补丁解压超限或校验失败")
	}
	if len(pkg.Files) != len(epAllowed) {
		return pkg, errors.New("标准服务端补丁文件不完整")
	}
	dir, e := os.MkdirTemp("data", "ep-inspect-")
	if e != nil {
		return pkg, e
	}
	defer os.RemoveAll(dir)
	dll, _ := filepath.Abs(filepath.Join(dir, epDLL))
	if e = os.WriteFile(dll, pkg.Files[epDLL], 0600); e != nil {
		return pkg, e
	}
	if pkg.Version, e = epVersion(dll); e != nil {
		return pkg, e
	}
	var deps struct {
		RuntimeTarget struct{ Name string }
		Targets       map[string]map[string]json.RawMessage
	}
	if e = json.Unmarshal(pkg.Files[epDeps], &deps); e != nil || !strings.HasSuffix(deps.RuntimeTarget.Name, "/win-x64") || deps.Targets[deps.RuntimeTarget.Name]["DedicatedServer/"+pkg.Version] == nil {
		return pkg, errors.New("补丁平台或依赖清单与 DLL 版本不符")
	}
	return pkg, nil
}
