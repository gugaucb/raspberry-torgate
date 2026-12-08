package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var staticFS embed.FS

// Config is read from a root-managed configuration file; avoid arbitrary commands.
type Config struct {
	Listen                                                                     []string `json:"listen"`
	Cert, Key, PasswordFile, DataDir, Helper, TorCookie, TorAddress, ProbeHost string
}
type Peer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	PublicKey string `json:"public_key"`
	Created   string `json:"created"`
	Handshake string `json:"handshake,omitempty"`
	RX        uint64 `json:"rx,omitempty"`
	TX        uint64 `json:"tx,omitempty"`
}
type Node struct {
	Fingerprint string  `json:"fingerprint"`
	Name        string  `json:"name"`
	IP          string  `json:"ip"`
	Country     string  `json:"country"`
	Lat         float64 `json:"lat,omitempty"`
	Lon         float64 `json:"lon,omitempty"`
}
type Circuit struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Purpose string `json:"purpose"`
	Nodes   []Node `json:"nodes"`
	Streams int    `json:"streams"`
}
type Snapshot struct {
	Time time.Time `json:"time"`
	VPN  string    `json:"vpn"`
	Tor  string    `json:"tor"`
	Down float64   `json:"down_mbps"`
	Up   float64   `json:"up_mbps"`
}
type State struct {
	mu                   sync.RWMutex
	Current              map[string]any
	History              []Sample
	LastRX, LastTX       uint64
	LastAt               time.Time
	Circuits             []Circuit
	RelayCache           map[string]Node
	RelayCachedAt        time.Time
	LastProbe            time.Time
	LastExit, ProbeError string
	Latency              float64
	LastTor              time.Time
	Events               []Event
}
type Sample struct {
	At   int64   `json:"at"`
	Down float64 `json:"down"`
	Up   float64 `json:"up"`
}
type Event struct {
	At      string `json:"at"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}
type Session struct {
	Until  time.Time
	CSRF   string
	Reauth time.Time
}
type App struct {
	cfg      Config
	st       *State
	sessions map[string]Session
	smu      sync.Mutex
	pass     []byte
	attempts map[string][]time.Time
	amu      sync.Mutex
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func fatalIf(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "hash-password" {
		b, e := io.ReadAll(io.LimitReader(os.Stdin, 4097))
		if e != nil || len(b) < 12 || len(b) > 4096 {
			log.Fatal("senha: 12 a 4096 caracteres")
		}
		salt := make([]byte, 16)
		if _, e := rand.Read(salt); e != nil {
			log.Fatal(e)
		}
		fmt.Printf("pbkdf2-250k:%x:%x\n", salt, hashPassword(bytes.TrimRight(b, "\r\n"), salt))
		return
	}
	cfg := Config{Listen: strings.Split(env("TG_LISTEN", "10.88.0.1:8443"), ","), Cert: env("TG_CERT", "/etc/tor-gate/tls.crt"), Key: env("TG_KEY", "/etc/tor-gate/tls.key"), PasswordFile: env("TG_PASSWORD_FILE", "/etc/tor-gate/password.hash"), DataDir: env("TG_DATA_DIR", "/var/lib/tor-gate"), Helper: env("TG_HELPER", "/usr/local/sbin/tor-gate-peer"), TorCookie: env("TG_TOR_COOKIE", "/run/tor/control.authcookie"), TorAddress: env("TG_TOR_ADDRESS", "127.0.0.1:9051"), ProbeHost: env("TG_PROBE_HOST", "check.torproject.org")}
	pass, err := os.ReadFile(cfg.PasswordFile)
	fatalIf(err)
	fatalIf(os.MkdirAll(cfg.DataDir, 0700))
	app := &App{cfg: cfg, st: &State{Current: map[string]any{}, RelayCache: map[string]Node{}}, sessions: map[string]Session{}, pass: bytes.TrimSpace(pass), attempts: map[string][]time.Time{}}
	app.loadDB()
	go app.collectLoop()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/login", app.login)
	mux.HandleFunc("/api/logout", app.withAuth(app.logout))
	mux.HandleFunc("/api/me", app.withAuth(app.me))
	mux.HandleFunc("/api/state", app.withAuth(app.getState))
	mux.HandleFunc("/api/history", app.withAuth(app.getHistory))
	mux.HandleFunc("/api/circuits", app.withAuth(app.getCircuits))
	mux.HandleFunc("/api/events", app.withAuth(app.getEvents))
	mux.HandleFunc("/api/peers", app.withAuth(app.peers))
	mux.HandleFunc("/api/peers/", app.withAuth(app.revoke))
	mux.HandleFunc("/api/reauth", app.withAuth(app.reauth))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/app.js" && r.URL.Path != "/style.css" && r.URL.Path != "/world-dots.svg" {
			http.NotFound(w, r)
			return
		}
		p := "web/index.html"
		ct := "text/html; charset=utf-8"
		if r.URL.Path == "/app.js" {
			p = "web/app.js"
			ct = "application/javascript; charset=utf-8"
		}
		if r.URL.Path == "/style.css" {
			p = "web/style.css"
			ct = "text/css; charset=utf-8"
		}
		if r.URL.Path == "/world-dots.svg" {
			p = "web/world-dots.svg"
			ct = "image/svg+xml"
		}
		d, e := staticFS.ReadFile(p)
		if e != nil {
			http.Error(w, "not found", 404)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(d)
	})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		if r.Method != "GET" && r.Method != "HEAD" {
			origin := r.Header.Get("Origin")
			if origin != "" && origin != "https://"+r.Host {
				http.Error(w, "Origem inválida", 403)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	for _, address := range cfg.Listen {
		addr := strings.TrimSpace(address)
		if addr == "" {
			continue
		}
		ln, e := net.Listen("tcp", addr)
		if e != nil {
			log.Printf("Cannot listen on %s: %v", addr, e)
			continue
		}
		go func() {
			server := &http.Server{Handler: handler, ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
			log.Printf("TorGate: https://%s", ln.Addr())
			log.Printf("HTTP server: %v", server.ServeTLS(ln, cfg.Cert, cfg.Key))
		}()
	}
	select {}
}
func randomHex(n int) string { b := make([]byte, n); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func hashPassword(password, salt []byte) []byte { // PBKDF2-HMAC-SHA256, 250000 iterations, 32 bytes
	var block [4]byte
	block[3] = 1
	mac := hmac.New(sha256.New, password)
	mac.Write(salt)
	mac.Write(block[:])
	u := mac.Sum(nil)
	out := append([]byte{}, u...)
	for i := 1; i < 250000; i++ {
		mac = hmac.New(sha256.New, password)
		mac.Write(u)
		u = mac.Sum(nil)
		for k := range out {
			out[k] ^= u[k]
		}
	}
	return out
}
func checkPassword(given string, record []byte) bool {
	parts := strings.Split(string(record), ":")
	if len(parts) != 3 || parts[0] != "pbkdf2-250k" {
		return false
	}
	salt, e := hex.DecodeString(parts[1])
	if e != nil {
		return false
	}
	stored, e := hex.DecodeString(parts[2])
	if e != nil {
		return false
	}
	got := hashPassword([]byte(given), salt)
	return subtle.ConstantTimeCompare(got, stored) == 1
}
func (a *App) send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}
func errorJSON(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
func readJSON(r *http.Request, dst any) error {
	r.Body = io.NopCloser(io.LimitReader(r.Body, 8193))
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(dst)
}
func ipOf(r *http.Request) string {
	h, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		return r.RemoteAddr
	}
	return h
}
func (a *App) allowed(ip string) bool {
	a.amu.Lock()
	defer a.amu.Unlock()
	now := time.Now()
	entries := a.attempts[ip][:0]
	for _, t := range a.attempts[ip] {
		if now.Sub(t) < 10*time.Minute {
			entries = append(entries, t)
		}
	}
	a.attempts[ip] = entries
	return len(entries) < 8
}
func (a *App) failed(ip string) {
	a.amu.Lock()
	a.attempts[ip] = append(a.attempts[ip], time.Now())
	a.amu.Unlock()
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		errorJSON(w, 405, "Método não permitido")
		return
	}
	ip := ipOf(r)
	if !a.allowed(ip) {
		errorJSON(w, 429, "Muitas tentativas. Tente mais tarde.")
		return
	}
	var p struct {
		Password string `json:"password"`
	}
	if readJSON(r, &p) != nil || !checkPassword(p.Password, a.pass) {
		a.failed(ip)
		time.Sleep(250 * time.Millisecond)
		errorJSON(w, 401, "Credenciais inválidas")
		return
	}
	id := randomHex(32)
	sess := Session{Until: time.Now().Add(30 * time.Minute), CSRF: randomHex(24)}
	a.smu.Lock()
	a.sessions[id] = sess
	a.smu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "tg_session", Value: id, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: 1800})
	a.send(w, map[string]any{"ok": true, "csrf": sess.CSRF})
}
func (a *App) withAuth(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, e := r.Cookie("tg_session")
		if e != nil {
			errorJSON(w, 401, "Autenticação necessária")
			return
		}
		a.smu.Lock()
		sess, ok := a.sessions[cookie.Value]
		if !ok || time.Now().After(sess.Until) {
			delete(a.sessions, cookie.Value)
			a.smu.Unlock()
			errorJSON(w, 401, "Sessão expirada")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(sess.CSRF)) != 1 {
			a.smu.Unlock()
			errorJSON(w, 403, "Token CSRF inválido")
			return
		}
		sess.Until = time.Now().Add(30 * time.Minute)
		a.sessions[cookie.Value] = sess
		a.smu.Unlock()
		f(w, r)
	}
}
func (a *App) me(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie("tg_session")
	a.smu.Lock()
	s := a.sessions[c.Value]
	a.smu.Unlock()
	a.send(w, map[string]any{"csrf": s.CSRF, "reauth": time.Until(s.Reauth) < 2*time.Minute && time.Now().Before(s.Reauth.Add(2*time.Minute))})
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		errorJSON(w, 405, "Método inválido")
		return
	}
	c, _ := r.Cookie("tg_session")
	a.smu.Lock()
	delete(a.sessions, c.Value)
	a.smu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "tg_session", Value: "", Path: "/", Secure: true, HttpOnly: true, MaxAge: -1})
	a.send(w, map[string]bool{"ok": true})
}
func (a *App) reauth(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		errorJSON(w, 405, "Método inválido")
		return
	}
	var p struct {
		Password string `json:"password"`
	}
	if readJSON(r, &p) != nil || !checkPassword(p.Password, a.pass) {
		errorJSON(w, 401, "Senha inválida")
		return
	}
	c, _ := r.Cookie("tg_session")
	a.smu.Lock()
	s := a.sessions[c.Value]
	s.Reauth = time.Now()
	a.sessions[c.Value] = s
	a.smu.Unlock()
	a.send(w, map[string]bool{"ok": true})
}
func (a *App) recentReauth(r *http.Request) bool {
	c, e := r.Cookie("tg_session")
	if e != nil {
		return false
	}
	a.smu.Lock()
	s := a.sessions[c.Value]
	a.smu.Unlock()
	return !s.Reauth.IsZero() && time.Since(s.Reauth) >= 0 && time.Since(s.Reauth) < 2*time.Minute
}
func (a *App) getState(w http.ResponseWriter, r *http.Request) {
	a.st.mu.RLock()
	out := a.st.Current
	a.st.mu.RUnlock()
	a.send(w, out)
}
func (a *App) getHistory(w http.ResponseWriter, r *http.Request) {
	hours := 1
	if x, e := strconv.Atoi(r.URL.Query().Get("hours")); e == nil && (x == 1 || x == 6 || x == 24 || x == 168) {
		hours = x
	}
	if r.URL.Query().Get("hours") == "0" {
		hours = 0
	}
	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	if hours == 0 {
		cutoff = time.Now().Add(-15 * time.Minute).Unix()
	}
	a.st.mu.RLock()
	var data []Sample
	for _, s := range a.st.History {
		if s.At >= cutoff {
			data = append(data, s)
		}
	}
	a.st.mu.RUnlock()
	a.send(w, map[string]any{"series": data, "resolution": "1 minute"})
}
func (a *App) getCircuits(w http.ResponseWriter, r *http.Request) {
	a.st.mu.RLock()
	out := append([]Circuit{}, a.st.Circuits...)
	a.st.mu.RUnlock()
	a.send(w, map[string]any{"circuits": out, "geo_precision": "approximate country centroid; unavailable when unknown"})
}
func (a *App) getEvents(w http.ResponseWriter, r *http.Request) {
	a.st.mu.RLock()
	out := append([]Event{}, a.st.Events...)
	a.st.mu.RUnlock()
	a.send(w, map[string]any{"events": out})
}

var goodName = regexp.MustCompile(`^[\p{L}\p{N} _.-]{1,40}$`)

func (a *App) helper(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "sudo", append([]string{"-n", a.cfg.Helper}, args...)...)
	c.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8"}
	return c.CombinedOutput()
}
func (a *App) peers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		output, e := a.helper("list")
		if e != nil {
			errorJSON(w, 503, "Não foi possível consultar os peers")
			return
		}
		var peers []Peer
		if json.Unmarshal(output, &peers) != nil {
			errorJSON(w, 500, "Resposta inválida do gerenciador")
			return
		}
		a.send(w, map[string]any{"peers": peers})
	case "POST":
		if !a.recentReauth(r) {
			errorJSON(w, 403, "Confirme sua senha antes de cadastrar dispositivos")
			return
		}
		var p struct {
			Name string `json:"name"`
		}
		if readJSON(r, &p) != nil || !goodName.MatchString(p.Name) {
			errorJSON(w, 400, "Nome inválido (1–40 caracteres)")
			return
		}
		out, e := a.helper("add", p.Name)
		if e != nil {
			log.Printf("Peer provisioning failed: %v", e)
			errorJSON(w, 500, "Não foi possível gerar o perfil")
			return
		}
		var obj map[string]any
		if json.Unmarshal(out, &obj) != nil {
			errorJSON(w, 500, "Resposta inválida do gerenciador")
			return
		}
		a.send(w, obj)
	default:
		errorJSON(w, 405, "Método inválido")
	}
}
func (a *App) revoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != "DELETE" {
		errorJSON(w, 405, "Método inválido")
		return
	}
	if !a.recentReauth(r) {
		errorJSON(w, 403, "Confirme sua senha antes de revogar")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/peers/")
	if ok, _ := regexp.MatchString(`^[0-9a-f]{16}$`, id); !ok {
		errorJSON(w, 400, "Identificador inválido")
		return
	}
	_, e := a.helper("revoke", id)
	if e != nil {
		errorJSON(w, 500, "Falha ao revogar peer")
		return
	}
	a.send(w, map[string]bool{"ok": true})
}
func readCounter(n string) uint64 {
	b, e := os.ReadFile("/sys/class/net/wg0/statistics/" + n)
	if e != nil {
		return 0
	}
	v, _ := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	return v
}
func service(name string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b, e := exec.CommandContext(ctx, "systemctl", "is-active", name).Output()
	if e != nil {
		return "offline"
	}
	if strings.TrimSpace(string(b)) == "active" {
		return "online"
	}
	return "offline"
}
func (a *App) addEvent(kind, msg string) {
	a.st.mu.Lock()
	a.st.Events = append([]Event{{At: time.Now().Format(time.RFC3339), Kind: kind, Message: msg}}, a.st.Events...)
	if len(a.st.Events) > 100 {
		a.st.Events = a.st.Events[:100]
	}
	a.st.mu.Unlock()
	go a.eventDB(Event{At: time.Now().Format(time.RFC3339), Kind: kind, Message: msg})
}
func (a *App) collectLoop() {
	fast := time.NewTicker(2 * time.Second)
	topo := time.NewTicker(7 * time.Second)
	persist := time.NewTicker(time.Minute)
	defer fast.Stop()
	defer topo.Stop()
	defer persist.Stop()
	a.sample()
	go a.refreshCircuits()
	for {
		select {
		case <-fast.C:
			a.sample()
		case <-topo.C:
			go a.refreshCircuits()
		case <-persist.C:
			a.persistMinute()
		}
	}
}
func (a *App) sample() {
	now := time.Now()
	rx := readCounter("rx_bytes")
	tx := readCounter("tx_bytes")
	vpn := service("wg-quick@wg0.service")
	tor := service("tor@default.service")
	a.st.mu.Lock()
	down, up := 0.0, 0.0
	if !a.st.LastAt.IsZero() && rx >= a.st.LastRX && tx >= a.st.LastTX {
		duration := now.Sub(a.st.LastAt).Seconds()
		if duration > 0 {
			up = float64(rx-a.st.LastRX) * 8 / 1e6 / duration
			down = float64(tx-a.st.LastTX) * 8 / 1e6 / duration
		}
	}
	a.st.LastAt = now
	a.st.LastRX = rx
	a.st.LastTX = tx
	previous, _ := a.st.Current["tor"].(string)
	a.st.Current = map[string]any{"time": now.Format(time.RFC3339), "vpn": vpn, "tor": tor, "down_mbps": down, "up_mbps": up, "rx_bytes": rx, "tx_bytes": tx, "circuits": len(a.st.Circuits), "exit_probe_ip": a.st.LastExit, "exit_probe_error": a.st.ProbeError, "tcp_connect_ms": a.st.Latency, "probe_at": a.st.LastProbe.Format(time.RFC3339), "latency_type": "SOCKS5 TCP CONNECT to check.torproject.org:443 (not ICMP)", "vpn_handshake": "consult device list", "ddns": service("torwg-duckdns.timer"), "admin_vpn": service("wg-quick@wg-admin.service")}
	a.st.mu.Unlock()
	if previous != "" && previous != tor {
		a.addEvent("tor", "Serviço Tor alterou estado para "+tor)
	}
}
func (a *App) persistMinute() {
	a.st.mu.RLock()
	down, _ := a.st.Current["down_mbps"].(float64)
	up, _ := a.st.Current["up_mbps"].(float64)
	a.st.mu.RUnlock()
	s := Sample{At: time.Now().Truncate(time.Minute).Unix(), Down: down, Up: up} // recent 1-minute sample, storage capped at 7 days
	a.st.mu.Lock()
	a.st.History = append(a.st.History, s)
	cut := time.Now().Add(-7 * 24 * time.Hour).Unix()
	filtered := a.st.History[:0]
	for _, x := range a.st.History {
		if x.At >= cut {
			filtered = append(filtered, x)
		}
	}
	a.st.History = filtered
	copyData := append([]Sample{}, filtered...)
	a.st.mu.Unlock()
	_ = copyData
	a.persistDB(s)
}

func torCmds(addr, cookie string, commands ...string) ([]string, error) {
	b, e := os.ReadFile(cookie)
	if e != nil {
		return nil, e
	}
	if len(b) != 32 {
		return nil, errors.New("invalid Tor cookie length")
	}
	c, e := net.DialTimeout("tcp", addr, 2*time.Second)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	rd := bufio.NewReader(c)
	fmt.Fprintf(c, "AUTHENTICATE %s\r\n", hex.EncodeToString(b))
	line, e := rd.ReadString('\n')
	if e != nil || !strings.HasPrefix(line, "250 ") {
		return nil, errors.New("tor authenticate failed")
	}
	var all []string
	for _, command := range commands {
		if !strings.HasPrefix(command, "GETINFO ") {
			return nil, errors.New("disallowed control command")
		}
		fmt.Fprintf(c, "%s\r\n", command)
		var lines []string
		dataBlock := false
		for {
			line, e = rd.ReadString('\n')
			if e != nil {
				return nil, e
			}
			line = strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(line, "250+") {
				dataBlock = true
				lines = append(lines, line)
				continue
			}
			if dataBlock {
				if line == "." {
					dataBlock = false
					continue
				}
				lines = append(lines, line)
				continue
			}
			if strings.HasPrefix(line, "250-") {
				lines = append(lines, line[4:])
				continue
			}
			if strings.HasPrefix(line, "250 ") {
				if line != "250 OK" {
					lines = append(lines, line[4:])
				}
				break
			}
			return nil, errors.New("Tor ControlPort returned error")
		}
		all = append(all, strings.Join(lines, "\n"))
	}
	return all, nil
}
func parseCircuits(raw, streams string) []Circuit {
	counts := map[string]int{}
	for _, line := range strings.Split(streams, "\n") {
		parts := strings.Fields(line)
		// Tor GETINFO stream-status: StreamID Status CircuitID Target [flags].
		if len(parts) >= 4 && parts[2] != "0" {
			counts[parts[2]]++
		}
	}
	circuits := []Circuit{}
	for _, line := range strings.Split(raw, "\n") {
		parts := strings.Fields(line)
		if len(parts) < 3 || parts[0] == "circuit-status=" {
			continue
		}
		if _, e := strconv.Atoi(parts[0]); e != nil {
			continue
		}
		c := Circuit{ID: parts[0], Status: parts[1], Purpose: "UNKNOWN", Streams: counts[parts[0]], Nodes: []Node{}}
		for _, field := range parts[3:] {
			if strings.HasPrefix(field, "PURPOSE=") {
				c.Purpose = strings.TrimPrefix(field, "PURPOSE=")
			}
		}
		for _, segment := range strings.Split(parts[2], ",") {
			segment = strings.TrimPrefix(segment, "$")
			fingerprint := strings.SplitN(strings.SplitN(segment, "~", 2)[0], "=", 2)[0]
			name := "Relay"
			if idx := strings.IndexAny(segment, "~="); idx >= 0 {
				name = segment[idx+1:]
			}
			if len(fingerprint) == 40 {
				c.Nodes = append(c.Nodes, Node{Fingerprint: fingerprint, Name: name})
			}
		}
		circuits = append(circuits, c)
	}
	return circuits
}

var centroids = map[string][2]float64{"us": {38, -98}, "ca": {56, -106}, "br": {-14, -52}, "ar": {-38, -64}, "gb": {54, -2}, "de": {51, 10}, "fr": {47, 2}, "nl": {52, 5}, "se": {62, 15}, "no": {62, 9}, "fi": {64, 26}, "pl": {52, 19}, "ch": {47, 8}, "at": {47, 14}, "it": {42, 12}, "es": {40, -4}, "pt": {40, -8}, "ro": {46, 25}, "ru": {61, 100}, "ua": {49, 32}, "tr": {39, 35}, "jp": {36, 138}, "sg": {1, 104}, "in": {22, 79}, "au": {-25, 134}, "nz": {-41, 174}, "za": {-30, 25}, "is": {65, -19}, "cz": {50, 15}, "lt": {55, 24}, "lu": {50, 6}, "be": {51, 4}, "dk": {56, 10}, "ie": {53, -8}, "gr": {39, 22}, "hu": {47, 19}, "ee": {59, 25}, "lv": {57, 25}}

func (a *App) refreshCircuits() {
	a.st.mu.RLock()
	last := a.st.LastTor
	a.st.mu.RUnlock()
	if time.Since(last) < 5*time.Second {
		return
	}
	res, e := torCmds(a.cfg.TorAddress, a.cfg.TorCookie, "GETINFO circuit-status", "GETINFO stream-status")
	if e != nil {
		a.st.mu.Lock()
		a.st.Circuits = nil // Never present old paths as current after control failure.
		a.st.mu.Unlock()
		return
	}
	a.st.mu.Lock()
	a.st.LastTor = time.Now()
	a.st.mu.Unlock()
	if len(res) != 2 {
		return
	}
	circs := parseCircuits(strings.TrimPrefix(res[0], "circuit-status="), strings.TrimPrefix(res[1], "stream-status="))
	unknown := []string{}
	a.st.mu.RLock()
	for _, c := range circs {
		for _, n := range c.Nodes {
			if _, ok := a.st.RelayCache[n.Fingerprint]; !ok {
				unknown = append(unknown, n.Fingerprint)
			}
		}
	}
	a.st.mu.RUnlock()
	seen := map[string]bool{}
	for _, fp := range unknown {
		if seen[fp] {
			continue
		}
		seen[fp] = true
		if len(seen) > 20 {
			break
		}
		rsp, e := torCmds(a.cfg.TorAddress, a.cfg.TorCookie, "GETINFO ns/id/"+fp)
		if e != nil || len(rsp) == 0 {
			continue
		}
		ip := ""
		for _, line := range strings.Split(rsp[0], "\n") {
			if strings.HasPrefix(line, "r ") {
				fields := strings.Fields(line)
				if len(fields) >= 7 {
					ip = fields[6]
					break
				}
			}
		}
		node := Node{Fingerprint: fp, Name: "Relay", IP: ip}
		if ip != "" {
			geo, e := torCmds(a.cfg.TorAddress, a.cfg.TorCookie, "GETINFO ip-to-country/"+ip)
			if e == nil && len(geo) > 0 {
				idx := strings.LastIndex(geo[0], "=")
				if idx >= 0 {
					node.Country = strings.TrimSpace(geo[0][idx+1:])
					if pos, ok := centroids[node.Country]; ok {
						node.Lat = pos[0]
						node.Lon = pos[1]
					} else {
						node.Country = ""
					}
				}
			}
		}
		a.st.mu.Lock()
		a.st.RelayCache[fp] = node
		a.st.mu.Unlock()
	}
	a.st.mu.Lock()
	for i := range circs {
		for j := range circs[i].Nodes {
			if n, ok := a.st.RelayCache[circs[i].Nodes[j].Fingerprint]; ok {
				n.Name = circs[i].Nodes[j].Name
				circs[i].Nodes[j] = n
			}
		}
	}
	a.st.Circuits = circs
	probeDue := time.Since(a.st.LastProbe) > 10*time.Minute
	a.st.mu.Unlock()
	if probeDue {
		go a.probe()
	}
}
func socksDial(host string, port uint16) (net.Conn, time.Duration, error) {
	conn, e := net.DialTimeout("tcp", "127.0.0.1:9050", 4*time.Second)
	if e != nil {
		return nil, 0, e
	}
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, e = conn.Write([]byte{5, 1, 0}); e != nil {
		conn.Close()
		return nil, 0, e
	}
	b := make([]byte, 2)
	if _, e = io.ReadFull(conn, b); e != nil || b[1] != 0 {
		conn.Close()
		return nil, 0, errors.New("socks auth failed")
	}
	start := time.Now()
	req := append([]byte{5, 1, 0, 3, byte(len(host))}, []byte(host)...)
	req = append(req, byte(port>>8), byte(port))
	if _, e = conn.Write(req); e != nil {
		conn.Close()
		return nil, 0, e
	}
	resp := make([]byte, 4)
	if _, e = io.ReadFull(conn, resp); e != nil || resp[1] != 0 {
		conn.Close()
		return nil, 0, errors.New("Tor SOCKS CONNECT failed")
	}
	var n int
	switch resp[3] {
	case 1:
		n = 4
	case 4:
		n = 16
	case 3:
		one := []byte{0}
		if _, e = io.ReadFull(conn, one); e != nil {
			conn.Close()
			return nil, 0, e
		}
		n = int(one[0])
	default:
		conn.Close()
		return nil, 0, errors.New("unknown SOCKS reply")
	}
	_, e = io.CopyN(io.Discard, conn, int64(n+2))
	if e != nil {
		conn.Close()
		return nil, 0, e
	}
	return conn, time.Since(start), nil
}
func (a *App) probe() {
	a.st.mu.Lock()
	a.st.LastProbe = time.Now()
	a.st.mu.Unlock()
	conn, d, e := socksDial(a.cfg.ProbeHost, 443)
	if e != nil {
		a.st.mu.Lock()
		a.st.ProbeError = "Sonda Tor indisponível"
		a.st.Latency = 0
		a.st.mu.Unlock()
		return
	}
	defer conn.Close()
	tlsConn := tls.Client(conn, &tls.Config{ServerName: a.cfg.ProbeHost, MinVersion: tls.VersionTLS12})
	if tlsConn.Handshake() != nil {
		return
	}
	req, _ := http.NewRequest("GET", "https://"+a.cfg.ProbeHost+"/api/ip", nil)
	req.Header.Set("User-Agent", "TorGate/1.0")
	if req.Write(tlsConn) != nil {
		return
	}
	resp, e := http.ReadResponse(bufio.NewReader(tlsConn), req)
	if e != nil {
		return
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	var obj struct {
		IP string `json:"IP"`
	}
	_ = json.Unmarshal(data, &obj)
	a.st.mu.Lock()
	a.st.Latency = float64(d.Milliseconds())
	if net.ParseIP(obj.IP) != nil {
		a.st.LastExit = obj.IP
		a.st.ProbeError = ""
	} else {
		a.st.ProbeError = "Sonda não retornou IP válido"
	}
	a.st.mu.Unlock()
}
