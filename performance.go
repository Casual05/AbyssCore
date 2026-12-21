package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"
)

const lowTPS = 55

type TPSPoint struct {
	T     int64
	Value float64
}
type Performance struct {
	Points    []TPSPoint
	Status    string
	Threshold int
	LastLow   int64 `json:"-"`
	Polling   bool  `json:"-"`
}
type performanceSample struct {
	SampledAtUTC         time.Time
	UpdatesPerSecond     *float64
	RoundStarted, Paused bool
	TargetUpdateRate     int
}

func perfFile(c Config) string {
	root := c.Root
	if c.Exe != "" {
		root = filepath.Dir(c.Exe)
	}
	if root == "" {
		return ""
	}
	return filepath.Join(root, "HTTPPanelSettings.xml")
}
func perfSettings(c Config) (*etree.Document, error) {
	p := perfFile(c)
	if p == "" {
		return nil, errInvalid
	}
	if err := checkNewPath(p); err != nil {
		return nil, err
	}
	d := etree.NewDocument()
	if e := d.ReadFromFile(p); e != nil {
		return nil, e
	}
	if d.Root() == nil || d.Root().Tag != "PerformanceHttp" {
		return nil, errors.New("性能配置格式不兼容")
	}
	return d, nil
}

// Never expose the game's API token to the browser. Opt in only when
// the game has already created a compatible, disabled configuration.
func enableTPS() error {
	if !idle() {
		return locked
	}
	if a.demo {
		return errInvalid
	}
	p := perfFile(a.c)
	d, e := perfSettings(a.c)
	if e != nil {
		return e
	}
	el := d.Root()
	if !strings.EqualFold(attr(el, "enabled"), "false") || reparse(p) {
		return errors.New("仅支持启用当前已关闭的本机性能接口")
	}
	if e = os.MkdirAll("data/config-backups", 0700); e != nil {
		return e
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join("data/config-backups", stamp()+"-HTTPPanelSettings.xml"), b, 0600); e != nil {
		return e
	}
	for k, v := range map[string]string{"enabled": "true", "host": "127.0.0.1", "TokenEnabled": "true", "EnableManagement": "false"} {
		el.CreateAttr(k, v)
	}
	if attr(el, "token") == "" {
		el.CreateAttr("token", token())
	}
	b, e = d.WriteToBytes()
	if e != nil {
		return e
	}
	return atomicWrite(p, b)
}

var perfClient = &http.Client{
	Timeout:       1500 * time.Millisecond,
	Transport:     &http.Transport{Proxy: nil, IdleConnTimeout: 10 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func readTPS(c Config) (performanceSample, string) {
	var s performanceSample
	d, e := perfSettings(c)
	if e != nil {
		return s, "未找到兼容的 HTTPPanelSettings.xml"
	}
	el := d.Root()
	if !strings.EqualFold(attr(el, "enabled"), "true") {
		return s, "性能接口未启用，停服后可在总览启用"
	}
	port, e := strconv.Atoi(el.SelectAttrValue("port", "8080"))
	if e != nil || port < 1 || port > 65535 {
		return s, "性能接口端口无效"
	}
	host := strings.ToLower(el.SelectAttrValue("host", "*"))
	addr := "127.0.0.1"
	switch host {
	case "localhost", "127.0.0.1", "*", "+", "0.0.0.0", "::":
	case "::1":
		addr = host
	default:
		return s, "仅采集监听本机回环地址的性能接口"
	}
	req, _ := http.NewRequest("GET", "http://"+net.JoinHostPort(addr, strconv.Itoa(port))+"/api/performance", nil)
	if host == "localhost" {
		req.Host = "localhost:" + strconv.Itoa(port)
	}
	if !strings.EqualFold(attr(el, "TokenEnabled"), "false") {
		key := attr(el, "token")
		if key == "" {
			return s, "等待游戏生成性能令牌"
		}
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, e := perfClient.Do(req)
	if e != nil {
		return s, "未连接性能接口，请检查启动日志和端口"
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return s, fmt.Sprintf("性能接口 HTTP %d", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&s) != nil || s.UpdatesPerSecond == nil || *s.UpdatesPerSecond < 0 || s.TargetUpdateRate <= 0 {
		return s, "性能数据格式不兼容"
	}
	if dt := time.Since(s.SampledAtUTC); dt > 8*time.Second || dt < -5*time.Second {
		return s, "性能样本已过期"
	}
	return s, ""
}

func pollTPS() {
	g := &a.game
	if g.perf.Polling || g.cmd == nil || a.demo {
		return
	}
	cmd, c := g.cmd, a.c
	g.perf.Polling = true
	go func() {
		s, status := readTPS(c)
		a.Lock()
		defer a.Unlock()
		if a.game.cmd != cmd {
			return
		}
		p := &a.game.perf
		p.Polling = false
		p.Status = status
		if status != "" {
			return
		}
		p.record(s.SampledAtUTC.Unix(), *s.UpdatesPerSecond, s.RoundStarted && !s.Paused)
	}()
}

func (p *Performance) record(t int64, v float64, active bool) {
	if n := len(p.Points); n > 0 && t <= p.Points[n-1].T {
		return
	}
	p.Points = append(p.Points, TPSPoint{t, v})
	for len(p.Points) > 0 && p.Points[0].T < t-180 {
		p.Points = p.Points[1:]
	}
	if active && v < lowTPS {
		if p.LastLow == 0 || t-p.LastLow >= 15 {
			p.LastLow = t
			event("性能", fmt.Sprintf("低 TPS · %.1f / 60 · CPU %.1f%% · 内存 %d MB · 在线观测 %d", v, a.game.cpu, a.game.mem, len(a.game.players)))
		}
	} else {
		p.LastLow = 0
	}
}

var slowWarning = regexp.MustCompile(`(?i)^(?:warning:\s*)?(?:server )?running slowly \((\d+) updates/s\)!`)
