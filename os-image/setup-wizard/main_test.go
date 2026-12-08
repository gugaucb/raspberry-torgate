package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validBaseRequest() setupRequest {
	return setupRequest{
		EndpointMode:         "duckdns",
		DuckDNSDomain:        "Meu-Pi.duckdns.org",
		DuckDNSToken:         "12345678-abcd-ef01-234567",
		WGPort:               51900,
		AdminPort:            51821,
		AdminPassword:        "SenhaSuperForte123!",
		AdminPasswordConfirm: "SenhaSuperForte123!",
		WifiCountry:          "br",
	}
}

func TestValidateSetupRequest(t *testing.T) {
	// Valid DuckDNS in LAN mode
	req := validBaseRequest()
	norm, err := validateSetupRequest(req, "lan")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if norm.DuckDNSDomain != "meu-pi" {
		t.Fatalf("expected normalized domain meu-pi, got %q", norm.DuckDNSDomain)
	}
	if norm.WifiCountry != "BR" {
		t.Fatalf("expected country BR, got %q", norm.WifiCountry)
	}

	// Valid custom endpoint in hotspot mode
	req2 := validBaseRequest()
	req2.EndpointMode = "custom"
	req2.CustomEndpoint = "vpn.example.com"
	req2.WifiSSID = "CasaWiFi"
	req2.WifiPassword = "wifi-password-123"
	norm2, err := validateSetupRequest(req2, "hotspot")
	if err != nil {
		t.Fatalf("unexpected error in hotspot mode: %v", err)
	}
	if norm2.CustomEndpoint != "vpn.example.com" || norm2.WifiSSID != "CasaWiFi" {
		t.Fatalf("unexpected normalized values: %+v", norm2)
	}

	cases := []struct {
		name string
		mode string
		mod  func(*setupRequest)
	}{
		{"short password", "lan", func(r *setupRequest) {
			r.AdminPassword = "short"
			r.AdminPasswordConfirm = "short"
		}},
		{"password mismatch", "lan", func(r *setupRequest) {
			r.AdminPasswordConfirm = "OutroValorMuitoLongo123"
		}},
		{"password newline", "lan", func(r *setupRequest) {
			r.AdminPassword = "SenhaForte\n12345"
			r.AdminPasswordConfirm = "SenhaForte\n12345"
		}},
		{"equal ports", "lan", func(r *setupRequest) {
			r.AdminPort = 51900
		}},
		{"port out of range", "lan", func(r *setupRequest) {
			r.WGPort = 80
		}},
		{"invalid duckdns domain", "lan", func(r *setupRequest) {
			r.DuckDNSDomain = "bad;rm -rf /"
		}},
		{"invalid duckdns token", "lan", func(r *setupRequest) {
			r.DuckDNSToken = "short"
		}},
		{"invalid custom endpoint", "lan", func(r *setupRequest) {
			r.EndpointMode = "custom"
			r.CustomEndpoint = "evil..host"
		}},
		{"hotspot missing ssid", "hotspot", func(r *setupRequest) {
			r.WifiSSID = ""
		}},
		{"hotspot short wifi password", "hotspot", func(r *setupRequest) {
			r.WifiSSID = "MinhaRede"
			r.WifiPassword = "123"
		}},
		{"invalid wifi country", "hotspot", func(r *setupRequest) {
			r.WifiSSID = "MinhaRede"
			r.WifiCountry = "BRA"
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := validBaseRequest()
			tc.mod(&r)
			if _, err := validateSetupRequest(r, tc.mode); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestCaptivePortalAndStatus(t *testing.T) {
	tmp := t.TempDir()
	scanPath := filepath.Join(tmp, "scan.json")
	if err := os.WriteFile(scanPath, []byte(`[{"ssid":"HomeNet","signal":80,"security":"WPA2"}]`), 0600); err != nil {
		t.Fatal(err)
	}

	srv := newServer(Config{
		Mode:        "hotspot",
		HotspotSSID: "TorGate-Setup-1234",
		ScanFile:    scanPath,
	})
	h := srv.handler()

	// Check status endpoint
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers")
	}
	if !strings.Contains(rec.Body.String(), "HomeNet") {
		t.Fatalf("expected HomeNet in status output: %s", rec.Body.String())
	}

	// Captive portal redirect
	for _, path := range []string{"/generate_204", "/hotspot-detect.html", "/random-unknown-path"} {
		cReq := httptest.NewRequest(http.MethodGet, path, nil)
		cReq.Host = "10.99.0.1"
		cRec := httptest.NewRecorder()
		h.ServeHTTP(cRec, cReq)
		if cRec.Code != http.StatusFound {
			t.Fatalf("expected 302 for %s, got %d", path, cRec.Code)
		}
		if loc := cRec.Header().Get("Location"); loc != "http://10.99.0.1/" {
			t.Fatalf("unexpected redirect location %q", loc)
		}
	}
}

func TestSetupAndFinishLifecycle(t *testing.T) {
	tmp := t.TempDir()
	stdinDump := filepath.Join(tmp, "stdin.json")
	finMarker := filepath.Join(tmp, "finalized")
	provMarker := filepath.Join(tmp, ".provisioned")

	applyScript := filepath.Join(tmp, "apply.sh")
	err := os.WriteFile(applyScript, []byte(`#!/usr/bin/env sh
cat > "`+stdinDump+`"
touch "`+provMarker+`"
printf '{"vpn_profile":"[Interface]\\n","vpn_qr_png_b64":"QUFB","admin_profile":"[Interface]\\n","admin_qr_png_b64":"QkJC","tls_fingerprint_sha256":"AA:BB","wg_port":51900,"admin_port":51821,"dashboard_url":"https://10.88.0.1:8443"}\n'
`), 0755)
	if err != nil {
		t.Fatal(err)
	}

	finalizeScript := filepath.Join(tmp, "finalize.sh")
	err = os.WriteFile(finalizeScript, []byte(`#!/usr/bin/env sh
touch "`+finMarker+`"
`), 0755)
	if err != nil {
		t.Fatal(err)
	}

	srv := newServer(Config{
		Mode:            "lan",
		ProvisionedFile: provMarker,
		ApplyCmd:        applyScript,
		FinalizeCmd:     finalizeScript,
		AutoFinalize:    0,
		FinishDelay:     10 * time.Millisecond,
		UseSystemdRun:   false,
	})
	h := srv.handler()

	// Finish before setup must fail with 409
	fEarly := httptest.NewRequest(http.MethodPost, "/api/finish", bytes.NewReader([]byte(`{}`)))
	fEarlyRec := httptest.NewRecorder()
	h.ServeHTTP(fEarlyRec, fEarly)
	if fEarlyRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 before setup, got %d", fEarlyRec.Code)
	}

	// Setup succeeds
	body, _ := json.Marshal(validBaseRequest())
	sReq := httptest.NewRequest(http.MethodPost, "/api/setup", bytes.NewReader(body))
	sReq.RemoteAddr = "192.0.2.10:12345"
	sRec := httptest.NewRecorder()
	h.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on setup, got %d: %s", sRec.Code, sRec.Body.String())
	}
	if !strings.Contains(sRec.Body.String(), `"tls_fingerprint_sha256":"AA:BB"`) {
		t.Fatalf("unexpected setup response: %s", sRec.Body.String())
	}

	// Second setup attempt must fail with 409 Conflict
	sReq2 := httptest.NewRequest(http.MethodPost, "/api/setup", bytes.NewReader(body))
	sReq2.RemoteAddr = "192.0.2.10:12346"
	sRec2 := httptest.NewRecorder()
	h.ServeHTTP(sRec2, sReq2)
	if sRec2.Code != http.StatusConflict {
		t.Fatalf("expected 409 on second setup, got %d", sRec2.Code)
	}

	// Finish triggers finalize script
	fReq := httptest.NewRequest(http.MethodPost, "/api/finish", bytes.NewReader([]byte(`{}`)))
	fRec := httptest.NewRecorder()
	h.ServeHTTP(fRec, fReq)
	if fRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on finish, got %d", fRec.Code)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(finMarker); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(finMarker); err != nil {
		t.Fatalf("expected finalize marker to be created: %v", err)
	}
}

func TestRateLimitingAndOriginCheck(t *testing.T) {
	srv := newServer(Config{Mode: "lan"})
	h := srv.handler()

	// Cross-origin POST blocked
	oReq := httptest.NewRequest(http.MethodPost, "/api/setup", bytes.NewReader([]byte(`{}`)))
	oReq.Host = "torgate.local"
	oReq.Header.Set("Origin", "http://evil.example")
	oRec := httptest.NewRecorder()
	h.ServeHTTP(oRec, oReq)
	if oRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", oRec.Code)
	}

	// Rate limit after 10 attempts
	for i := 0; i < 11; i++ {
		r := httptest.NewRequest(http.MethodPost, "/api/setup", bytes.NewReader([]byte(`{}`)))
		r.RemoteAddr = "198.51.100.5:4000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if i < 10 && rec.Code == http.StatusTooManyRequests {
			t.Fatalf("unexpected rate limit at attempt %d", i)
		}
		if i == 10 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429 at attempt %d, got %d", i, rec.Code)
		}
	}
}
