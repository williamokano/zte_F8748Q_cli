package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
	"github.com/williamokano/zte_F8748Q_cli/internal/dial"
	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

func TestMain(m *testing.M) {
	dial.LoopbackOnly()
	os.Exit(m.Run())
}

type stubRouter struct {
	routerClient // commands without a method below are tested on the fake router

	cfg    f8748q.Config
	logins int
	id     string
	update f8748q.WiFiUpdate

	loginErr, closeErr error
}

func (s *stubRouter) Device(context.Context) (f8748q.Device, error) {
	return f8748q.Device{Model: "F8748Q", Hardware: "V2.0", Firmware: "V2.0.10P1N6B"}, nil
}

func (s *stubRouter) ListWiFi(context.Context) ([]f8748q.WiFi, error) {
	return []f8748q.WiFi{{ID: "AP3", SSID: "Guest", Enabled: true}}, nil
}
func (s *stubRouter) ListWiFiClients(context.Context) ([]f8748q.WiFiClient, error) {
	return []f8748q.WiFiClient{{Name: "evil\x1b[2J\tname", Online: true, Signal: -50, RxRate: 780000, TxRate: 6000, Connected: 183900}}, nil
}
func (s *stubRouter) ListAllWiFiClients(context.Context) ([]f8748q.WiFiClient, error) {
	hour, never := int64(3600), int64(-1)
	return []f8748q.WiFiClient{
		{Name: "tv", WiFiID: "AP5", SSID: "Home", Band: "5GHz", Online: true, Signal: -50, Connected: 60, Lease: &never},
		{Name: "old", WiFiID: "AP5", SSID: "Home", Band: "5GHz", PrivateMAC: true, Lease: &hour},
		{Name: "older", WiFiID: "AP1", SSID: "Home", Band: "2.4GHz", PrivateMAC: true, Lease: &hour},
	}, nil
}
func (s *stubRouter) UpdateWiFi(_ context.Context, id string, u f8748q.WiFiUpdate) error {
	s.id, s.update = id, u
	return nil
}
func (s *stubRouter) Close() error { return s.closeErr }

type result struct {
	stubRouter
	out, errOut string
	prompts     int
	err         error
}

// runCLI runs a command. Without answers, there is no terminal to ask on.
func runCLI(t *testing.T, stdin string, answers []string, args ...string) *result {
	t.Helper()
	return runCLIWith(stubRouter{}, stdin, answers, args...)
}

func runCLIWith(router stubRouter, stdin string, answers []string, args ...string) *result {
	r := &result{stubRouter: router}
	var out, errOut bytes.Buffer
	a := &app{in: strings.NewReader(stdin), out: &out, errOut: &errOut,
		prompt: func(context.Context, string) (string, error) {
			if r.prompts >= len(answers) {
				return "", errNoTerminal
			}
			r.prompts++
			return answers[r.prompts-1], nil
		},
		connect: func(_ context.Context, cfg f8748q.Config) (routerClient, error) {
			cfg.Logger = nil // keeps cfg comparable with what tests expect
			r.cfg = cfg
			r.logins++
			if r.loginErr != nil {
				return nil, r.loginErr
			}
			return &r.stubRouter, nil
		}}
	r.err = a.run(context.Background(), args)
	r.out, r.errOut = out.String(), errOut.String()
	return r
}

