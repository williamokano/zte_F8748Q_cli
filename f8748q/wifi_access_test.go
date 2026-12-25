package f8748q

import (
	"context"
	"strings"
	"testing"

	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

// modesOf returns the modes of AP1 and AP3.
func modesOf(router *fakerouter.Router) string {
	return router.AccessModes[0]["ACLPolicy"] + " " + router.AccessModes[1]["ACLPolicy"]
}

func TestSetWiFiAccessMode(t *testing.T) {
	// The fake router has a rule for a device that is not connected to AP3, and two
	// connected devices without a rule.
	addClients := func(r *fakerouter.Router) {
		for _, s := range r.Stations {
			r.AccessRules = append(r.AccessRules, map[string]string{"_InstID": "DEV.ACL" + s["_InstID"][len(s["_InstID"])-1:] + "0",
				"Name": "x", "Interface": "DEV.WIFI.AP3", "MACAddress": strings.ToUpper(s["MACAddress"])})
		}
	}
	tests := []struct {
		name, id, mode string
		force          bool
		prepare        func(*fakerouter.Router)
		modes          string
		want           string
	}{
		{"off", "ap3", "off", false, nil, "Disabled Disabled", ""},
		{"block", "AP1", "block", false, nil, "Ban Ban", ""},
		{"same", "AP3", "block", false, nil, "Disabled Ban", ""},
		{"allow without rules", "AP1", "allow", true, nil, "Disabled Ban", "no rules"},
		{"allow cuts off", "AP3", "allow", false, nil, "Disabled Ban", "02:00:00:00:00:10, 02:00:00:00:00:11"},
		{"allow with force", "AP3", "allow", true, nil, "Disabled Allow", ""},
		{"allow with all listed", "AP3", "allow", false, addClients, "Disabled Allow", ""},
		{"unknown mode", "AP3", "on", false, nil, "Disabled Ban", "off, block or allow"},
		{"unknown network", "AP9", "off", false, nil, "Disabled Ban", "no WiFi AP9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			if tt.prepare != nil {
				tt.prepare(router)
			}
			err := login(t, cfg).SetWiFiAccessMode(context.Background(), tt.id, tt.mode, tt.force)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if got := modesOf(router); got != tt.modes {
				t.Errorf("modes are %s, want %s", got, tt.modes)
			}
		})
	}
}

func TestWiFiAccessRules(t *testing.T) {
	router, cfg := newFakeRouter(t)
	c, ctx := login(t, cfg), context.Background()
	added, err := c.AddWiFiAccessRule(ctx, "ap1", WiFiAccessRule{Name: "tablet", MAC: "02-00-00-00-00-AA"})
	if err != nil || added != (WiFiAccessRule{ID: "ACL2", Name: "tablet", MAC: "02:00:00:00:00:aa"}) {
		t.Fatalf("got %+v, %v", added, err)
	}
	if got := router.AccessRules[1]["Interface"]; got != "DEV.WIFI.AP1" {
		t.Errorf("rule is for %s", got)
	}
	for _, tt := range []struct{ id, name, mac, want string }{
		{"AP1", "again", "02:00:00:00:00:AA", "already has a rule"},
		{"AP9", "x", "02:00:00:00:00:bb", "no WiFi AP9"},
		{"AP1", "", "02:00:00:00:00:bb", "1 to 30"},
		{"AP1", "x", "everyone", "MAC must be"},
	} {
		if _, err := c.AddWiFiAccessRule(ctx, tt.id, WiFiAccessRule{Name: tt.name, MAC: tt.mac}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%+v: got %v", tt, err)
		}
	}
	// The same device can have a rule for another network.
	if _, err := c.AddWiFiAccessRule(ctx, "AP3", WiFiAccessRule{Name: "tablet", MAC: "02:00:00:00:00:aa"}); err != nil {
		t.Error(err)
	}
	if removed, err := c.RemoveWiFiAccessRule(ctx, "acl2"); err != nil || removed != added {
		t.Errorf("removed %+v, %v", removed, err)
	}
	if _, err := c.RemoveWiFiAccessRule(ctx, "ACL2"); err == nil || !strings.Contains(err.Error(), "no WiFi access rule") {
		t.Errorf("removed twice: %v", err)
	}

	router.AccessModes[1]["ACLPolicy"] = "Allow"
	if _, err := c.RemoveWiFiAccessRule(ctx, "ACL1"); err != nil {
		t.Error(err)
	}
	if _, err := c.RemoveWiFiAccessRule(ctx, "ACL3"); err == nil || !strings.Contains(err.Error(), "last device") {
		t.Errorf("removed the last allowed device: %v", err)
	}
	if len(router.AccessRules) != 1 {
		t.Errorf("rules are %v", router.AccessRules)
	}
}
