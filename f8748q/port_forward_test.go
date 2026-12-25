package f8748q

import (
	"context"
	"maps"
	"strings"
	"testing"
)

var newRule = PortForward{Name: "ssh & more", Enabled: true, Protocol: "tcp+udp", ExternalFirst: 2200, ExternalLast: 2201,
	Target: "192.0.2.40", InternalFirst: 22, InternalLast: 23}

func TestAddPortForward(t *testing.T) {
	router, cfg := newFakeRouter(t)
	// The same rule twice: each must be returned with its own ID.
	for _, id := range []string{"PtMapping3", "PtMapping4"} {
		got, err := login(t, cfg).AddPortForward(context.Background(), newRule)
		want := newRule
		want.ID = id
		if err != nil || got != want {
			t.Errorf("got %+v, %v", got, err)
		}
	}
	want := map[string]string{"_InstID": "DEV.NAT.PtMapping3", "Alias": "ssh & more", "Enable": "1", "Protocol": "BOTH",
		"ExternalPort": "2200", "ExternalPortEndRange": "2201", "InternalClient": "192.0.2.40", "InternalPort": "22", "InternalPortEndRange": "23",
		"RemoteHost": "0.0.0.0", "RemoteHostEndRange": "0.0.0.0", "AllInterface": "1", "Interface": "", "Description": ""}
	if !maps.Equal(router.PortForwards[2], want) {
		t.Errorf("router has %v", router.PortForwards[2])
	}
	if form := router.Writes[0]; form.Get("_InstID") != "-1" || form.Has("Interface") {
		t.Errorf("sent %v", form)
	}
}

func TestUpdatePortForward(t *testing.T) {
	tests := []struct {
		name    string
		update  PortForwardUpdate
		changed map[string]string // everything else must stay the same
		fields  int               // sent, with the action and token
	}{
		{"rename", PortForwardUpdate{Name: ptr("Jogo é & 1+1")}, map[string]string{"Alias": "Jogo é & 1+1"}, 16},
		{"on", PortForwardUpdate{Enabled: ptr(true)}, map[string]string{"Enable": "1"}, 4},
		{"on and rename", PortForwardUpdate{Enabled: ptr(true), Name: ptr("x")}, map[string]string{"Enable": "1", "Alias": "x"}, 16},
		{"already off", PortForwardUpdate{Enabled: ptr(false)}, nil, 0},
		{"protocol", PortForwardUpdate{Protocol: ptr("udp")}, map[string]string{"Protocol": "UDP"}, 16},
		{"external", PortForwardUpdate{External: &PortRange{1, 65535}}, map[string]string{"ExternalPort": "1", "ExternalPortEndRange": "65535"}, 16},
		{"internal", PortForwardUpdate{Internal: &PortRange{5, 5}}, map[string]string{"InternalPort": "5", "InternalPortEndRange": "5"}, 16},
		{"target", PortForwardUpdate{Target: ptr("192.0.2.99")}, map[string]string{"InternalClient": "192.0.2.99"}, 16},
		{"anywhere", PortForwardUpdate{Source: &AddressRange{}}, map[string]string{"RemoteHost": "0.0.0.0", "RemoteHostEndRange": "0.0.0.0"}, 16},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			other, want := maps.Clone(router.PortForwards[0]), maps.Clone(router.PortForwards[1])
			maps.Copy(want, tt.changed)
			got, err := login(t, cfg).UpdatePortForward(context.Background(), "ptmapping2", tt.update)
			if err != nil || got.ID != "PtMapping2" || got.Name != want["Alias"] {
				t.Errorf("got %+v, %v", got, err)
			}
			if !maps.Equal(router.PortForwards[1], want) || !maps.Equal(router.PortForwards[0], other) {
				t.Errorf("router has %v", router.PortForwards)
			}
			if tt.fields == 0 {
				if len(router.Writes) != 0 {
					t.Error("wrote without a change")
				}
			} else if len(router.Writes) != 1 || len(router.Writes[0]) != tt.fields {
				t.Errorf("sent %v", router.Writes)
			}
		})
	}
}

// The page allows a MAC address as target. Other changes must keep it.
func TestUpdateKeepsMACTarget(t *testing.T) {
	router, cfg := newFakeRouter(t)
	router.PortForwards[0]["InternalClient"] = "00:00:5e:00:53:30"
	_, err := login(t, cfg).UpdatePortForward(context.Background(), "PtMapping1", PortForwardUpdate{Name: ptr("x")})
	if err != nil || router.PortForwards[0]["InternalClient"] != "00:00:5e:00:53:30" {
		t.Errorf("router has %v, err %v", router.PortForwards[0], err)
	}
}

func TestRemovePortForward(t *testing.T) {
	router, cfg := newFakeRouter(t)
	got, err := login(t, cfg).RemovePortForward(context.Background(), "PtMapping1")
	if err != nil || got.ID != "PtMapping1" || got.Name != "web" {
		t.Errorf("got %+v, %v", got, err)
	}
	if len(router.PortForwards) != 1 || router.PortForwards[0]["Alias"] != "game" {
		t.Errorf("router has %v", router.PortForwards)
	}
	if form := router.Writes[0]; len(router.Writes) != 1 || form.Get("IF_ACTION") != "Delete" || form.Get("_InstID") != "DEV.NAT.PtMapping1" {
		t.Errorf("sent %v", router.Writes)
	}
}