// setup isolates the test from the user's settings and returns the path of
// the default config file.
func setup(t *testing.T, env map[string]string, config string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	for _, name := range []string{"ZTE_HOST", "ZTE_USERNAME", "ZTE_PASSWORD", "ZTE_LOG_LEVEL"} {
		t.Setenv(name, env[name])
	}
	path := filepath.Join(dir, appName, "config.yaml")
	if config != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestLoginSources(t *testing.T) {
	env := map[string]string{"ZTE_HOST": "env-host", "ZTE_USERNAME": "env-user", "ZTE_PASSWORD": "env-pass"}
	const file = "host: file-host\nusername: file-user\npassword: \"0123\"\n"
	tests := []struct {
		name    string
		env     map[string]string
		file    string
		stdin   string
		answers []string
		args    string
		want    f8748q.Config
	}{
		{"environment", env, "", "", nil, "", f8748q.Config{Host: "env-host", Username: "env-user", Password: "env-pass"}},
		{"file", nil, file, "", nil, "", f8748q.Config{Host: "file-host", Username: "file-user", Password: "0123"}},
		{"environment over file", map[string]string{"ZTE_HOST": "env-host"}, file, "", nil, "", f8748q.Config{Host: "env-host", Username: "file-user", Password: "0123"}},
		{"flags over all", env, file, "", nil, "--host h -u u -pp4ss", f8748q.Config{Host: "h", Username: "u", Password: "p4ss"}},
		{"-p=", env, "", "", nil, "-p=x", f8748q.Config{Host: "env-host", Username: "env-user", Password: "x"}},
		{"--password=", env, "", "", nil, "--password=x", f8748q.Config{Host: "env-host", Username: "env-user", Password: "x"}},
		{"-p asks despite environment", env, "", "", []string{"typed"}, "-p", f8748q.Config{Host: "env-host", Username: "env-user", Password: "typed"}},
		{"asks when missing", nil, "", "", []string{"typed"}, "--host h -u u", f8748q.Config{Host: "h", Username: "u", Password: "typed"}},
		{"stdin", env, "", "piped\n", nil, "--password-stdin", f8748q.Config{Host: "env-host", Username: "env-user", Password: "piped"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, tt.env, tt.file)
			// Login flags work both before and after the command.
			for _, args := range [][]string{
				append([]string{"wifi", "list"}, strings.Fields(tt.args)...),
				append(strings.Fields(tt.args), "wifi", "list"),
			} {
				r := runCLI(t, tt.stdin, tt.answers, args...)
				if r.err != nil || r.cfg != tt.want {
					t.Errorf("%v: got %+v, err %v", args, r.cfg, r.err)
				}
			}
		})
	}
}

func TestConfigFile(t *testing.T) {
	path := setup(t, nil, "host: h\nusername: u\npassword: secret\n")
	if r := runCLI(t, "", nil, "wifi", "list"); r.err != nil || r.errOut != "" {
		t.Errorf("private file: err %v, output %q", r.err, r.errOut)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := runCLI(t, "", nil, "wifi", "list"); r.err != nil || !strings.Contains(r.errOut, "chmod 600") {
		t.Errorf("readable file: err %v, output %q", r.err, r.errOut)
	}
	if r := runCLI(t, "", nil, "--config", path+".missing", "wifi", "list"); r.err == nil {
		t.Error("missing --config file was ignored")
	}
}

func TestWiFiSet(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "router-pass"}, "")
	tests := []struct {
		name     string
		stdin    string
		answers  []string
		args     []string
		enabled  string
		ssid     string
		password string
	}{
		{"value", "", nil, []string{"--wifi-password=with space"}, "", "", "with space"},
		{"stdin", "piped pass\n", nil, []string{"--wifi-password-stdin"}, "", "", "piped pass"},
		{"asked twice", "", []string{"typed pass", "typed pass"}, []string{"--wifi-password"}, "", "", "typed pass"},
		{"others", "", nil, []string{"--ssid", "-pub", "--enabled=false"}, "false", "-pub", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := runCLI(t, tt.stdin, tt.answers, append([]string{"wifi", "set", "ap3"}, tt.args...)...)
			if r.err != nil {
				t.Fatal(r.err)
			}
			var enabled, ssid, password string
			if r.update.Enabled != nil {
				enabled = map[bool]string{true: "true", false: "false"}[*r.update.Enabled]
			}
			if r.update.SSID != nil {
				ssid = *r.update.SSID
			}
			if r.update.Password != nil {
				password = *r.update.Password
			}
			if r.id != "AP3" || enabled != tt.enabled || ssid != tt.ssid || password != tt.password || r.cfg.Password != "router-pass" {
				t.Errorf("id %q enabled %q ssid %q password %q login %+v", r.id, enabled, ssid, password, r.cfg)
			}
		})
	}
}

func TestWiFiListWarnsAboutLocks(t *testing.T) {
	router, host := fakerouter.New(t)
	setup(t, map[string]string{"ZTE_HOST": host, "ZTE_USERNAME": fakerouter.Username, "ZTE_PASSWORD": fakerouter.Password}, "")
	for _, steering := range []bool{true, false} {
		router.BandSteering = steering
		var out, logs bytes.Buffer
		a := &app{in: strings.NewReader(""), out: &out, errOut: &logs, connect: connectRouter}
		if err := a.run(context.Background(), []string{"wifi", "list"}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "no (band steering)") != steering || strings.Contains(logs.String(), "ids=AP5,AP9") != steering {
			t.Errorf("steering %v: output %q, logs %q", steering, out.String(), logs.String())
		}
	}
}

