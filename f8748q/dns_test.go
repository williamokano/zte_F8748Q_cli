package f8748q

import (
	"context"
	"maps"
	"strings"
	"testing"
)

func TestAddDNSHost(t *testing.T) {
	router, cfg := newFakeRouter(t)
	got, err := login(t, cfg).AddDNSHost(context.Background(), DNSHost{Name: "tv.home", IP: "192.0.2.40"})
	if want := (DNSHost{ID: "DNSHL2", Name: "tv.home", IP: "192.0.2.40"}); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	want := map[string]string{"_InstID": "IGD.DNSHL2", "HostName": "tv.home", "IPAddress": "192.0.2.40"}
	if len(router.DNSHosts) != 2 || !maps.Equal(router.DNSHosts[1], want) {
		t.Errorf("router has %v", router.DNSHosts)
	}
	if form := router.Writes[0]; len(router.Writes) != 1 || form.Get("OBJID") != "DNS" || form.Get("LeaseTime") != "isDNSHOSTInst" || len(form) != 7 {
		t.Errorf("sent %v", router.Writes)
	}
}

func TestRemoveDNSHost(t *testing.T) {
	router, cfg := newFakeRouter(t)
	got, err := login(t, cfg).RemoveDNSHost(context.Background(), "dnshl1")
	if err != nil || got.Name != "nas" || len(router.DNSHosts) != 0 {
		t.Errorf("got %+v, %v, router has %v", got, err, router.DNSHosts)
	}
	if form := router.Writes[0]; form.Get("IF_ACTION") != "Delete" || form.Get("_InstID") != "IGD.DNSHL1" || form.Get("HostName") != "nas" {
		t.Errorf("sent %v", form)
	}
}

// Names from DHCP can't be removed, and don't get in the way of other changes.
func TestDNSHostsFromDHCP(t *testing.T) {
	router, cfg := newFakeRouter(t)
	router.DNSHosts = append(router.DNSHosts,
		map[string]string{"_InstID": "IGD.DNSHL7", "HostName": "phone", "IPAddress": "192.0.2.10", "LeaseTime": "3600"})
	c := login(t, cfg)
	if hosts, err := c.ListDNSHosts(context.Background()); err != nil || len(hosts) != 2 || hosts[0].FromDHCP || !hosts[1].FromDHCP {
		t.Errorf("got %+v, %v", hosts, err)
	}
	if _, err := c.RemoveDNSHost(context.Background(), "DNSHL7"); err == nil || !strings.Contains(err.Error(), "comes from DHCP") {
		t.Errorf("got %v", err)
	}
	if _, err := c.AddDNSHost(context.Background(), DNSHost{Name: "Phone", IP: "192.0.2.40"}); err == nil || !strings.Contains(err.Error(), "already exists: DNSHL7") {
		t.Errorf("got %v", err)
	}
	if len(router.Writes) != 0 {
		t.Errorf("sent %v", router.Writes)
	}
	if _, err := c.RemoveDNSHost(context.Background(), "DNSHL1"); err != nil {
		t.Error(err)
	}
}

func TestDNSHostErrors(t *testing.T) {
	router, cfg := newFakeRouter(t)
	c := login(t, cfg)
	for id, want := range map[string]string{"DNSHL9": "no DNS name DNSHL9", "nas": "invalid DNS name ID"} {
		if _, err := c.RemoveDNSHost(context.Background(), id); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", id, err)
		}
	}
	router.IgnoreWrites = true
	_, addErr := c.AddDNSHost(context.Background(), DNSHost{Name: "tv", IP: "192.0.2.40"})
	_, removeErr := c.RemoveDNSHost(context.Background(), "DNSHL1")
	for _, err := range []error{addErr, removeErr} {
		if err == nil || !strings.Contains(err.Error(), "did not apply") {
			t.Errorf("ignored: got %v", err)
		}
	}
	if len(router.Writes) != 2 {
		t.Errorf("sent %d changes", len(router.Writes))
	}
}

func TestDNSHostValidation(t *testing.T) {
	label := strings.Repeat("x", 63)
	for name, valid := range map[string]bool{
		"nas": true, "NAS-2.home": true, "3d-printer": true, label + ".home": true,
		"": false, "my nas": false, "nas.": false, ".nas": false, "a..b": false, "-nas": false, "nas-": false, "a_b": false,
		"é": false, "192.0.2.1": false, label + "x": false, strings.Repeat("abc.", 63) + "ab": false, "nas\n": false,
	} {
		if err := (DNSHost{Name: name, IP: "192.0.2.30"}).Validate(); (err == nil) != valid {
			t.Errorf("%q: got %v", name, err)
		}
	}
	for _, ip := range []string{"", "nas", "2001:db8::1", "0.0.0.0"} {
		if err := (DNSHost{Name: "nas", IP: ip}).Validate(); err == nil {
			t.Errorf("%q is valid", ip)
		}
	}
}
