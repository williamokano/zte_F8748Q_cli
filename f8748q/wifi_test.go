package f8748q

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"maps"
	"os"
	"slices"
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
	want := WiFi{ID: "AP3", SSID: "Guest", Enabled: true, MaxClients: 32, Security: "WPA2_PSK_AES", Radio: "RD1", RadioOn: true,
		Band: "2.4GHz", Channel: 6, AutoChannel: true, Width: "20MHz", Standard: "b,g,n,ax,be", Clients: 2, TxBytes: 42}
	if len(list) != 5 || list[1] != want {
		t.Errorf("got %+v", list)
	}
}

func TestListWiFiShowsLocks(t *testing.T) {
	router, cfg := newFakeRouter(t)
	router.BandSteering, router.MLOSSID = true, "2"
	list, err := login(t, cfg).ListWiFi(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, n := range list {
		got[n.ID] = n.LockedBy
	}
	if want := map[string]string{"AP1": "", "AP3": "", "AP5": BandSteering, "AP6": MLO, "AP9": BandSteering}; !maps.Equal(got, want) {
		t.Errorf("got %v", got)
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
		{"everything", "AP3", WiFiUpdate{Enabled: ptr(false), SSID: ptr("X"), Password: ptr("p@ss=w%rd é"[:9])}, "X", "0", "p@ss=w%rd", 1, false},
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

func TestUpdateWiFiOptions(t *testing.T) {
	tests := []struct {
		name, id string
		update   WiFiUpdate
		field    string
		want     string
		password string
	}{
		{"hidden", "AP3", WiFiUpdate{Hidden: ptr(true)}, "ESSIDHideEnable", "1", "guest & pass+1"},
		{"isolated", "AP3", WiFiUpdate{Isolated: ptr(true)}, "VapIsolationEnable", "1", "guest & pass+1"},
		{"max clients", "AP3", WiFiUpdate{MaxClients: ptr(31)}, "MaxUserNum", "31", "guest & pass+1"},
		{"security", "AP3", WiFiUpdate{Security: ptr("wpa2+wpa3")}, "WebSecType", "WPA2_PSK_WPA3_SAE_AES", "guest & pass+1"},
		{"open to WPA2", "AP6", WiFiUpdate{Security: ptr("wpa2"), Password: ptr("new-password")}, "WebSecType", "WPA2_PSK_AES", "new-password"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			i := slices.IndexFunc(router.APs, func(ap map[string]string) bool { return ap["_InstID"] == "DEV.WIFI."+tt.id })
			want := maps.Clone(router.APs[i])
			want[tt.field] = tt.want
			if tt.want == "WPA2_PSK_WPA3_SAE_AES" {
				want["BeaconType"] = "11iandWPA3"
			}
			if err := login(t, cfg).UpdateWiFi(context.Background(), tt.id, tt.update); err != nil {
				t.Fatal(err)
			}
			if got := router.APs[i]; !maps.Equal(got, want) || router.Passwords[tt.id] != tt.password {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestControlledWiFiIsRefused(t *testing.T) {
	tests := []struct {
		id, mlo  string
		steering bool
		want     string
	}{
		{"AP5", "", true, "band steering"},
		{"AP9", "", true, "band steering"},
		{"AP5", "1", false, "MLO"},
		{"AP6", "2", false, "MLO"},
		{"AP1", "1", true, ""},
		{"AP5", "2", false, ""},
		{"AP5", "", false, ""},
	}
	for _, tt := range tests {
		router, cfg := newFakeRouter(t)
		router.BandSteering, router.MLOSSID = tt.steering, tt.mlo
		err := login(t, cfg).UpdateWiFi(context.Background(), tt.id, WiFiUpdate{Enabled: ptr(tt.id == "AP6")})
		if tt.want == "" {
			if err != nil {
				t.Errorf("%+v: %v", tt, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tt.want) || len(router.Writes) != 0 {
			t.Errorf("%+v: got %v, %d writes", tt, err, len(router.Writes))
		}
	}
}

func TestBandSteeringCopiesAP1(t *testing.T) {
	router, cfg := newFakeRouter(t)
	router.BandSteering = true
	update := WiFiUpdate{Enabled: ptr(false), SSID: ptr("New"), Password: ptr("new-password"), Hidden: ptr(true),
		Isolated: ptr(true), MaxClients: ptr(10), Security: ptr("wpa2+wpa3")}
	if err := login(t, cfg).UpdateWiFi(context.Background(), "AP1", update); err != nil {
		t.Fatal(err)
	}
	for i, id := range map[int]string{0: "AP1", 2: "AP5", 4: "AP9"} {
		ap, clients, security := router.APs[i], "32", "WPA2_PSK_WPA3_SAE_AES"
		if id == "AP1" {
			clients = "10"
		}
		if id == "AP9" {
			security = "WPA3_SAE_AES"
		}
		if ap["ESSID"] != "New" || router.Passwords[id] != "new-password" || ap["Enable"] != "0" || ap["ESSIDHideEnable"] != "1" ||
			ap["VapIsolationEnable"] != "1" || ap["MaxUserNum"] != clients || ap["WebSecType"] != security {
			t.Errorf("%s: got %v", id, ap)
		}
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
		{"open network to WPA2", "AP6", WiFiUpdate{Security: ptr("wpa2")}, "needs one"},
		{"unknown security", "AP3", WiFiUpdate{Security: ptr("open")}, "must be one of"},
		{"too many clients", "AP3", WiFiUpdate{MaxClients: ptr(33)}, "1 to 32"},
		{"WPA2 on 6 GHz", "AP9", WiFiUpdate{Security: ptr("wpa2")}, "only support wpa3"},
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