func TestWiFiSetOptions(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	r := runCLI(t, "", nil, "wifi", "set", "AP3", "--hidden", "--isolated=false", "--max-clients", "10", "--security", "wpa2+wpa3")
	if r.err != nil {
		t.Fatal(r.err)
	}
	u := r.update
	if u.Hidden == nil || !*u.Hidden || u.Isolated == nil || *u.Isolated || u.MaxClients == nil || *u.MaxClients != 10 ||
		u.Security == nil || *u.Security != "wpa2+wpa3" || u.Enabled != nil || u.SSID != nil || u.Password != nil {
		t.Errorf("got %+v", u)
	}
}

func TestMistakesDoNotLogIn(t *testing.T) {
	full := map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}
	tests := []struct {
		name    string
		env     map[string]string
		file    string
		answers []string
		args    string
		want    string
	}{
		{"nothing set", nil, "", nil, "wifi list", "host and username not set"},
		{"no terminal", map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u"}, "", nil, "wifi list", "without a terminal"},
		{"numeric password", nil, "host: h\nusername: u\npassword: 0123\n", nil, "wifi list", "quotes"},
		{"-p with a space", full, "", nil, "wifi list -p hunter2", "too many arguments"},
		{"two password sources", full, "", nil, "wifi list -px --password-stdin", "password-stdin"},
		{"stdin twice", full, "", nil, "wifi set AP3 --password-stdin --wifi-password-stdin", "only one password"},
		{"different entries", full, "", []string{"password1", "password2"}, "wifi set AP3 --wifi-password", "differ"},
		{"short WiFi password", full, "", nil, "wifi set AP3 --wifi-password=short", "8 to 63"},
		{"bad ID", full, "", nil, "wifi on Guest", "invalid WiFi ID"},
		{"too many clients", full, "", nil, "wifi set AP3 --max-clients 33", "1 to 32"},
		{"no clients", full, "", nil, "wifi set AP3 --max-clients 0", "1 to 32"},
		{"open network", full, "", nil, "wifi set AP3 --security none", "one of wpa2"},
		{"bad channel", full, "", nil, "wifi radio set RD1 --channel 0", "number or auto"},
		{"bad power", full, "", nil, "wifi radio set RD1 --power 50", "power must be"},
		{"network instead of radio", full, "", nil, "wifi radio off AP1", "invalid radio ID"},
		{"bad access mode", full, "", nil, "wifi access set AP3 --mode on", "off, block or allow"},
		{"bad MAC", full, "", nil, "wifi access add AP3 --name x --mac 1", "MAC must be"},
		{"no change", full, "", nil, "wifi set AP3", "nothing to change"},
		{"bad log level", full, "", nil, "wifi list --log-level loud", "invalid log level"},
		{"unknown domain", full, "", nil, "foo", "unknown command"},
		{"unknown wifi command", full, "", nil, "wifi foo", "unknown command"},
		{"unknown auth command", full, "", nil, "auth foo", "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, tt.env, tt.file)
			r := runCLI(t, "", tt.answers, strings.Fields(tt.args)...)
			if r.err == nil || !strings.Contains(r.err.Error(), tt.want) {
				t.Errorf("got %v, want %q", r.err, tt.want)
			}
			if r.logins != 0 {
				t.Error("logged in")
			}
			if r.err != nil && strings.Contains(r.err.Error()+r.errOut, "hunter2") {
				t.Error("error shows the password")
			}
		})
	}
}

func TestWiFiClientList(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	r := runCLI(t, "", nil, "wifi", "client", "list")
	if r.err != nil || strings.Contains(r.out, "\x1b") || !strings.Contains(r.out, "evil[2Jname  -") {
		t.Errorf("err %v, out %q", r.err, r.out)
	}
	for _, want := range []string{"-50 dBm", "780/6", "2d3h", "1 connected\n"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("no %q in %q", want, r.out)
		}
	}
}

