// Package fakerouter simulates a ZTE F8748Q for tests. It only knows what was
// seen on a real router: passing tests don't prove that a real one agrees.
package fakerouter

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// The login the router accepts, and the values it hands out.
const (
	Username  = "admin"
	Password  = "secret"
	Token     = "FakeTokenForTestsOnly123"
	Challenge = "81726354"
)

// Router mimics the router, including its signature and encryption checks. Its
// exported fields let tests look at and change its state.
type Router struct {
	t            *testing.T
	key          *rsa.PrivateKey
	APs          []map[string]string
	Passwords    map[string]string
	Writes       []url.Values
	LoggedIn     bool
	Locked       int
	IgnoreWrites bool // accept writes without applying them
	Firmware     string
	Empty        bool                // endpoints in replies.go have no data
	Stations     []map[string]string // devices connected over WiFi
	PortForwards []map[string]string
}

// New starts a router on this computer and returns its address.
func New(t *testing.T) (*Router, string) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ap := func(n int, radio, ssid, enable, security string) map[string]string {
		return map[string]string{
			"_InstID": fmt.Sprintf("DEV.WIFI.AP%d", n), "WLANViewName": "DEV.WIFI." + radio, "ESSID": ssid,
			"Enable": enable, "WebSecType": security, "BeaconType": "11i", "ESSIDHideEnable": "0",
			"MaxUserNum": "32", "VapIsolationEnable": "0",
		}
	}
	r := &Router{t: t, key: key, Firmware: "V2.0.10P1N6B",
		APs: []map[string]string{
			ap(1, "RD1", "Home", "1", "WPA2_PSK_AES"),
			ap(3, "RD1", "Guest", "1", "WPA2_PSK_AES"),
			ap(5, "RD2", "Home", "1", "WPA2_PSK_AES"),
			ap(6, "RD2", "Cafe", "0", "None"),
		},
		Stations: []map[string]string{
			{
				"_InstID": "DEV.WIFI.AP3.AD1", "AliasName": "DEV.WIFI.AP3", "SSIDName": "Guest", "HostName": "phone",
				"IPAddress": "192.0.2.10", "IPV6Address": "2001:db8::10", "MACAddress": "02:00:00:00:00:10",
				"BAND": "20MHz", "CurrentMode": "11n", "MCS": "7", "RSSI": "-59", "NOISE": "-98", "SNR": "39",
				"RxRate": "65000", "TxRate": "58000", "RXBytes": "4173590848", "TXBytes": "294848",
				"RXPackets": "9762", "TXPackets": "5589", "LinkTime": "87538",
			},
			{"_InstID": "DEV.WIFI.AP3.AD2", "AliasName": "DEV.WIFI.AP3", "SSIDName": "Guest", "MACAddress": "02:00:00:00:00:11"},
		},
		PortForwards: []map[string]string{
			{"_InstID": "DEV.NAT.PtMapping1", "Alias": "web", "Enable": "1", "Protocol": "TCP", "ExternalPort": "8443", "ExternalPortEndRange": "8443",
				"InternalClient": "192.0.2.30", "InternalPort": "443", "InternalPortEndRange": "443", "RemoteHost": "0.0.0.0", "RemoteHostEndRange": "0.0.0.0",
				"AllInterface": "1", "Interface": "", "Description": ""},
			{"_InstID": "DEV.NAT.PtMapping2", "Alias": "game", "Enable": "0", "Protocol": "BOTH", "ExternalPort": "7000", "ExternalPortEndRange": "7010",
				"InternalClient": "192.0.2.31", "InternalPort": "7000", "InternalPortEndRange": "7010", "RemoteHost": "203.0.113.5", "RemoteHostEndRange": "203.0.113.9",
				"AllInterface": "0", "Interface": "DEV.IP.IF3", "Description": "keep me"},
		},
		Passwords: map[string]string{"AP1": "home-pass-1", "AP3": "guest & pass+1", "AP5": "home-pass-1"},
	}
	server := httptest.NewTLSServer(r)
	t.Cleanup(server.Close)
	return r, strings.TrimPrefix(server.URL, "https://")
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	body, _ := io.ReadAll(req.Body)
	form, _ := url.ParseQuery(string(body))
	switch {
	case q.Get("_type") == "":
		der, _ := x509.MarshalPKIXPublicKey(&r.key.PublicKey)
		text := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
		fmt.Fprintf(w, `<script>var pubKey = "%s";</script>`, strings.ReplaceAll(strings.TrimSpace(string(text)), "\n", `\n`))
	case q.Get("_tag") == "login_entry" && req.Method == http.MethodGet:
		fmt.Fprintf(w, `{"lockingTime":%d,"loginErrMsg":"","promptMsg":"","sess_token":"pre"}`, r.Locked)
	case q.Get("_tag") == "login_token":
		fmt.Fprintf(w, "<ajax_response_xml_root>%s</ajax_response_xml_root>", Challenge)
	case q.Get("_tag") == "login_entry":
		want := sha256.Sum256([]byte(Password + Challenge))
		if form.Get("Username") == Username && form.Get("Password") == hex.EncodeToString(want[:]) && form.Get("_sessionTOKEN") == "pre" {
			r.LoggedIn = true
			io.WriteString(w, `{"login_need_refresh":true}`)
			return
		}
		io.WriteString(w, `{"loginErrMsg":"wrong password"}`)
	case q.Get("_tag") == "logout_entry":
		r.LoggedIn = false
	case !r.LoggedIn:
		io.WriteString(w, "<html>login<br></html>")
	case q.Get("_type") == "menuView":
		io.WriteString(w, `_sessionTmpToken = "`)
		for _, b := range []byte(Token) {
			fmt.Fprintf(w, `\x%02x`, b)
		}
		io.WriteString(w, `";`)
	case req.Method == http.MethodPost:
		r.write(w, req, string(body), form)
	default:
		r.read(w, q.Get("_tag"))
	}
}

