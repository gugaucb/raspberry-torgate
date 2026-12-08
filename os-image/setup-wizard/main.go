package main

import (
	"bytes"
	"context"
	"embed"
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
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var staticFS embed.FS

var (
	reDuckDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	reDuckToken  = regexp.MustCompile(`^[A-Za-z0-9-]{10,128}$`)
	reEndpoint   = regexp.MustCompile(`^[A-Za-z0-9.-]{1,200}$`)
	reCountry    = regexp.MustCompile(`^[A-Z]{2}$`)
)

type Config struct {
	Listen          string
	Mode            string
	HotspotSSID     string
	ScanFile        string
	ProvisionedFile string
	ApplyCmd        string
	FinalizeCmd     string
	AutoFinalize    time.Duration
	FinishDelay     time.Duration
	UseSystemdRun   bool
}

type WifiNetwork struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal,omitempty"`
	Security string `json:"security,omitempty"`
}

type setupRequest struct {
	EndpointMode         string `json:"endpoint_mode"`
	DuckDNSDomain        string `json:"duckdns_domain"`
	DuckDNSToken         string `json:"duckdns_token"`
	CustomEndpoint       string `json:"custom_endpoint"`
	WGPort               int    `json:"wg_port"`
	AdminPort            int    `json:"admin_port"`
	AdminPassword        string `json:"admin_password"`
	AdminPasswordConfirm string `json:"admin_password_confirm"`
	WifiSSID             string `json:"wifi_ssid"`
	WifiPassword         string `json:"wifi_password"`
	WifiCountry          string `json:"wifi_country"`
}

type normalizedSetup struct {
	Mode           string `json:"mode"`
	EndpointMode   string `json:"endpoint_mode"`
	DuckDNSDomain  string `json:"duckdns_domain,omitempty"`
	DuckDNSToken   string `json:"duckdns_token,omitempty"`
	CustomEndpoint string `json:"custom_endpoint,omitempty"`
	WGPort         int    `json:"wg_port"`
	AdminPort      int    `json:"admin_port"`
	AdminPassword  string `json:"admin_password"`
	WifiSSID       string `json:"wifi_ssid,omitempty"`
	WifiPassword   string `json:"wifi_password,omitempty"`
	WifiCountry    string `json:"wifi_country"`
}

type applyResult struct {
	VPNProfile           string `json:"vpn_profile"`
	VPNQRPNGB64          string `json:"vpn_qr_png_b64"`
	AdminProfile         string `json:"admin_profile"`
	AdminQRPNGB64        string `json:"admin_qr_png_b64"`
	TLSFingerprintSHA256 string `json:"tls_fingerprint_sha256"`
	WGPort               int    `json:"wg_port"`
	AdminPort            int    `json:"admin_port"`
	DashboardURL         string `json:"dashboard_url"`
}

type Server struct {
	cfg         Config
	mu          sync.Mutex
	provisioned bool
	finishing   bool
	autoTimer   *time.Timer
	attempts    map[string][]time.Time
	amu         sync.Mutex
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadConfig() Config {
	mode := strings.ToLower(envOr("TG_SETUP_MODE", "lan"))
	if mode != "hotspot" {
		mode = "lan"
	}
	autoFin := 15 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("TG_AUTO_FINALIZE")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil {
			autoFin = d
		}
	}
	finDelay := 1 * time.Second
	if raw := strings.TrimSpace(os.Getenv("TG_FINISH_DELAY")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
			finDelay = d
		}
	}
	return Config{
		Listen:          envOr("TG_SETUP_LISTEN", ":80"),
		Mode:            mode,
		HotspotSSID:     envOr("TG_SETUP_HOTSPOT_SSID", ""),
		ScanFile:        envOr("TG_SETUP_SCAN_FILE", "/run/torgate-setup/wifi-scan.json"),
		ProvisionedFile: envOr("TG_SETUP_PROVISIONED_FILE", "/etc/tor-gate/.provisioned"),
		ApplyCmd:        envOr("TG_APPLY_CMD", "/usr/local/sbin/torgate-apply-config"),
		FinalizeCmd:     envOr("TG_FINALIZE_CMD", "/usr/local/sbin/torgate-finalize"),
		AutoFinalize:    autoFin,
		FinishDelay:     finDelay,
		UseSystemdRun:   envOr("TG_USE_SYSTEMD_RUN", "1") != "0",
	}
}

func hasControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func validateSetupRequest(req setupRequest, mode string) (normalizedSetup, error) {
	out := normalizedSetup{
		Mode:      mode,
		WGPort:    req.WGPort,
		AdminPort: req.AdminPort,
	}

	if req.WGPort < 1024 || req.WGPort > 65535 {
		return out, errors.New("Porta da VPN Tor inválida (use 1024 a 65535).")
	}
	if req.AdminPort < 1024 || req.AdminPort > 65535 {
		return out, errors.New("Porta da VPN Administrativa inválida (use 1024 a 65535).")
	}
	if req.WGPort == req.AdminPort {
		return out, errors.New("As portas UDP da VPN Tor e da VPN Administrativa devem ser diferentes.")
	}

	if len(req.AdminPassword) < 12 || len(req.AdminPassword) > 256 {
		return out, errors.New("A senha administrativa deve ter entre 12 e 256 caracteres.")
	}
	if hasControlChars(req.AdminPassword) {
		return out, errors.New("A senha administrativa contém caracteres inválidos.")
	}
	if req.AdminPassword != req.AdminPasswordConfirm {
		return out, errors.New("A confirmação da senha administrativa não confere.")
	}
	out.AdminPassword = req.AdminPassword

	epMode := strings.ToLower(strings.TrimSpace(req.EndpointMode))
	switch epMode {
	case "duckdns":
		dom := strings.ToLower(strings.TrimSpace(req.DuckDNSDomain))
		dom = strings.TrimSuffix(dom, ".duckdns.org")
		if !reDuckDomain.MatchString(dom) {
			return out, errors.New("Subdomínio DuckDNS inválido.")
		}
		tok := strings.TrimSpace(req.DuckDNSToken)
		if !reDuckToken.MatchString(tok) {
			return out, errors.New("Token DuckDNS inválido.")
		}
		out.EndpointMode = "duckdns"
		out.DuckDNSDomain = dom
		out.DuckDNSToken = tok
	case "custom":
		ep := strings.TrimSpace(req.CustomEndpoint)
		if !reEndpoint.MatchString(ep) || strings.HasPrefix(ep, ".") || strings.HasSuffix(ep, ".") || strings.Contains(ep, "..") {
			return out, errors.New("IPv4 público ou hostname DDNS inválido.")
		}
		out.EndpointMode = "custom"
		out.CustomEndpoint = ep
	default:
		return out, errors.New("Modo de endereço público inválido.")
	}

	country := strings.ToUpper(strings.TrimSpace(req.WifiCountry))
	if country == "" {
		country = "BR"
	}
	if !reCountry.MatchString(country) {
		return out, errors.New("Código de país Wi-Fi inválido (use 2 letras, ex.: BR).")
	}
	out.WifiCountry = country

	if mode == "hotspot" {
		ssid := strings.TrimSpace(req.WifiSSID)
		if len(ssid) == 0 || len(ssid) > 32 || hasControlChars(ssid) {
			return out, errors.New("Nome da rede Wi-Fi (SSID) inválido.")
		}
		if req.WifiPassword != "" {
			if len(req.WifiPassword) < 8 || len(req.WifiPassword) > 63 || hasControlChars(req.WifiPassword) {
				return out, errors.New("Senha do Wi-Fi deve ter entre 8 e 63 caracteres (ou ficar vazia para rede aberta).")
			}
		}
		out.WifiSSID = ssid
		out.WifiPassword = req.WifiPassword
	}

	return out, nil
}

func newServer(cfg Config) *Server {
	prov := false
	if cfg.ProvisionedFile != "" {
		if _, err := os.Stat(cfg.ProvisionedFile); err == nil {
			prov = true
		}
	}
	return &Server{
		cfg:         cfg,
		provisioned: prov,
		attempts:    map[string][]time.Time{},
	}
}

func (s *Server) isProvisioned() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.provisioned {
		return true
	}
	if s.cfg.ProvisionedFile != "" {
		if _, err := os.Stat(s.cfg.ProvisionedFile); err == nil {
			s.provisioned = true
			return true
		}
	}
	return false
}