func TestWiFiClientListAll(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	r := runCLI(t, "", nil, "wifi", "client", "list", "--all")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"never", "private", "1h0m", "1 connected, 2 not connected\n"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("no %q in %q", want, r.out)
		}
	}
	if strings.Contains(r.out, "0 dBm\n") || strings.Contains(r.out, " 0 dBm") {
		t.Errorf("signal shown for a device that is gone: %q", r.out)
	}
}

func TestWiFiClientCount(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	r := runCLI(t, "", nil, "wifi", "client", "count")
	if r.err != nil || strings.Join(strings.Fields(r.out), " ") != "ID SSID BAND CONNECTED NOT CONNECTED AP1 Home 2.4GHz 0 1 AP5 Home 5GHz 1 1 TOTAL - - 1 2" {
		t.Errorf("err %v, out %q", r.err, r.out)
	}
	r = runCLI(t, "", nil, "wifi", "client", "count", "--json")
	if r.err != nil || !strings.Contains(r.out, `"connected": 1,`) || !strings.Contains(r.out, `"not_connected": 2,`) {
		t.Errorf("err %v, out %q", r.err, r.out)
	}
}

func TestAuthCheck(t *testing.T) {
	setup(t, map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p"}, "")
	if r := runCLI(t, "", nil, "auth", "check"); r.err != nil || r.out != "login OK\n" || r.errOut != "" || r.logins != 1 {
		t.Errorf("good login: err %v, out %q, logs %q", r.err, r.out, r.errOut)
	}
	r := runCLIWith(stubRouter{loginErr: errors.New("wrong password")}, "", nil, "auth", "check")
	if r.err == nil || r.out != "" || !strings.Contains(r.errOut, "level=ERROR") || !strings.Contains(r.errOut, "wrong password") {
		t.Errorf("bad login: err %v, out %q, logs %q", r.err, r.out, r.errOut)
	}
	r = runCLIWith(stubRouter{closeErr: errors.New("gone")}, "", nil, "auth", "check")
	if r.err != nil || r.out != "login OK\n" || !strings.Contains(r.errOut, "level=WARN") {
		t.Errorf("failed logout: err %v, out %q, logs %q", r.err, r.out, r.errOut)
	}
}

func TestUntestedRouter(t *testing.T) {
	router, host := fakerouter.New(t)
	setup(t, map[string]string{"ZTE_HOST": host, "ZTE_USERNAME": fakerouter.Username, "ZTE_PASSWORD": fakerouter.Password}, "")
	check := func() string {
		var out, logs bytes.Buffer
		a := &app{in: strings.NewReader(""), out: &out, errOut: &logs, connect: connectRouter}
		if err := a.run(context.Background(), []string{"auth", "check"}); err != nil || out.String() != "login OK\n" {
			t.Errorf("err %v, out %q", err, out.String())
		}
		return logs.String()
	}
	if logs := check(); logs != "" {
		t.Errorf("tested version: logs %q", logs)
	}
	router.Firmware = "V9.9"
	if logs := check(); !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "not tested") || !strings.Contains(logs, "firmware=V9.9") {
		t.Errorf("untested version: logs %q", logs)
	}
	router.Firmware = ""
	if logs := check(); !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "could not read") {
		t.Errorf("unknown version: logs %q", logs)
	}
}