// Seen on a real router: removing a rule leaves a gap in the IDs, but the
// highest ID is used again.
func TestPortForwardIDsAreStable(t *testing.T) {
	_, cfg := newFakeRouter(t)
	c := login(t, cfg)
	if _, err := c.RemovePortForward(context.Background(), "PtMapping1"); err != nil {
		t.Fatal(err)
	}
	if got, err := c.AddPortForward(context.Background(), newRule); err != nil || got.ID != "PtMapping3" {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := c.RemovePortForward(context.Background(), "PtMapping3"); err != nil {
		t.Fatal(err)
	}
	if got, err := c.AddPortForward(context.Background(), newRule); err != nil || got.ID != "PtMapping3" {
		t.Errorf("got %+v, %v", got, err)
	}
	if rules, err := c.ListPortForwards(context.Background()); err != nil || len(rules) != 2 || rules[0].ID != "PtMapping2" {
		t.Errorf("got %+v, %v", rules, err)
	}
}

func TestPortForwardValidation(t *testing.T) {
	tests := []struct {
		name   string
		update PortForwardUpdate
		want   string // empty if valid
	}{
		{"nothing", PortForwardUpdate{}, "nothing to change"},
		{"empty name", PortForwardUpdate{Name: ptr("")}, "1 to 64"},
		{"longest name", PortForwardUpdate{Name: ptr(strings.Repeat("é", 64))}, ""},
		{"long name", PortForwardUpdate{Name: ptr(strings.Repeat("x", 65))}, "1 to 64"},
		{"control character", PortForwardUpdate{Name: ptr("a\nb")}, "printable"},
		{"protocol", PortForwardUpdate{Protocol: ptr("icmp")}, "tcp, udp"},
		{"port 0", PortForwardUpdate{External: &PortRange{0, 5}}, "external ports"},
		{"port 65536", PortForwardUpdate{External: &PortRange{5, 65536}}, "external ports"},
		{"reversed ports", PortForwardUpdate{Internal: &PortRange{6, 5}}, "internal ports"},
		{"host name", PortForwardUpdate{Target: ptr("nas")}, "target"},
		{"IPv6", PortForwardUpdate{Target: ptr("2001:db8::1")}, "target"},
		{"no target", PortForwardUpdate{Target: ptr("0.0.0.0")}, "target"},
		{"half a source", PortForwardUpdate{Source: &AddressRange{First: "192.0.2.1"}}, "source"},
		{"reversed source", PortForwardUpdate{Source: &AddressRange{"192.0.2.10", "192.0.2.9"}}, "source"},
		{"source range", PortForwardUpdate{Source: &AddressRange{"192.0.2.9", "192.0.2.10"}}, ""},
	}
	for _, tt := range tests {
		err := tt.update.Validate()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: got %v, want %q", tt.name, err, tt.want)
		}
	}
	if err := (PortForward{}).Validate(); err == nil {
		t.Error("an empty rule is valid")
	}
}

func TestPortForwardErrors(t *testing.T) {
	ctx := context.Background()
	actions := map[string]func(*Client, string) error{
		"set": func(c *Client, id string) error {
			_, err := c.UpdatePortForward(ctx, id, PortForwardUpdate{Name: ptr("x")})
			return err
		},
		"remove": func(c *Client, id string) error {
			_, err := c.RemovePortForward(ctx, id)
			return err
		},
		"add": func(c *Client, _ string) error {
			_, err := c.AddPortForward(ctx, newRule)
			return err
		},
	}
	for name, action := range actions {
		t.Run(name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			c := login(t, cfg)
			if name != "add" {
				for id, want := range map[string]string{"PtMapping9": "no port forwarding rule PtMapping9", "web": "invalid port forwarding ID"} {
					if err := action(c, id); err == nil || !strings.Contains(err.Error(), want) {
						t.Errorf("%s: got %v", id, err)
					}
				}
			}
			if len(router.Writes) != 0 {
				t.Error("wrote to the router")
			}
			router.IgnoreWrites = true
			if err := action(c, "PtMapping1"); err == nil || !strings.Contains(err.Error(), "did not apply") {
				t.Errorf("ignored: got %v", err)
			}
			if len(router.Writes) != 1 {
				t.Errorf("sent the change %d times", len(router.Writes))
			}
		})
	}
}

func TestConfirmNoticesOtherRules(t *testing.T) {
	_, cfg := newFakeRouter(t)
	c := login(t, cfg)
	rules, err := c.ListPortForwards(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The router has both rules, but neither the first nor none was expected.
	_, err = confirmList(context.Background(), c, "x", c.ListPortForwards, nil, rules[:1])
	if err == nil || !strings.Contains(err.Error(), "not as expected") {
		t.Errorf("got %v", err)
	}
	// Rules that were only numbered again are fine.
	rules[0].ID, rules[1].ID = "PtMapping8", "PtMapping9"
	if _, err := confirmList(context.Background(), c, "x", c.ListPortForwards, nil, rules); err != nil {
		t.Error(err)
	}
}