func (r *Router) read(w io.Writer, tag string) {
	objs := map[string][]map[string]string{}
	switch tag {
	case "wlan_wlansssidconf_lua.lua":
		objs["OBJ_WLANAP_ID"] = r.APs
		for id, password := range r.Passwords {
			objs["OBJ_WLANPSK_ID"] = append(objs["OBJ_WLANPSK_ID"],
				map[string]string{"_InstID": "DEV.WIFI." + id + ".PSK1", "KeyPassphrase": EncryptForPage(password)})
		}
	case "wlan_wlanbasicadconf_lua.lua":
		objs["OBJ_WLANSETTING_ID"] = []map[string]string{
			{"_InstID": "DEV.WIFI.RD1", "Band": "2.4GHz", "Standard": "b,g,n,ax,be", "BandWidth": "20MHz", "AutoChannelEnabled": "1", "RadioStatus": "1", "TxPower": "100%", "CountryCode": "DEI"},
			{"_InstID": "DEV.WIFI.RD2", "Band": "5GHz", "Standard": "a,n,ac,ax,be", "BandWidth": "160MHz", "AutoChannelEnabled": "0", "RadioStatus": "0"},
		}
		objs["OBJ_WLANMLO_ID"] = []map[string]string{{"_InstID": "IGD", "MloEnable": "0"}}
	case "wlan_wlanstatus_lua.lua":
		objs["OBJ_WLANAP_ID"] = r.APs
		objs["OBJ_WLANSETTING_ID"] = []map[string]string{
			{"_InstID": "DEV.WIFI.RD1", "Band": "2.4GHz"}, {"_InstID": "DEV.WIFI.RD2", "Band": "5GHz"},
		}
		objs["OBJ_WLANCONFIGDRV_ID"] = []map[string]string{
			{"_InstID": "DEV.WIFI.AP3", "RealRF": "1", "ChannelInUsed": "6", "BandWidthInUsed": "20MHz", "TotalBytesSent": "42"},
		}
	case "devmgr_statusmgr_lua.lua":
		objs["OBJ_DEVINFO_ID"] = []map[string]string{
			{"_InstID": "IGD", "ModelName": "F8748Q", "HardwareVer": "V2.0", "SoftwareVer": r.Firmware},
		}
		objs["OBJ_CPUMEMUSAGE_ID"] = []map[string]string{{"_InstID": "IGD", "CpuUsage1": "3", "CpuUsage2": "1", "CpuUsage3": "0", "CpuUsage4": "2", "MemUsage": "36"}}
		objs["OBJ_FLASHINFO_ID"] = []map[string]string{{"_InstID": "IGD", "Flash_Percent_Used": "66"}}
		objs["OBJ_CPU_TEMPERATURE_ID"] = []map[string]string{{"_InstID": "IGD", "CPUTemp": "77℃"}}
		objs["OBJ_POWERONTIME_ID"] = []map[string]string{{"_InstID": "IGD", "PowerOnTime": "90061"}}
	case "wlan_client_stat_lua.lua":
		objs["OBJ_WLAN_AD_ID"] = r.Stations
	case portForwards:
		if !r.Empty {
			objs["OBJ_FWPM_ID"] = r.PortForwards
		}
	default:
		reply, ok := replies[tag]
		if !ok {
			r.t.Errorf("unexpected read of %s", tag)
		}
		if !r.Empty {
			objs = reply
		}
	}
	io.WriteString(w, "<r><IF_ERRORPARAM>SUCC</IF_ERRORPARAM><IF_ERRORSTR>SUCC</IF_ERRORSTR>")
	for name, instances := range objs {
		fmt.Fprintf(w, "<%s>", name)
		for _, fields := range instances {
			io.WriteString(w, "<Instance>")
			for k, v := range fields {
				if slices.Contains(encrypted[tag], k) {
					v = EncryptForPage(v)
				}
				fmt.Fprintf(w, "<ParaName>%s</ParaName><ParaValue>%s</ParaValue>", k, html.EscapeString(v))
			}
			io.WriteString(w, "</Instance>")
		}
		fmt.Fprintf(w, "</%s>", name)
		if fields := encrypted[tag]; fields != nil {
			fmt.Fprintf(w, "<encode>%s</encode>", strings.Join(fields, ","))
		}
	}
	io.WriteString(w, "</r>")
}

