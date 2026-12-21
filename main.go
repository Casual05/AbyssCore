package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	_ "modernc.org/sqlite"
)

//go:embed dist
var assets embed.FS

type Config struct {
	DataHome, ConfigDir, SteamLibrary                                  string
	AutoBackupKeep                                                     int
	Backups                                                            string
	AutoBackup                                                         bool
	PlainPipe                                                          bool
	Root, Exe, Steam, Workshop, Mods, Saves, Logs, Model, Announcement string
	Recovery, AutoGame, AutoPanel, RoundAI, CrashAI, DailyAI           bool
	Days, Limit, LogMB                                                 int
	BackupAt, RestartAt, AnnounceAt, DailyAt                           string
}
type Login struct {
	Salt, Hash, Key string
	Public, Plain   bool
	IP              string
	Port            int
}
type Request struct {
	Op, Password, Old, Value, Name, Hash, IP string
	Period                                   string
	Before                                   int64
	Public, Plain, VerifyUnknown             bool
	Port                                     int
	Config                                   Config
	Fields                                   map[string]string
	Order                                    []string
}
type Attempt struct {
	N     int
	Until time.Time
}
type App struct {
	closing  bool
	shutdown context.Context
	watcher  *campaignWatcher
	ep       epStatus
	work     *workshopState
	sync.Mutex
	db                           *sql.DB
	logBytes                     int64
	login                        Login
	c                            Config
	sessions                     map[string]time.Time
	tries                        map[string]Attempt
	game                         Game
	progress                     *ModProgress
	busy, fingerprint, addr, url string
	demo                         bool
}

var a = App{sessions: map[string]time.Time{}, tries: map[string]Attempt{}, shutdown: context.Background()}

type J = map[string]any

var errInvalid = errors.New("参数不正确")

