package f8748q

import (
	"context"
	"maps"
	"strings"
	"testing"
)

func TestUpdateDHCP(t *testing.T) {
	tests := []struct {
		name    string
		update  DHCPUpdate
		changed map[string]string // everything else must stay the same
	}{
		{"range", DHCPUpdate{Range: &AddressRange{"192.0.2.10", "192.0.2.99"}}, map[string]string{"MinAddress": "192.0.2.10", "MaxAddress": "192.0.2.99"}},
		{"lease", DHCPUpdate{Lease: ptr(int64(3600))}, map[string]string{"LeaseTime": "3600"}},
		{"endless lease", DHCPUpdate{Lease: ptr(int64(-1))}, map[string]string{"LeaseTime": "-1"}},
		{"one DNS server", DHCPUpdate{DNS: []string{"203.0.113.1"}}, map[string]string{"DNSServer1": "203.0.113.1"}},
		{"two DNS servers", DHCPUpdate{DNS: []string{"203.0.113.1", "203.0.113.2"}}, map[string]string{"DNSServer1": "203.0.113.1", "DNSServer2": "203.0.113.2"}},
		{"domain", DHCPUpdate{Domain: ptr("lan.example")}, map[string]string{"DomainName": "lan.example"}},
		{"same", DHCPUpdate{Domain: ptr("home"), DNS: []string{"192.0.2.1"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			want := maps.Clone(router.DHCP)
			maps.Copy(want, tt.changed)
			c := login(t, cfg)
			got, err := c.UpdateDHCP(context.Background(), tt.update)
			if err != nil || got.Domain != want["DomainName"] || got.First != want["MinAddress"] {
				t.Errorf("got %+v, %v", got, err)
			}
			if !maps.Equal(router.DHCP, want) {
				t.Errorf("router has %v", router.DHCP)
			}
			if tt.changed == nil {
				if len(router.Writes) != 0 {
					t.Error("wrote without a change")
				}
				return
			}
			form := router.Writes[0]
			if host, _, _ := strings.Cut(cfg.Host, ":"); form.Get("IF_URL_HOST") != host || !form.Has("IPRouters") || len(form) != 17 {
				t.Errorf("sent %v", form)
			}
			if form.Get("IPAddr") == "192.0.2.1" || form.Get("SubnetMask") != "255.255.255.0" {
				t.Error("encrypted the wrong fields")
			}
		})
	}
}

// With the ISP's DNS servers, the page doesn't send any. Setting some turns
// that off.
func TestUpdateDHCPWithISPDNS(t *testing.T) {
	router, cfg := newFakeRouter(t)
	router.DHCP["DnsServerSource"] = "1"
	router.DHCP["DNSServer1"] = ""
	c := login(t, cfg)
	if _, err := c.UpdateDHCP(context.Background(), DHCPUpdate{Domain: ptr("x")}); err != nil || router.Writes[0].Has("DNSServer1") {
		t.Errorf("err %v, sent %v", err, router.Writes)
	}
	if _, err := c.UpdateDHCP(context.Background(), DHCPUpdate{DNS: []string{"203.0.113.1"}}); err != nil ||
		router.DHCP["DnsServerSource"] != "0" || router.DHCP["DNSServer1"] != "203.0.113.1" || router.DHCP["DNSServer2"] != "0.0.0.0" {
		t.Errorf("err %v, router has %v", err, router.DHCP)
	}
}

func TestUpdateDHCPRefusals(t *testing.T) {
	tests := []struct {
		name    string
		first   string
		last    string
		current map[string]string
		want    string
	}{
		{"outside", "198.51.100.1", "198.51.100.9", nil, "not in the local network"},
		{"router", "192.0.2.1", "192.0.2.99", nil, "router's own"},
		{"network", "192.0.2.0", "192.0.2.99", nil, "network itself"},
		{"broadcast", "192.0.2.2", "192.0.2.255", nil, "broadcast"},
		{"router inside", "192.0.2.2", "192.0.2.99", map[string]string{"IPAddr": "192.0.2.50"}, "includes the router's own address"},
		{"reservation", "192.0.2.31", "192.0.2.99", nil, "leaves out 192.0.2.30, which is reserved by Bd1 (nas)"},
		{"no address", "192.0.2.2", "192.0.2.99", map[string]string{"IPAddr": ""}, "usable IPAddr"},
		{"garbage", "192.0.2.2", "192.0.2.99", map[string]string{"MaxAddress": "\x01\x02"}, "usable MaxAddress"},
		{"no DNS", "192.0.2.2", "192.0.2.99", map[string]string{"DNSServer1": ""}, "usable DNSServer1"},
		{"no lease time", "192.0.2.2", "192.0.2.99", map[string]string{"LeaseTime": ""}, "usable LeaseTime"},
		{"unknown DNS source", "192.0.2.2", "192.0.2.99", map[string]string{"DnsServerSource": "7"}, "usable DnsServerSource"},
	}
	for _, tt := range tests {
		router, cfg := newFakeRouter(t)
		maps.Copy(router.DHCP, tt.current)
		_, err := login(t, cfg).UpdateDHCP(context.Background(), DHCPUpdate{Range: &AddressRange{tt.first, tt.last}})
		if err == nil || !strings.Contains(err.Error(), tt.want) || len(router.Writes) != 0 {
			t.Errorf("%s: got %v and %d writes, want %q", tt.name, err, len(router.Writes), tt.want)
		}
	}
	router, cfg := newFakeRouter(t)
	delete(router.DHCP, "DomainName")
	_, err := login(t, cfg).UpdateDHCP(context.Background(), DHCPUpdate{Lease: ptr(int64(60))})
	if err == nil || !strings.Contains(err.Error(), "usable DomainName") || len(router.Writes) != 0 {
		t.Errorf("no domain: got %v", err)
	}
}

func TestUpdateDHCPProblems(t *testing.T) {
	update := DHCPUpdate{Lease: ptr(int64(3600))}
	for name, tt := range map[string]struct {
		damage func(router map[string]string, clear func()) string
		want   string
	}{
		"reservations lost":  {func(_ map[string]string, clear func()) string { clear(); return "" }, "also changed the reservations"},
		"-1381":              {func(map[string]string, func()) string { return "-1381" }, "check both"},
		"other error":        {func(map[string]string, func()) string { return "-1" }, "router error"},
		"other setting lost": {func(d map[string]string, _ func()) string { d["DomainName"] = "x"; return "" }, "not as expected"},
	} {
		t.Run(name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			router.OnDHCPWrite = func() string { return tt.damage(router.DHCP, func() { router.Reservations = nil }) }
			_, err := login(t, cfg).UpdateDHCP(context.Background(), update)
			if err == nil || !strings.Contains(err.Error(), tt.want) || len(router.Writes) != 1 {
				t.Errorf("got %v and %d writes, want %q", err, len(router.Writes), tt.want)
			}
		})
	}
	router, cfg := newFakeRouter(t)
	router.IgnoreWrites = true
	if _, err := login(t, cfg).UpdateDHCP(context.Background(), update); err == nil || !strings.Contains(err.Error(), "did not apply") {
		t.Errorf("ignored: got %v", err)
	}
}

