package main

import (
	"strings"
	"testing"

	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

func TestDNSHostChanges(t *testing.T) {
	router, host := fakerouter.New(t)
	setup(t, map[string]string{"ZTE_HOST": host, "ZTE_USERNAME": fakerouter.Username, "ZTE_PASSWORD": fakerouter.Password}, "")
	for _, tt := range [][2]string{
		{"add --name tv.home --ip 192.0.2.40", "DNSHL2 (tv.home) added\n"},
		{"remove DNSHL1", "DNSHL1 (nas) removed\n"},
	} {
		args, want := tt[0], tt[1]
		if out := runOnFake(t, append([]string{"dns", "host"}, strings.Fields(args)...)...); out != want {
			t.Errorf("%s: printed %q", args, out)
		}
	}
	if len(router.DNSHosts) != 1 || router.DNSHosts[0]["HostName"] != "tv.home" {
		t.Errorf("router has %v", router.DNSHosts)
	}
}

func TestDNSHostMistakesDoNotLogIn(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	for args, want := range map[string]string{
		"add --name nas":                "ip",
		"add --name a_b --ip 192.0.2.1": "name must be",
		"add --name nas --ip nas":       "IP must be",
		"remove":                        "missing argument",
		"remove nas":                    "invalid DNS name ID",
	} {
		r := runCLI(t, "", nil, append([]string{"dns", "host"}, strings.Fields(args)...)...)
		if r.err == nil || !strings.Contains(r.err.Error(), want) || r.logins != 0 {
			t.Errorf("%s: got %v and %d logins, want %q", args, r.err, r.logins, want)
		}
	}
}
