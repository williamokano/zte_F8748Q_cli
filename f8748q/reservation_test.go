package f8748q

import (
	"context"
	"maps"
	"strings"
	"testing"
)

var newReservation = Reservation{Name: "printer &1", MAC: "02-00-00-00-00-AA", IP: "192.0.2.40"}

func TestAddReservation(t *testing.T) {
	router, cfg := newFakeRouter(t)
	got, err := login(t, cfg).AddReservation(context.Background(), newReservation)
	if want := (Reservation{"Bd2", "printer &1", "02:00:00:00:00:aa", "192.0.2.40"}); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	want := map[string]string{"_InstID": "DEV.V4DP.Sr.Pl1.Bd2", "Name": "printer &1", "MACAddr": "02:00:00:00:00:aa", "IPAddr": "192.0.2.40"}
	if len(router.Reservations) != 2 || !maps.Equal(router.Reservations[1], want) {
		t.Errorf("router has %v", router.Reservations)
	}
	if form := router.Writes[0]; len(router.Writes) != 1 || form.Get("_InstID") != "-1" || len(form) != 6 {
		t.Errorf("sent %v", router.Writes)
	}
}

func TestUpdateReservation(t *testing.T) {
	tests := []struct {
		name    string
		update  ReservationUpdate
		changed map[string]string // everything else must stay the same
	}{
		{"rename", ReservationUpdate{Name: ptr("new")}, map[string]string{"Name": "new"}},
		{"MAC", ReservationUpdate{MAC: ptr("02:00:00:00:00:AA")}, map[string]string{"MACAddr": "02:00:00:00:00:aa"}},
		{"IP", ReservationUpdate{IP: ptr("192.0.2.40")}, map[string]string{"IPAddr": "192.0.2.40"}},
		{"same", ReservationUpdate{Name: ptr("nas"), MAC: ptr("00-00-5E-00-53-30")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			want := maps.Clone(router.Reservations[0])
			maps.Copy(want, tt.changed)
			got, err := login(t, cfg).UpdateReservation(context.Background(), "bd1", tt.update)
			if err != nil || got.ID != "Bd1" || got.Name != want["Name"] {
				t.Errorf("got %+v, %v", got, err)
			}
			if !maps.Equal(router.Reservations[0], want) {
				t.Errorf("router has %v", router.Reservations)
			}
			if wrote := len(router.Writes) != 0; wrote != (tt.changed != nil) {
				t.Errorf("sent %v", router.Writes)
			}
		})
	}
}

// A reservation made elsewhere may break our rules. Renaming it must still work.
func TestRenameUnusualReservation(t *testing.T) {
	router, cfg := newFakeRouter(t)
	router.Reservations[0]["IPAddr"] = "203.0.113.9"
	router.Reservations[0]["MACAddr"] = "00:00:5E:00:53:30"
	_, err := login(t, cfg).UpdateReservation(context.Background(), "Bd1", ReservationUpdate{Name: ptr("x")})
	if err != nil || router.Reservations[0]["Name"] != "x" || router.Reservations[0]["MACAddr"] != "00:00:5E:00:53:30" {
		t.Errorf("router has %v, err %v", router.Reservations, err)
	}
}

func TestRemoveReservation(t *testing.T) {
	router, cfg := newFakeRouter(t)
	got, err := login(t, cfg).RemoveReservation(context.Background(), "Bd1")
	if err != nil || got.Name != "nas" || len(router.Reservations) != 0 {
		t.Errorf("got %+v, %v, router has %v", got, err, router.Reservations)
	}
	if form := router.Writes[0]; form.Get("IF_ACTION") != "Delete" || form.Get("_InstID") != "DEV.V4DP.Sr.Pl1.Bd1" || form.Get("Name") != "nas" {
		t.Errorf("sent %v", form)
	}
}