func (s *Server) allowAttempt(ip string) bool {
	s.amu.Lock()
	defer s.amu.Unlock()
	now := time.Now()
	kept := s.attempts[ip][:0]
	for _, ts := range s.attempts[ip] {
		if now.Sub(ts) < 10*time.Minute {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= 10 {
		s.attempts[ip] = kept
		return false
	}
	s.attempts[ip] = append(kept, now)
	return true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) readWifiScan() []WifiNetwork {
	if s.cfg.ScanFile == "" {
		return []WifiNetwork{}
	}
	data, err := os.ReadFile(s.cfg.ScanFile)
	if err != nil {
		return []WifiNetwork{}
	}
	var list []WifiNetwork
	if json.Unmarshal(data, &list) != nil || list == nil {
		return []WifiNetwork{}
	}
	return list
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Método não permitido")
		return
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "torgate"
	}
	s.mu.Lock()
	fin := s.finishing
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"mode":               s.cfg.Mode,
		"hostname":           hostname,
		"hotspot_ssid":       s.cfg.HotspotSSID,
		"wifi_networks":      s.readWifiScan(),
		"provisioned":        s.isProvisioned(),
		"finishing":          fin,
		"default_wg_port":    51900,
		"default_admin_port": 51821,
	})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Método não permitido")
		return
	}
	if !s.allowAttempt(clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "Muitas tentativas. Aguarde alguns minutos.")
		return
	}
	if s.isProvisioned() {
		writeError(w, http.StatusConflict, "Dispositivo já provisionado.")
		return
	}

	var req setupRequest
	body := io.LimitReader(r.Body, 16385)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Requisição JSON inválida.")
		return
	}

	norm, err := validateSetupRequest(req, s.cfg.Mode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.mu.Lock()
	if s.provisioned {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "Dispositivo já provisionado.")
		return
	}
	s.mu.Unlock()

	payload, err := json.Marshal(norm)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Falha interna ao preparar configuração.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, s.cfg.ApplyCmd)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		log.Printf("torgate-apply-config falhou: %s", errMsg)
		writeError(w, http.StatusInternalServerError, "Falha ao aplicar configuração no sistema.")
		return
	}

	var res applyResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		log.Printf("Resposta inválida de torgate-apply-config: %v", err)
		writeError(w, http.StatusInternalServerError, "Resposta inválida do provisionador.")
		return
	}

	s.mu.Lock()
	s.provisioned = true
	if s.cfg.AutoFinalize > 0 && s.autoTimer == nil {
		s.autoTimer = time.AfterFunc(s.cfg.AutoFinalize, func() {
			s.triggerFinalizeOnce()
		})
	}
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, res)
}

func (s *Server) triggerFinalizeOnce() {
	s.mu.Lock()
	if !s.provisioned || s.finishing {
		s.mu.Unlock()
		return
	}
	s.finishing = true
	if s.autoTimer != nil {
		s.autoTimer.Stop()
		s.autoTimer = nil
	}
	s.mu.Unlock()

	time.Sleep(s.cfg.FinishDelay)

	var cmd *exec.Cmd
	if s.cfg.UseSystemdRun {
		cmd = exec.Command("systemd-run", "--no-block", "--unit=torgate-finalize-job", s.cfg.FinalizeCmd)
	} else {
		cmd = exec.Command(s.cfg.FinalizeCmd)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("Erro ao iniciar torgate-finalize: %v (%s)", err, strings.TrimSpace(string(out)))
	}
}

func (s *Server) handleFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Método não permitido")
		return
	}
	if !s.isProvisioned() {
		writeError(w, http.StatusConflict, "Conclua o provisionamento inicial primeiro.")
		return
	}

	s.mu.Lock()
	already := s.finishing
	s.mu.Unlock()

	if !already {
		go s.triggerFinalizeOnce()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"already_finishing": already,
	})
}

func isCaptiveProbe(path string) bool {
	switch path {
	case "/generate_204", "/gen_204", "/hotspot-detect.html", "/library/test/success.html",
		"/ncsi.txt", "/connecttest.txt", "/canonical.html", "/redirect", "/success.txt":
		return true
	default:
		return false
	}
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/setup", s.handleSetup)
	mux.HandleFunc("/api/finish", s.handleFinish)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/style.css" || r.URL.Path == "/app.js" {
			file := "web/index.html"
			ct := "text/html; charset=utf-8"
			if r.URL.Path == "/style.css" {
				file = "web/style.css"
				ct = "text/css; charset=utf-8"
			} else if r.URL.Path == "/app.js" {
				file = "web/app.js"
				ct = "application/javascript; charset=utf-8"
			}
			data, err := staticFS.ReadFile(file)
			if err != nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(data)
			return
		}

		if isCaptiveProbe(r.URL.Path) || (s.cfg.Mode == "hotspot" && r.Method == http.MethodGet) {
			targetHost := r.Host
			if targetHost == "" {
				targetHost = "10.99.0.1"
			}
			http.Redirect(w, r, fmt.Sprintf("http://%s/", targetHost), http.StatusFound)
			return
		}

		http.NotFound(w, r)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origin := r.Header.Get("Origin")
			if origin != "" && origin != "http://"+r.Host && origin != "https://"+r.Host {
				writeError(w, http.StatusForbidden, "Origem inválida")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func main() {
	cfg := loadConfig()
	srv := newServer(cfg)
	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.handler(),
		ReadHeaderTimeout: 8 * time.Second,
		ReadTimeout:       25 * time.Second,
		WriteTimeout:      50 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("TorGate Setup Wizard (%s) em http://%s", cfg.Mode, cfg.Listen)
	log.Fatal(httpSrv.ListenAndServe())
}
