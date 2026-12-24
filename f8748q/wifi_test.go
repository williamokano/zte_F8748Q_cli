package f8748q

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/williamokano/zte_F8748Q_cli/internal/dial"
	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

func TestMain(m *testing.M) {
	dial.LoopbackOnly()
	os.Exit(m.Run())
}

func newFakeRouter(t *testing.T) (*fakerouter.Router, Config) {
	router, host := fakerouter.New(t)
	return router, Config{Host: host, Username: fakerouter.Username, Password: fakerouter.Password}
}

// 192.0.2.1 is reserved for documentation, so no router can have it.
func TestRealRoutersAreBlocked(t *testing.T) {
	for _, host := range []string{"192.0.2.1", "router.example"} {
		_, err := Login(context.Background(), Config{Host: host, Username: "u", Password: "p"})
		if err == nil || !strings.Contains(err.Error(), "blocked connection") {
			t.Errorf("%s: got %v", host, err)
		}
	}
}

func login(t *testing.T, cfg Config) *Client {
	t.Helper()
	c, err := Login(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	c.pollInterval = time.Millisecond
	return c
}

func ptr[T any](v T) *T { return &v }

func TestLogin(t *testing.T) {
	router, cfg := newFakeRouter(t)
	c := login(t, cfg)
	if err := c.Close(); err != nil || router.LoggedIn {
		t.Errorf("Close: err %v, still logged in %v", err, router.LoggedIn)
	}
	bad := cfg
	bad.Password = "nope"
	if _, err := Login(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "wrong password") {
		t.Errorf("wrong password: got %v", err)
	}
	router.Locked = 30
	if _, err := Login(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "30 seconds") {
		t.Errorf("locked: got %v", err)
	}
}

func TestLogsHaveNoSecrets(t *testing.T) {
	_, cfg := newFakeRouter(t)
	var logs bytes.Buffer
	cfg.Logger = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c := login(t, cfg)
	if _, err := c.ListWiFi(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateWiFi(context.Background(), "AP3", WiFiUpdate{Password: ptr("brand-new-pass")}); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"logged in", "changing WiFi", "KeyPassphrase", "logged out"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs lack %q", want)
		}
	}
	hash := sha256.Sum256([]byte("secret" + fakerouter.Challenge))
	for _, secret := range []string{"secret", hex.EncodeToString(hash[:]), fakerouter.Token, fakerouter.Challenge,
		"brand-new-pass", "guest & pass+1", "home-pass-1", fakerouter.EncryptForPage("home-pass-1")} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("logs contain %q", secret)
		}
	}
}

func TestListWiFi(t *testing.T) {
	_, cfg := newFakeRouter(t)
	list, err := login(t, cfg).ListWiFi(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := WiFi{ID: "AP3", SSID: "Guest", Enabled: true, Security: "WPA2_PSK_AES", Radio: "RD1", RadioOn: true,
		Band: "2.4GHz", Channel: 6, AutoChannel: true, Width: "20MHz", Standard: "b,g,n,ax,be", Clients: 2, TxBytes: 42}
	if len(list) != 4 || list[1] != want {
		t.Errorf("got %+v", list)
	}
}

func TestUpdateWiFi(t *testing.T) {
	tests := []struct {
		name         string
		id           string
		update       WiFiUpdate
		ssid, enable string
		password     string
		writes       int
		minimal      bool
	}{
		{"off", "AP3", WiFiUpdate{Enabled: ptr(false)}, "Guest", "0", "guest & pass+1", 1, true},
		{"already on", "AP3", WiFiUpdate{Enabled: ptr(true)}, "Guest", "1", "guest & pass+1", 0, false},
		{"rename keeps password", "ap3", WiFiUpdate{SSID: ptr("New & name+1")}, "New & name+1", "1", "guest & pass+1", 1, false},
		{"password", "AP3", WiFiUpdate{Password: ptr("exactly 16 chars")}, "Guest", "1", "exactly 16 chars", 1, false},
		{"same password is written", "AP3", WiFiUpdate{Password: ptr("guest & pass+1")}, "Guest", "1", "guest & pass+1", 1, false},
		{"everything", "AP3", WiFiUpdate{ptr(false), ptr("X"), ptr("p@ss=w%rd é"[:9])}, "X", "0", "p@ss=w%rd", 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			if err := login(t, cfg).UpdateWiFi(context.Background(), tt.id, tt.update); err != nil {
				t.Fatal(err)
			}
			ap := router.APs[1]
			if ap["ESSID"] != tt.ssid || ap["Enable"] != tt.enable || router.Passwords["AP3"] != tt.password {
				t.Errorf("got %v, password %q", ap, router.Passwords["AP3"])
			}
			if router.APs[0]["ESSID"] != "Home" || router.Passwords["AP1"] != "home-pass-1" {
				t.Error("another network changed")
			}
			if len(router.Writes) != tt.writes {
				t.Fatalf("%d writes, want %d", len(router.Writes), tt.writes)
			}
			if tt.minimal && len(router.Writes[0]) != 4 {
				t.Errorf("on/off sent more than the page does: %v", router.Writes[0])
			}
		})
	}
}

func TestUpdateWiFiErrors(t *testing.T) {
	tests := []struct {
		name, id string
		update   WiFiUpdate
		want     string
	}{
		{"nothing", "AP3", WiFiUpdate{}, "nothing to change"},
		{"bad ID", "Guest", WiFiUpdate{Enabled: ptr(true)}, "invalid WiFi ID"},
		{"unknown ID", "AP99", WiFiUpdate{Enabled: ptr(true)}, "no WiFi AP99"},
		{"short password", "AP3", WiFiUpdate{Password: ptr("short")}, "8 to 63"},
		{"long SSID", "AP3", WiFiUpdate{SSID: ptr(strings.Repeat("x", 33))}, "1 to 32"},
		{"open network", "AP6", WiFiUpdate{Password: ptr("long enough")}, "no password"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			err := login(t, cfg).UpdateWiFi(context.Background(), tt.id, tt.update)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if len(router.Writes) != 0 {
				t.Error("wrote to the router")
			}
		})
	}
	t.Run("ignored by router", func(t *testing.T) {
		router, cfg := newFakeRouter(t)
		router.IgnoreWrites = true
		err := login(t, cfg).UpdateWiFi(context.Background(), "AP3", WiFiUpdate{SSID: ptr("New")})
		if err == nil || !strings.Contains(err.Error(), "did not apply") {
			t.Errorf("got %v", err)
		}
	})
}