func TestDHCPValidation(t *testing.T) {
	tests := []struct {
		name   string
		update DHCPUpdate
		want   string // empty if valid
	}{
		{"nothing", DHCPUpdate{}, "nothing to change"},
		{"reversed", DHCPUpdate{Range: &AddressRange{"192.0.2.9", "192.0.2.2"}}, "range must"},
		{"half", DHCPUpdate{Range: &AddressRange{First: "192.0.2.9"}}, "range must"},
		{"shortest", DHCPUpdate{Lease: ptr(int64(60))}, ""},
		{"too short", DHCPUpdate{Lease: ptr(int64(59))}, "lease time"},
		{"too long", DHCPUpdate{Lease: ptr(int64(157680001))}, "lease time"},
		{"no servers", DHCPUpdate{DNS: []string{}}, "one or two"},
		{"three servers", DHCPUpdate{DNS: []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"}}, "one or two"},
		{"server name", DHCPUpdate{DNS: []string{"dns.example"}}, "IPv4"},
		{"empty domain", DHCPUpdate{Domain: ptr("")}, "domain must"},
		{"long domain", DHCPUpdate{Domain: ptr(strings.Repeat("x", 65))}, "domain must"},
		{"space", DHCPUpdate{Domain: ptr("my home")}, "domain must"},
	}
	for _, tt := range tests {
		err := tt.update.Validate()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: got %v, want %q", tt.name, err, tt.want)
		}
	}
}
