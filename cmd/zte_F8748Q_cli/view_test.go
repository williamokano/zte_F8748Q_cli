package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

// Every command that only reads runs against the fake router: as a table, as
// JSON, and when the router has nothing to show.
func TestViewCommands(t *testing.T) {
	tests := []struct {
		args string
		rows []string // expected lines, with single spaces
		json string
	}{
		{"lan client list", []string{"- 192.0.2.30 00:00:5e:00:53:30 factory LAN5", "1 connected"}, `"online": true`},
		{"lan client list --all", []string{"desktop 192.0.2.30 00:00:5e:00:53:30 factory LAN5 yes 2h0m",
			"old-laptop 192.0.2.31 00:00:5e:00:53:31 factory LAN2 no 1m0s", "1 connected, 1 not connected"}, `"lease_seconds": 60`},
		{"lan client count", []string{"LAN2 0 1", "LAN5 1 0", "TOTAL 1 1"}, `"not_connected": 1`},
		{"lan port list", []string{"LAN1 no link - - 0 B 0 B 0/0", "LAN5 up 10000 Mbps Full 6.4 TiB 2.0 KiB 3/0"}, `"rx_bytes": 7086709774816`},
		{"lan mac list", []string{"02:00:00:00:00:10 private AP3 4m58s", "00:00:5e:00:53:30 factory LAN5 1m16s"}, `"expires_seconds": 298.33`},
		{"dhcp lease list", []string{"name-from-dhcp 192.0.2.11 02:00:00:00:00:11 private AP3 never ends"}, `"port": "AP3"`},
		{"system status", []string{"Firmware V2.0.10P1N6B", "CPU per core 3% 1% 0% 2%", "CPU temperature 77 °C", "Uptime 1d1h"}, `"memory_percent": 36`},
		{"wan status", []string{"IPv4 Connected", "IP 198.51.100.7", "DNS 203.0.113.1, 203.0.113.2", "VLAN 10", "Last error -"}, `"last_error": ""`},
		{"wan fibre status", []string{"Registration operation", "Signal lost no", "Receive power -10.5 dBm"}, `"rx_dbm": -10.5109`},
		{"voip status", []string{"line 1 5550100 registered", "line 2 - inactive", "phone 1 - ringing", "phone 2 - 99"}, `"number": "5550100"`},
		{"usb list", []string{"stick 2.0 GiB 1.0 GiB"}, `"free_kib": 1048576`},
		{"route list", []string{"0.0.0.0/0 198.51.100.1 internet", "192.0.2.0/24 - LAN", "fe80::/64 - LAN"}, `"destination": "192.0.2.0/24"`},
		{"dhcp show", []string{"Status on", "Router 192.0.2.1", "Range 192.0.2.2 to 192.0.2.254", "Lease time 1d0h", "DNS 192.0.2.1"}, `"lease_seconds": 86400`},
		{"dhcp reservation list", []string{"Bd1 nas 00:00:5e:00:53:30 192.0.2.30"}, `"id": "Bd1"`},
		{"port-forward list", []string{"PtMapping1 web on tcp 8443 192.0.2.30 443 anywhere",
			"PtMapping2 game off tcp+udp 7000-7010 192.0.2.31 7000-7010 203.0.113.5-203.0.113.9"}, `"external_port_first": 8443`},
		{"dns host list", []string{"DNSHL1 nas 192.0.2.30"}, `"name": "nas"`},
		{"wifi radio list", []string{"RD1 2.4GHz on 6 (auto) 20MHz 20MHz b,g,n,ax,be 100% DEI", "RD2 5GHz off (auto) - 160MHz a,n,ac,ax,be 100% DEI"}, `"max_width": "160MHz"`},
		{"wifi wps show", []string{"AP1 off pin", "AP5 on button"}, `"mode": "button"`},
		{"wifi access list", []string{"AP1 Home off - - -", "AP3 Guest block ACL1 neighbour 00:00:5e:00:53:50"}, `"mode": "block"`},
		{"wifi mesh show", []string{"Status on", "Roaming limit 2.4 GHz -60 dBm", "Steering (802.11r) off", "Device steering on"}, `"device_steering": true`},
		{"wifi mlo show", []string{"Status off"}, `"enabled": false`},
		{"firewall show", []string{"Status on", "Level Middle", "DoS protection on"}, `"dos_protection": true`},
		{"firewall filter list", []string{"MAC filter on mode: allow", "URL filter off mode: block", "ip IP1 printer on Discard 192.0.2.40/32 to ::, protocol 6",
			"mac MAC1 tv on allow 00:00:5e:00:53:60 to 00:00:00:00:00:00", "url URL1 ads off block ads.example"}, `"match": "ads.example"`},
		{"dmz show", []string{"Status off", "Target -"}, `"target": ""`},
		{"upnp show", []string{"Status on"}, `"enabled": true`},
	}
	// These show one thing that always exists, so no data is an error.
	settings := map[string]bool{"dhcp show": true, "wifi mesh show": true, "firewall show": true,
		"firewall filter list": true, "dmz show": true, "upnp show": true}
	router, host := fakerouter.New(t)
	setup(t, map[string]string{"ZTE_HOST": host, "ZTE_USERNAME": fakerouter.Username, "ZTE_PASSWORD": fakerouter.Password}, "")
	run := func(t *testing.T, args string) string {
		t.Helper()
		var out, logs bytes.Buffer
		a := &app{in: strings.NewReader(""), out: &out, errOut: &logs, connect: connectRouter}
		if err := a.run(context.Background(), strings.Fields(args)); err != nil || logs.Len() != 0 {
			t.Errorf("err %v, logs %q", err, logs.String())
		}
		if strings.Contains(out.String(), "secret") {
			t.Errorf("output has a login name: %q", out.String())
		}
		return out.String()
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			router.Empty = false
			lines := map[string]bool{}
			out := run(t, tt.args)
			for line := range strings.Lines(out) {
				lines[strings.Join(strings.Fields(line), " ")] = true
			}
			for _, want := range tt.rows {
				if !lines[want] {
					t.Errorf("no line %q in:\n%s", want, out)
				}
			}
			if out := run(t, tt.args+" --json"); !json.Valid([]byte(out)) || !strings.Contains(out, tt.json) {
				t.Errorf("no %q in JSON:\n%s", tt.json, out)
			}

			router.Empty = true
			if settings[tt.args] {
				a := &app{in: strings.NewReader(""), out: &bytes.Buffer{}, errOut: &bytes.Buffer{}, connect: connectRouter}
				if err := a.run(context.Background(), strings.Fields(tt.args)); err == nil {
					t.Error("a missing setting was shown as if it were off")
				}
				return
			}
			run(t, tt.args)
			if out := run(t, tt.args+" --json"); !json.Valid([]byte(out)) || strings.TrimSpace(out) == "null" {
				t.Errorf("no data: JSON is %q", out)
			}
		})
	}
	if len(router.Writes) != 0 {
		t.Error("a read-only command wrote to the router")
	}
}