func token() string { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
func hash(p, s string) string {
	b, _ := pbkdf2.Key(sha256.New, p, []byte(s), 600000, 32)
	return hex.EncodeToString(b)
}
func valid(p string) bool {
	return subtle.ConstantTimeCompare([]byte(hash(p, a.login.Salt)), []byte(a.login.Hash)) == 1
}
func save(k string, v any) error {
	b, e := json.Marshal(v)
	if e == nil {
		_, e = a.db.Exec("INSERT OR REPLACE INTO kv VALUES(?,?)", k, b)
	}
	return e
}
func load(k string, v any) error {
	var b []byte
	e := a.db.QueryRow("SELECT value FROM kv WHERE key=?", k).Scan(&b)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func initDB() error {
	if e := os.MkdirAll("data", 0700); e != nil {
		return e
	}
	if e := prepareData(); e != nil {
		return e
	}
	db, e := sql.Open("sqlite", "data/panel.db")
	if e != nil {
		return e
	}
	db.SetMaxOpenConns(1)
	a.db = db
	_, e = db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS kv(key TEXT PRIMARY KEY,value BLOB); CREATE TABLE IF NOT EXISTS events(id INTEGER PRIMARY KEY AUTOINCREMENT,t INTEGER,src TEXT,kind TEXT,msg TEXT);CREATE INDEX IF NOT EXISTS bytime ON events(t);CREATE INDEX IF NOT EXISTS low_tps_time ON events(t) WHERE kind='低 TPS'")
	if e != nil {
		return e
	}
	for _, column := range []string{"ansi", "sealed"} {
		var exists bool
		if e = db.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('events') WHERE name=?)", column).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			if _, e = db.Exec("ALTER TABLE events ADD COLUMN " + column + " TEXT NOT NULL DEFAULT ''"); e != nil {
				return e
			}
		}
	}
	a.c = Config{AutoBackupKeep: defaultKeep, AutoBackup: true, Recovery: true, LogMB: 50, Days: 30, Limit: 5, DailyAt: "22:00"}
	if e = load("login", &a.login); e != nil {
		return e
	}
	if e = load("config", &a.c); e != nil {
		return e
	}
	if linux {
		// A Windows drive path is relative on Linux. Never let a scheduled
		// task treat a migrated path as a directory under the panel home.
		for _, location := range append(paths(a.c).locations(), a.c.Backups) {
			if location != "" && !filepath.IsAbs(location) {
				return errors.New("检测到非 Linux 绝对路径，请保留原数据，用新的 -home 目录启动后重新配置")
			}
		}
	}
	if e = initSecrets(); e != nil {
		return e
	}
	if a.c.LogMB < 1 || a.c.LogMB > 1024 {
		a.c.LogMB = 50
	}
	return recountLogs()
}
func cert(ip string) error {
	const f = "data/https.crt"
	if b, e := os.ReadFile(f); e == nil {
		if p, _ := pem.Decode(b); p != nil {
			if c, e := x509.ParseCertificate(p.Bytes); e == nil && c.VerifyHostname(ip) == nil && time.Until(c.NotAfter) > 24*time.Hour {
				a.fingerprint = fmt.Sprintf("%X", sha256.Sum256(c.Raw))
				return nil
			}
		}
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return e
	}
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	t := &x509.Certificate{SerialNumber: n, Subject: pkix.Name{CommonName: "Abyss Core"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), IPAddresses: []net.IP{net.ParseIP(ip), net.IPv4(127, 0, 0, 1)}, DNSNames: []string{"localhost"}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if e != nil {
		return e
	}
	raw, _ := x509.MarshalECPrivateKey(key)
	if e = os.WriteFile("data/https.key", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: raw}), 0600); e != nil {
		return e
	}
	a.fingerprint = fmt.Sprintf("%X", sha256.Sum256(der))
	return os.WriteFile(f, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600)
}
func local(r *http.Request) bool {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return net.ParseIP(h).IsLoopback()
}
func authorized(r *http.Request) bool {
	c, e := r.Cookie("abyss")
	return e == nil && time.Now().Before(a.sessions[c.Value])
}
func reply(w http.ResponseWriter, v any, e error) {
	w.Header().Set("Content-Type", "application/json")
	if e != nil {
		w.WriteHeader(400)
		v = J{"error": e.Error()}
	}
	json.NewEncoder(w).Encode(v)
}
func api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	if r.Method != "GET" && r.Method != "POST" || r.Method == "POST" && (r.Header.Get("Origin") != scheme+"://"+r.Host || r.Header.Get("X-Abyss") != "1") {
		http.Error(w, "禁止跨站请求", 403)
		return
	}
	a.Lock()
	defer a.Unlock()
	if a.closing {
		http.Error(w, "面板正在退出", http.StatusServiceUnavailable)
		return
	}
	ok := authorized(r)
	if r.URL.Path == "/api/session" {
		reply(w, J{"platform": platformName, "setup": a.login.Hash == "", "ok": ok, "demo": a.demo, "local": local(r), "fingerprint": a.fingerprint, "address": a.addr}, nil)
		return
	}
	if r.URL.Path == "/api/auth" && r.Method == "POST" {
		var q Request
		a.Unlock()
		decodeErr := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&q)
		a.Lock()
		if decodeErr != nil {
			reply(w, nil, errInvalid)
			return
		}
		h, _, _ := net.SplitHostPort(r.RemoteAddr)
		t := a.tries[h]
		if time.Now().Before(t.Until) {
			reply(w, nil, errors.New("尝试过多，请一分钟后再试"))
			return
		}
		if a.login.Hash == "" {
			if !local(r) || q.Op != "setup" || len([]rune(q.Password)) < 12 {
				reply(w, nil, errors.New("仅允许本机创建至少 12 位的密码"))
				return
			}
			l := a.login
			l.Salt = token()
			l.Hash = hash(q.Password, l.Salt)
			if e := save("login", l); e != nil {
				reply(w, nil, e)
				return
			}
			a.login = l
		} else if !valid(q.Password) {
			t.N++
			if t.N >= 5 {
				t.Until = time.Now().Add(time.Minute)
				t.N = 0
			}
			a.tries[h] = t
			reply(w, nil, errors.New("管理员密码错误"))
			return
		}
		delete(a.tries, h)
		id := token()
		a.sessions[id] = time.Now().Add(12 * time.Hour)
		http.SetCookie(w, &http.Cookie{Name: "abyss", Value: id, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
		event("系统", "登录成功 "+h)
		reply(w, true, nil)
		return
	}
	if !ok {
		http.Error(w, "请重新登录", 401)
		return
	}
	if r.URL.Path == "/api/live" && r.Header.Get("Origin") == scheme+"://"+r.Host {
		var u websocket.Upgrader
		c, e := u.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer c.Close()
		var last int64
		for !a.closing && authorized(r) {
			data := snapshot(last)
			last = data["last"].(int64)
			a.Unlock()
			c.SetWriteDeadline(time.Now().Add(5 * time.Second))
			e = c.WriteJSON(data)
			if e == nil && len(data["logs"].([]Entry)) < 300 {
				time.Sleep(1500 * time.Millisecond)
			}
			a.Lock()
			if e != nil {
				return
			}
		}
		return
	}
	if r.URL.Path == "/api/pack" {
		if e := exportPack(w, r); e != nil {
			http.Error(w, e.Error(), 400)
		}
		return
	}
	if r.URL.Path == "/api/logs.txt" && r.Method == "GET" {
		downloadLogs(w, r)
		return
	}
	if r.URL.Path == "/api/download" {
		download(w, r)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "method", 405)
		return
	}
	if r.URL.Path == "/api/upload" {
		reply(w, true, upload(w, r))
		return
	}
	var q Request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&q) != nil {
		reply(w, nil, errInvalid)
		return
	}
	if q.Op == "logout" {
		c, _ := r.Cookie("abyss")
		delete(a.sessions, c.Value)
		reply(w, true, nil)
		return
	}
	v, e := action(q)
	if e == nil && mutating[q.Op] && q.Op != "workshop" && q.Op != "sync" && q.Op != "rollback" {
		event("操作", q.Op)
	}
	reply(w, v, e)
}
func access(q Request) error {
	if !valid(q.Old) {
		return errors.New("原密码错误")
	}
	l := a.login
	if q.Password != "" {
		if len([]rune(q.Password)) < 12 {
			return errInvalid
		}
		l.Salt = token()
		l.Hash = hash(q.Password, l.Salt)
	}
	if q.Port < 1024 || q.Port > 65535 {
		return errInvalid
	}
	if q.Public {
		ip, e := netip.ParseAddr(q.IP)
		if e != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsLoopback() {
			return errors.New("请填写实际访问的 IPv4 地址")
		}
	}
	l.Public = q.Public
	l.IP = q.IP
	l.Plain = q.Plain
	l.Port = q.Port
	if e := save("login", l); e != nil {
		return e
	}
	a.login = l
	clear(a.sessions)
	return nil
}