func (r *Router) write(w io.Writer, req *http.Request, body string, form url.Values) {
	digest := sha256.Sum256([]byte(body))
	if got := r.decryptRSA(req.Header.Get("Check")); got != hex.EncodeToString(digest[:]) {
		r.t.Errorf("bad signature %q", got)
	}
	tag, action := req.URL.Query().Get("_tag"), form.Get("IF_ACTION")
	if form.Get("_sessionTOKEN") != Token || action != "Apply" && (action != "Delete" || tag != portForwards) {
		r.t.Errorf("bad token or action in %q", body)
	}
	r.Writes = append(r.Writes, form)
	switch {
	case r.IgnoreWrites:
	case tag == portForwards:
		r.writePortForward(form)
	case tag == "wlan_wlansssidconf_lua.lua":
		for _, ap := range r.APs {
			if ap["_InstID"] != form.Get("_InstID") {
				continue
			}
			for _, name := range []string{"Enable", "ESSID"} {
				if form.Has(name) {
					ap[name] = form.Get(name)
				}
			}
			if form.Get("_PSKCONIG") == "Y" {
				r.Passwords[strings.TrimPrefix(ap["_InstID"], "DEV.WIFI.")] = r.password(form)
			}
		}
	default:
		r.t.Errorf("unexpected write to %s", tag)
	}
	io.WriteString(w, "<r><IF_ERRORSTR>SUCC</IF_ERRORSTR></r>")
}

const portForwards = "firewall_portforwarding_lua.lua"

// writePortForward keeps the IDs of other rules. A new rule doesn't fill a gap in
// the numbers, but the highest number is used again after its rule is removed.
func (r *Router) writePortForward(form url.Values) {
	id := form.Get("_InstID")
	find := func(id string) int {
		return slices.IndexFunc(r.PortForwards, func(rule map[string]string) bool { return rule["_InstID"] == id })
	}
	i := find(id)
	switch {
	case form.Get("IF_ACTION") == "Delete" && i >= 0:
		r.PortForwards = slices.Delete(r.PortForwards, i, i+1)
		return
	case id == "-1" && form.Get("IF_ACTION") == "Apply":
		n := 1
		for _, rule := range r.PortForwards {
			var used int
			fmt.Sscanf(rule["_InstID"], "DEV.NAT.PtMapping%d", &used)
			n = max(n, used+1)
		}
		i = len(r.PortForwards)
		r.PortForwards = append(r.PortForwards, map[string]string{"_InstID": fmt.Sprintf("DEV.NAT.PtMapping%d", n), "Interface": ""})
	case i < 0:
		r.t.Errorf("write to unknown rule %q", id)
		return
	}
	for name := range form {
		if name != "_InstID" && name != "IF_ACTION" && name != "_sessionTOKEN" {
			r.PortForwards[i][name] = form.Get(name)
		}
	}
}

func (r *Router) decryptRSA(value string) string {
	data, _ := base64.StdEncoding.DecodeString(value)
	plain, err := rsa.DecryptPKCS1v15(nil, r.key, data)
	if err != nil {
		r.t.Errorf("RSA: %v", err)
	}
	return string(plain)
}

func (r *Router) password(form url.Values) string {
	key, iv, _ := strings.Cut(r.decryptRSA(form.Get("encode")), "+")
	k, v := sha256.Sum256([]byte(key)), sha256.Sum256([]byte(iv))
	data, _ := base64.StdEncoding.DecodeString(form.Get("KeyPassphrase"))
	block, _ := aes.NewCipher(k[:])
	cipher.NewCBCDecrypter(block, v[:16]).CryptBlocks(data, data)
	return strings.TrimRight(string(data), "\x00")
}

// EncryptForPage encrypts a value the way the router does when it is read.
func EncryptForPage(plain string) string {
	reversed := []byte(Token)
	slices.Reverse(reversed)
	k, v := sha256.Sum256([]byte(Token)), sha256.Sum256(reversed)
	data := make([]byte, (len(plain)+15)/16*16)
	copy(data, plain)
	block, _ := aes.NewCipher(k[:])
	cipher.NewCBCEncrypter(block, v[:16]).CryptBlocks(data, data)
	return base64.StdEncoding.EncodeToString(data)
}
