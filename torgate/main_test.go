package main

import (
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	salt := []byte("abcdefghijklmnop")
	record := "pbkdf2-250k:6162636465666768696a6b6c6d6e6f70:"
	h := hashPassword([]byte("long secure password"), salt)
	const hexDigits = "0123456789abcdef"
	buf := make([]byte, len(h)*2)
	for i, b := range h {
		buf[i*2] = hexDigits[b>>4]
		buf[i*2+1] = hexDigits[b&15]
	}
	record += string(buf)
	if !checkPassword("long secure password", []byte(record)) {
		t.Fatal("correct password rejected")
	}
	if checkPassword("wrong password", []byte(record)) {
		t.Fatal("wrong password accepted")
	}
}
func TestCircuits(t *testing.T) {
	raw := "4 BUILT $AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA~Entry,$BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB~Middle,$CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC~Exit PURPOSE=GENERAL\n5 LAUNCHED $DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD~One PURPOSE=HS_CLIENT_INTRO"
	streams := "10 SUCCEEDED 4 example.com:443 PURPOSE=USER\n11 NEW 5 example.org:80 PURPOSE=USER"
	c := parseCircuits(raw, streams)
	if len(c) != 2 || len(c[0].Nodes) != 3 || c[0].Streams != 1 {
		t.Fatalf("parse returned %#v", c)
	}
	if c[0].Nodes[2].Name != "Exit" || c[1].Purpose != "HS_CLIENT_INTRO" {
		t.Fatalf("invalid relay or purpose: %#v", c)
	}
}
func TestNamePattern(t *testing.T) {
	if !goodName.MatchString("Meu Celular 2") || goodName.MatchString("bad\nname") {
		t.Fatal("validation mismatch")
	}
	if strings.Contains(quoteSQL("foo'bar"), "foo'bar") {
		t.Fatal("quoteSQL did not escape")
	}
}

func TestRateLimiting(t *testing.T) {
	app := &App{attempts: map[string][]time.Time{}}
	ip := "10.88.0.2"
	for i := 0; i < 7; i++ {
		if !app.allowed(ip) {
			t.Fatalf("attempt %d should be allowed", i)
		}
		app.failed(ip)
	}
	if !app.allowed(ip) {
		t.Fatal("8th check should still be allowed before failure")
	}
	app.failed(ip)
	if app.allowed(ip) {
		t.Fatal("9th check should be blocked by rate limit")
	}
}

func TestMalformedCircuits(t *testing.T) {
	circs := parseCircuits("", "")
	if len(circs) != 0 {
		t.Fatalf("expected empty circuits on empty input, got %d", len(circs))
	}

	raw := "invalid_line_without_enough_tokens\ncircuit-status=\nNOTANINT BUILT $ABC"
	circs = parseCircuits(raw, "")
	if len(circs) != 0 {
		t.Fatalf("expected 0 parsed circuits for invalid lines, got %d", len(circs))
	}
}

func TestCentroidsMap(t *testing.T) {
	if pos, ok := centroids["br"]; !ok || pos[0] != -14 || pos[1] != -52 {
		t.Fatalf("unexpected centroid for Brazil: %#v", pos)
	}
	if _, ok := centroids["nonexistent"]; ok {
		t.Fatal("nonexistent country code should not be in centroids")
	}
}