// Browsers can abandon a speculative loopback connection before ClientHello.
type serverLog struct{ out io.Writer }

func (l serverLog) Write(p []byte) (int, error) {
	const prefix = "http: TLS handshake error from "
	line := strings.TrimSpace(string(p))
	if strings.HasPrefix(line, prefix) && strings.HasSuffix(line, ": EOF") {
		addr := strings.TrimSuffix(strings.TrimPrefix(line, prefix), ": EOF")
		if host, _, err := net.SplitHostPort(addr); err == nil && net.ParseIP(host).IsLoopback() {
			return len(p), nil
		}
	}
	log.New(l.out, "", log.LstdFlags).Print(line)
	return len(p), nil
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--fake-child" {
		fake()
		return
	}
	dir := flag.String("home", "", "data parent")
	quiet := flag.Bool("quiet", false, "no browser")
	localOnly := flag.Bool("local", false, "force local HTTPS on default port for this run")
	demo := flag.Bool("demo", false, "isolated demo")
	flag.Parse()
	exe, _ := os.Executable()
	if *dir == "" {
		*dir = filepath.Dir(exe)
	}
	a.demo = *demo
	if a.demo {
		*dir = filepath.Join(*dir, "demo")
	}
	if e := os.MkdirAll(*dir, 0700); e != nil {
		log.Fatal(e)
	}
	if e := os.Chdir(*dir); e != nil {
		log.Fatal(e)
	}
	unlock, e := lockPanel()
	if e != nil {
		log.Fatal("面板已运行或锁不可用 ", e)
	}
	defer unlock()
	if e = initDB(); e != nil {
		log.Fatal(e)
	}
	defer a.db.Close()
	l := a.login
	port := l.Port
	if *localOnly {
		l.Public = false
		l.Plain = false
		port = 0
	}
	if port == 0 {
		port = 8843
		if a.demo {
			port = 8844
		}
	}
	ip, host := "127.0.0.1", "127.0.0.1"
	if l.Hash != "" && l.Public && !a.demo {
		ip = l.IP
		host = "0.0.0.0"
	}
	scheme := "https"
	if l.Plain {
		scheme = "http"
	} else if e = cert(ip); e != nil {
		log.Fatal(e)
	}
	a.addr = scheme + "://" + net.JoinHostPort(ip, strconv.Itoa(port))
	a.url = scheme + "://127.0.0.1:" + strconv.Itoa(port)
	ln, e := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(port)))
	if e != nil {
		log.Fatal(e)
	}
	sub, _ := fs.Sub(assets, "dist")
	files := http.FileServer(http.FS(sub))
	server := http.Server{ErrorLog: log.New(serverLog{os.Stderr}, "", 0), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, ReadTimeout: 3 * time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self' wss: ws:; img-src 'self' data:; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api(w, r)
		} else {
			files.ServeHTTP(w, r)
		}
	})}
	fmt.Println("Abyss Core", a.addr, "\nSHA256", a.fingerprint, "\nKeep this window open.")
	if !*quiet {
		openBrowser(a.url)
	}
	if a.demo {
		demoFiles()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	a.shutdown = ctx
	go schedule()
	go watchCampaigns()
	done := make(chan error, 1)
	go func() {
		if l.Plain {
			done <- server.Serve(ln)
		} else {
			done <- server.ServeTLS(ln, "data/https.crt", "data/https.key")
		}
	}()
	select {
	case <-ctx.Done():
	case err := <-done:
		log.Printf("面板服务异常退出 %v", err)
		cancel()
		shutdownPanel(&server)
		os.Exit(1)
	}
	shutdownPanel(&server)
}

// A service stop must not turn into a scheduled restart or interrupt a save.
func shutdownPanel(server *http.Server) {
	a.Lock()
	a.closing = true
	if err := stop(false, false); err != nil {
		log.Print(err)
	}
	a.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
	for {
		a.Lock()
		done := a.game.cmd == nil && a.busy == "" && !campaignStatus().Busy
		a.Unlock()
		if done {
			return
		}
		select {
		case <-ctx.Done():
			a.Lock()
			if a.game.cmd != nil {
				log.Print("停服超时，正在强制停止游戏进程")
				_ = stop(false, true)
			}
			a.Unlock()
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}