func TestLogLevel(t *testing.T) {
	login := map[string]string{"ZTE_HOST": "h", "ZTE_USERNAME": "u", "ZTE_PASSWORD": "p4ssw0rd"}
	tests := []struct {
		name, env, file, args string
		debug                 bool
	}{
		{"default", "", "", "", false},
		{"flag", "", "", "--log-level debug", true},
		{"environment", "debug", "", "", true},
		{"file", "", "log_level: debug\n", "", true},
		{"flag over environment", "debug", "", "--log-level=info", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, login, tt.file)
			t.Setenv("ZTE_LOG_LEVEL", tt.env)
			r := runCLI(t, "", nil, append([]string{"wifi", "list", "--json"}, strings.Fields(tt.args)...)...)
			if r.err != nil || strings.Contains(r.errOut, "level=DEBUG") != tt.debug {
				t.Errorf("err %v, logs %q", r.err, r.errOut)
			}
			if !json.Valid([]byte(r.out)) || strings.Contains(r.errOut, "p4ssw0rd") {
				t.Errorf("output %q, logs %q", r.out, r.errOut)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	if r := runCLI(t, "", nil, "--version"); r.err != nil || !strings.HasPrefix(r.out, appName+" version ") {
		t.Errorf("err %v, out %q", r.err, r.out)
	}
}

func TestHelpHidesMarker(t *testing.T) {
	for _, args := range []string{"--help", "wifi set --help", "help wifi set"} {
		r := runCLI(t, "", nil, strings.Fields(args)...)
		if r.err != nil || strings.Contains(r.out, promptMarker) || strings.Contains(r.out, `\x00`) || !strings.Contains(r.out, "--password") {
			t.Errorf("%s: err %v\n%q", args, r.err, r.out)
		}
	}
}

// TestEndToEnd runs commands with the real client against the fake router.
func TestEndToEnd(t *testing.T) {
	router, host := fakerouter.New(t)
	setup(t, map[string]string{"ZTE_HOST": host, "ZTE_USERNAME": fakerouter.Username, "ZTE_PASSWORD": fakerouter.Password}, "")
	run := func(args ...string) (string, error) {
		var out, logs bytes.Buffer
		a := &app{in: strings.NewReader(""), out: &out, errOut: &logs, connect: connectRouter}
		err := a.run(context.Background(), args)
		if router.LoggedIn {
			t.Errorf("%v: still logged in", args)
		}
		return out.String(), err
	}

	if out, err := run("auth", "check"); err != nil || out != "login OK\n" {
		t.Errorf("auth check: %q, %v", out, err)
	}
	if _, err := run("auth", "check", "-pwrong"); err == nil {
		t.Error("auth check accepted a wrong password")
	}
	if len(router.Writes) != 0 {
		t.Error("auth check wrote to the router")
	}
	if _, err := run("wifi", "set", "AP3", "--ssid", "New & name", "--wifi-password=new pass+1"); err != nil {
		t.Error(err)
	}
	if router.Passwords["AP3"] != "new pass+1" {
		t.Errorf("password is %q", router.Passwords["AP3"])
	}
	if _, err := run("wifi", "off", "AP3"); err != nil {
		t.Error(err)
	}
	if out, err := run("wifi", "client", "list", "--json"); err != nil || !strings.Contains(out, `"name": "phone"`) {
		t.Errorf("wifi client list: %q, %v", out, err)
	}
	if out, err := run("wifi", "radio", "set", "rd1", "--channel", "6", "--width", "40", "--power", "80"); err != nil || out != "RD1 updated\n" ||
		router.Radios[0]["Channel"] != "6" || router.Radios[0]["BandWidth"] != "40MHz" || router.Radios[0]["TxPower"] != "80%" {
		t.Errorf("wifi radio set: %q, %v, %v", out, err, router.Radios[0])
	}
	if _, err := run("wifi", "radio", "set", "RD1", "--channel", "auto"); err != nil || router.Radios[0]["AutoChannelEnabled"] != "1" {
		t.Errorf("wifi radio set --channel auto: %v", err)
	}
	if _, err := run("wifi", "radio", "off", "RD1"); err != nil || router.Radios[0]["RadioStatus"] != "0" {
		t.Errorf("wifi radio off: %v", err)
	}
	if out, err := run("wifi", "access", "add", "AP1", "--name", "tablet", "--mac", "02:00:00:00:00:aa"); err != nil || out != "ACL2 (tablet) added\n" {
		t.Errorf("wifi access add: %q, %v", out, err)
	}
	if out, err := run("wifi", "access", "set", "AP1", "--mode", "allow"); err != nil || out != "AP1 updated\n" || router.AccessModes[0]["ACLPolicy"] != "Allow" {
		t.Errorf("wifi access set: %q, %v", out, err)
	}
	if out, err := run("wifi", "access", "remove", "ACL1"); err != nil || out != "ACL1 (neighbour) removed\n" {
		t.Errorf("wifi access remove: %q, %v", out, err)
	}
	if out, err := run("wifi", "wps", "off", "ap5"); err != nil || out != "AP5 updated\n" || router.WPS[1]["Enable"] != "0" {
		t.Errorf("wifi wps off: %q, %v", out, err)
	}
	out, err := run("wifi", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var networks []f8748q.WiFi
	if err := json.Unmarshal([]byte(out), &networks); err != nil {
		t.Fatal(err)
	}
	if len(networks) != 5 || networks[1].SSID != "New & name" || networks[1].Enabled {
		t.Errorf("got %+v", networks)
	}
}
