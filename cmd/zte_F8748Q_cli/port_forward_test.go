package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

func TestPortForwardChanges(t *testing.T) {
	router, host := fakerouter.New(t)
	setup(t, map[string]string{"ZTE_HOST": host, "ZTE_USERNAME": fakerouter.Username, "ZTE_PASSWORD": fakerouter.Password}, "")
	tests := []struct {
		args []string
		out  string
		row  string // expected in the list, with single spaces
	}{
		{[]string{"add", "--name", "my ssh", "--external-port", "2222", "--target", "192.0.2.40"},
			"PtMapping3 (my ssh) added", "PtMapping3 my ssh on tcp 2222 192.0.2.40 2222 anywhere"},
		{[]string{"add", "--name", "all", "--external-port", "10-20", "--target", "192.0.2.41", "--internal-port", "30-40",
			"--protocol", "udp", "--source", "203.0.113.1-203.0.113.2", "--enabled=false"},
			"PtMapping4 (all) added", "PtMapping4 all off udp 10-20 192.0.2.41 30-40 203.0.113.1-203.0.113.2"},
		{[]string{"set", "ptmapping1", "--name", "new name"},
			"PtMapping1 (new name) updated", "PtMapping1 new name on tcp 8443 192.0.2.30 443 anywhere"},
		{[]string{"set", "PtMapping4", "--source", "anywhere", "--enabled", "--protocol", "tcp+udp", "--external-port", "11",
			"--internal-port", "31", "--target", "192.0.2.42"},
			"PtMapping4 (all) updated", "PtMapping4 all on tcp+udp 11 192.0.2.42 31 anywhere"},
		{[]string{"set", "PtMapping4", "--source", "203.0.113.7"},
			"PtMapping4 (all) updated", "PtMapping4 all on tcp+udp 11 192.0.2.42 31 203.0.113.7"},
		{[]string{"remove", "PtMapping3"}, "PtMapping3 (my ssh) removed", ""},
	}
	run := func(args ...string) string {
		var out, logs bytes.Buffer
		a := &app{in: strings.NewReader(""), out: &out, errOut: &logs, connect: connectRouter}
		if err := a.run(context.Background(), append([]string{"port-forward"}, args...)); err != nil {
			t.Errorf("%v: %v", args, err)
		}
		return out.String()
	}
	for _, tt := range tests {
		if out := run(tt.args...); out != tt.out+"\n" {
			t.Errorf("%v: printed %q", tt.args, out)
		}
		if list := strings.Join(strings.Fields(run("list")), " "); !strings.Contains(list, tt.row) {
			t.Errorf("%v: no %q in %q", tt.args, tt.row, list)
		}
	}
	if len(router.PortForwards) != 3 || strings.Contains(run("list"), "my ssh") {
		t.Errorf("router has %v", router.PortForwards)
	}
}

func TestPortForwardMistakesDoNotLogIn(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	for args, want := range map[string]string{
		"add --name x --target 192.0.2.1":                                       "external-port",
		"add --name x --target nas --external-port 1":                           "target must be",
		"add --name x --target 192.0.2.1 --external-port 1 --protocol icmp":     "protocol must be",
		"add --name x --target 192.0.2.1 --external-port 70000":                 "--external-port: expected",
		"add --name x --target 192.0.2.1 --external-port 5-":                    "--external-port: expected",
		"add --name x --target 192.0.2.1 --external-port 5 --internal-port 9-8": "lowest first",
		"set PtMapping1":                    "nothing to change",
		"set web --name x":                  "invalid port forwarding ID",
		"set PtMapping1 --enabled false":    "too many arguments",
		"set PtMapping1 --source=":          "--source: expected",
		"set PtMapping1 --source localhost": "source must be",
		"remove":                            "missing argument",
		"remove 1":                          "invalid port forwarding ID",
	} {
		r := runCLI(t, "", nil, append([]string{"port-forward"}, strings.Fields(args)...)...)
		if r.err == nil || !strings.Contains(r.err.Error(), want) || r.logins != 0 {
			t.Errorf("%s: got %v and %d logins, want %q", args, r.err, r.logins, want)
		}
	}
}
