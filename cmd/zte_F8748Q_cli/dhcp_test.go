package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

// runOnFake runs a command that must succeed on the fake router.
func runOnFake(t *testing.T, args ...string) string {
	t.Helper()
	var out, logs bytes.Buffer
	a := &app{in: strings.NewReader(""), out: &out, errOut: &logs, connect: connectRouter}
	if err := a.run(context.Background(), args); err != nil {
		t.Errorf("%v: %v", args, err)
	}
	return out.String()
}

func TestReservationChanges(t *testing.T) {
	router, host := fakerouter.New(t)
	setup(t, map[string]string{"ZTE_HOST": host, "ZTE_USERNAME": fakerouter.Username, "ZTE_PASSWORD": fakerouter.Password}, "")
	for _, tt := range []struct{ args, out, row string }{
		{"add --name printer --mac 02:00:00:00:00:AA --ip 192.0.2.40", "Bd2 (printer) added", "Bd2 printer 02:00:00:00:00:aa 192.0.2.40"},
		{"set bd2 --name tv --mac 02:00:00:00:00:ab --ip 192.0.2.41", "Bd2 (tv) updated", "Bd2 tv 02:00:00:00:00:ab 192.0.2.41"},
		{"set Bd2 --name tv2", "Bd2 (tv2) updated", "Bd2 tv2 02:00:00:00:00:ab 192.0.2.41"},
		{"remove Bd1", "Bd1 (nas) removed", "Bd2 tv2"},
	} {
		if out := runOnFake(t, strings.Fields("dhcp reservation "+tt.args)...); out != tt.out+"\n" {
			t.Errorf("%s: printed %q", tt.args, out)
		}
		if list := strings.Join(strings.Fields(runOnFake(t, "dhcp", "reservation", "list")), " "); !strings.Contains(list, tt.row) {
			t.Errorf("%s: no %q in %q", tt.args, tt.row, list)
		}
	}
	if len(router.Reservations) != 1 {
		t.Errorf("router has %v", router.Reservations)
	}
}

func TestReservationMistakesDoNotLogIn(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	for args, want := range map[string]string{
		"add --name x --ip 192.0.2.1":                                                       "mac",
		"add --name x --ip 192.0.2.1 --mac x":                                               "MAC must be",
		"add --name x --ip nas --mac 02:00:00:00:00:aa":                                     "IP must be",
		"add --name 1234567890123456789012345678901 --ip 192.0.2.1 --mac 02:00:00:00:00:aa": "name must be",
		"set Bd1":          "nothing to change",
		"set nas --name x": "invalid reservation ID",
		"remove":           "missing argument",
		"remove 1":         "invalid reservation ID",
	} {
		r := runCLI(t, "", nil, append([]string{"dhcp", "reservation"}, strings.Fields(args)...)...)
		if r.err == nil || !strings.Contains(r.err.Error(), want) || r.logins != 0 {
			t.Errorf("%s: got %v and %d logins, want %q", args, r.err, r.logins, want)
		}
	}
}