func TestReservationValidation(t *testing.T) {
	tests := []struct {
		name   string
		update ReservationUpdate
		want   string // empty if valid
	}{
		{"nothing", ReservationUpdate{}, "nothing to change"},
		{"empty name", ReservationUpdate{Name: ptr("")}, "1 to 30"},
		{"longest name", ReservationUpdate{Name: ptr(strings.Repeat("x", 30))}, ""},
		{"long name", ReservationUpdate{Name: ptr(strings.Repeat("x", 31))}, "1 to 30"},
		{"longest accents", ReservationUpdate{Name: ptr(strings.Repeat("é", 15))}, ""},
		{"long accents", ReservationUpdate{Name: ptr(strings.Repeat("é", 16))}, "1 to 30"},
		{"control character", ReservationUpdate{Name: ptr("a\nb")}, "printable"},
		{"no MAC", ReservationUpdate{MAC: ptr("printer")}, "MAC must"},
		{"long MAC", ReservationUpdate{MAC: ptr("00:00:5e:00:53:30:00:01")}, "MAC must"},
		{"multicast", ReservationUpdate{MAC: ptr("01:00:5e:00:53:30")}, "MAC must"},
		{"broadcast", ReservationUpdate{MAC: ptr("ff:ff:ff:ff:ff:ff")}, "MAC must"},
		{"zeros", ReservationUpdate{MAC: ptr("00:00:00:00:00:00")}, "MAC must"},
		{"IPv6", ReservationUpdate{IP: ptr("2001:db8::1")}, "IP must"},
		{"host name", ReservationUpdate{IP: ptr("nas")}, "IP must"},
	}
	for _, tt := range tests {
		err := tt.update.Validate()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: got %v, want %q", tt.name, err, tt.want)
		}
	}
	if err := (Reservation{}).Validate(); err == nil {
		t.Error("an empty reservation is valid")
	}
}

func TestReservationConflicts(t *testing.T) {
	router, cfg := newFakeRouter(t)
	router.Reservations = append(router.Reservations,
		map[string]string{"_InstID": "DEV.V4DP.Sr.Pl1.Bd2", "Name": "tv", "MACAddr": "00:00:5E:00:53:31", "IPAddr": "192.0.2.31"})
	c := login(t, cfg)
	for _, tt := range []struct{ mac, ip, want string }{
		{"02:00:00:00:00:aa", "203.0.113.9", "not in the local network 192.0.2.0/24"},
		{"02:00:00:00:00:aa", "192.0.2.1", "router's own"},
		{"02:00:00:00:00:aa", "192.0.2.0", "network itself"},
		{"02:00:00:00:00:aa", "192.0.2.255", "broadcast"},
		{"02:00:00:00:00:aa", "192.0.2.31", "already reserved by Bd2"},
		{"00:00:5e:00:53:31", "192.0.2.40", "already has a reservation: Bd2"},
	} {
		_, addErr := c.AddReservation(context.Background(), Reservation{Name: "x", MAC: tt.mac, IP: tt.ip})
		_, setErr := c.UpdateReservation(context.Background(), "Bd1", ReservationUpdate{MAC: &tt.mac, IP: &tt.ip})
		for _, err := range []error{addErr, setErr} {
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s %s: got %v, want %q", tt.mac, tt.ip, err, tt.want)
			}
		}
	}
	router.Empty = true // no DHCP settings, so the network is unknown
	if _, err := c.AddReservation(context.Background(), newReservation); err == nil {
		t.Error("added without knowing the network")
	}
	if len(router.Writes) != 0 {
		t.Errorf("sent %v", router.Writes)
	}
}

func TestReservationErrors(t *testing.T) {
	ctx := context.Background()
	for name, action := range map[string]func(*Client, string) error{
		"set": func(c *Client, id string) error {
			_, err := c.UpdateReservation(ctx, id, ReservationUpdate{Name: ptr("x")})
			return err
		},
		"remove": func(c *Client, id string) error {
			_, err := c.RemoveReservation(ctx, id)
			return err
		},
		"add": func(c *Client, _ string) error {
			_, err := c.AddReservation(ctx, newReservation)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			c := login(t, cfg)
			if name != "add" {
				for id, want := range map[string]string{"Bd9": "no reservation Bd9", "nas": "invalid reservation ID", "Bd0": "invalid reservation ID"} {
					if err := action(c, id); err == nil || !strings.Contains(err.Error(), want) {
						t.Errorf("%s: got %v", id, err)
					}
				}
			}
			router.IgnoreWrites = true
			if err := action(c, "Bd1"); err == nil || !strings.Contains(err.Error(), "did not apply") {
				t.Errorf("ignored: got %v", err)
			}
			if len(router.Writes) != 1 {
				t.Errorf("sent the change %d times", len(router.Writes))
			}
		})
	}
}
