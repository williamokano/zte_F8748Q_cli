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
	"strconv"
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
	IgnoreWrites bool   // accept writes without applying them
	BandSteering bool   // copies most settings of AP1 to AP5 and AP9
	MLOSSID      string // the networks that MLO uses, or "" when it is off
	Firmware     string
	Empty        bool                // endpoints in replies.go have no data
	Stations     []map[string]string // devices connected over WiFi
	PortForwards []map[string]string
	Reservations []map[string]string
	DNSHosts     []map[string]string
	DHCP         map[string]string
	WPS          []map[string]string
	Radios       []map[string]string
	AccessModes  []map[string]string
	AccessRules  []map[string]string
	// OnDHCPWrite runs after a change of DHCP and returns the error ID to reply with,
	// if any.
	OnDHCPWrite func() string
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
	radio := func(n int, band, standard, width, status, channel string) map[string]string {
		return map[string]string{
			"_InstID": fmt.Sprintf("DEV.WIFI.RD%d", n), "Band": band, "Standard": standard, "BandWidth": width, "RadioStatus": status,
			"Channel": channel, "AutoChannelEnabled": "1", "SideBand": "AboveControlChannel", "TxPower": "100%", "CountryCode": "DEI",
			"BasicDataRates": "6,9,12", "OpDataRates": "6,9,12,18", "11nMode": "1", "GreenField": "0", "UPLinkOFDMA": "0",
			"SGIEnabled": "0", "BeaconInterval": "100", "PowerEnhance": "0", "PreambleType": "0", "RtsCts": "2347",
		}
	}
	r := &Router{t: t, key: key, Firmware: "V2.0.10P1N6B",
		APs: []map[string]string{
			ap(1, "RD1", "Home", "1", "WPA2_PSK_AES"),
			ap(3, "RD1", "Guest", "1", "WPA2_PSK_AES"),
			ap(5, "RD2", "Home", "1", "WPA2_PSK_AES"),
			ap(6, "RD2", "Cafe", "0", "None"),
			ap(9, "RD3", "Home", "1", "WPA3_SAE_AES"),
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
		Reservations: []map[string]string{
			{"_InstID": "DEV.V4DP.Sr.Pl1.Bd1", "Name": "nas", "MACAddr": "00:00:5e:00:53:30", "IPAddr": "192.0.2.30"},
		},
		DNSHosts: []map[string]string{{"_InstID": "IGD.DNSHL1", "HostName": "nas", "IPAddress": "192.0.2.30"}},
		DHCP: map[string]string{
			"_InstID": "IGD", "ServerEnable": "1", "IPAddr": "192.0.2.1", "SubMask": "255.255.255.0", "SubnetMask": "255.255.255.0",
			"MinAddress": "192.0.2.2", "MaxAddress": "192.0.2.254", "LeaseTime": "86400", "DnsServerSource": "0",
			"DNSServer1": "192.0.2.1", "DNSServer2": "0.0.0.0", "DomainName": "home",
		},
		AccessModes: []map[string]string{
			{"_InstID": "DEV.WIFI.AP1", "ACLPolicy": "Disabled"}, {"_InstID": "DEV.WIFI.AP3", "ACLPolicy": "Ban"},
		},
		AccessRules: []map[string]string{
			{"_InstID": "DEV.ACL1", "Name": "neighbour", "Interface": "DEV.WIFI.AP3", "MACAddress": "00:00:5e:00:53:50"},
		},
		Radios: []map[string]string{
			radio(1, "2.4GHz", "b,g,n,ax,be", "20MHz", "1", "1"),
			radio(2, "5GHz", "a,n,ac,ax,be", "160MHz", "0", "36"),
			radio(3, "6GHz", "ax,be", "320MHz", "1", "1"),
		},
		WPS: []map[string]string{
			{"_InstID": "DEV.WIFI.AP1.WPS", "Enable": "0", "WPSMode": "1"},
			{"_InstID": "DEV.WIFI.AP5.WPS", "Enable": "1", "WPSMode": "0", "WpsPIN": "secret"},
			{"_InstID": "DEV.WIFI.AP5.WPS", "Enable": "1", "WPSMode": "0", "WpsPIN": "secret"}, // for 6 GHz, the router repeats 5 GHz
		},
		Passwords: map[string]string{"AP1": "home-pass-1", "AP3": "guest & pass+1", "AP5": "home-pass-1", "AP9": "home-pass-1"},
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
		steer, mlo := "0", "0"
		if r.BandSteering {
			steer = "1"
		}
		if r.MLOSSID != "" {
			mlo = "1"
		}
		objs["OBJ_MAP_MASTER_ID"] = []map[string]string{{"_InstID": "IGD", "EnBandSteer": steer}}
		objs["OBJ_WLANMLO_ID"] = []map[string]string{{"_InstID": "IGD", "MloEnable": mlo, "MLOSSID": r.MLOSSID}}
		for id, password := range r.Passwords {
			objs["OBJ_WLANPSK_ID"] = append(objs["OBJ_WLANPSK_ID"],
				map[string]string{"_InstID": "DEV.WIFI." + id + ".PSK1", "KeyPassphrase": EncryptForPage(password)})
		}
	case "wlan_wlanbasicadconf_lua.lua":
		objs["OBJ_WLANSETTING_ID"] = r.Radios
		objs["OBJ_CHANNEL_ID"] = channels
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
	case portForwards, reservations, dnsHosts, accessRules:
		if !r.Empty {
			object, list, _ := r.list(tag)
			objs[object] = *list
		}
	case accessModes:
		if !r.Empty {
			objs["OBJ_WLANAP_ID"] = r.AccessModes
		}
	case wps:
		if !r.Empty {
			objs["OBJ_WPS_ID"] = r.WPS
		}
	case dhcp:
		if !r.Empty {
			objs["OBJ_Br0AndDhcpsHosCfg_ID"] = []map[string]string{r.DHCP}
			objs["OBJ_LANDNS_ID"] = []map[string]string{{"_InstID": "IGD", "Ipv4DnsOrigin": "1", "IPv4AssignLANIP": "0"}}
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
		if fields := encrypted[tag]; fields != nil && name != "OBJ_LANDNS_ID" {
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
	_, list, prefix := r.list(tag)
	isList := list != nil
	if form.Get("_sessionTOKEN") != Token || action != "Apply" && (action != "Delete" || !isList) {
		r.t.Errorf("bad token or action in %q", body)
	}
	r.Writes = append(r.Writes, form)
	switch {
	case r.IgnoreWrites:
	case tag == reservations && len(form.Get("Name")) > 30:
		io.WriteString(w, "<r><IF_ERRORPARAM>SUCC</IF_ERRORPARAM><IF_ERRORSTR>FAIL</IF_ERRORSTR></r>")
		return
	case isList:
		r.writeList(list, prefix, form)
	case tag == "wlan_wlanbasicadconf_lua.lua":
		r.writeRadio(form)
	case tag == "wlan_wlanbasiconoff_lua.lua":
		for i, radio := range r.Radios {
			if n := strconv.Itoa(i); form.Get("_InstID_"+n) != radio["_InstID"] || form.Get("Band_"+n) != radio["Band"] {
				r.t.Errorf("radio %d is wrong in %q", i, body)
			} else {
				radio["RadioStatus"] = form.Get("RadioStatus_" + n)
			}
		}
	case tag == accessModes:
		if form.Get("_InstNum") != strconv.Itoa(len(r.AccessModes)) {
			r.t.Errorf("bad number of networks in %q", body)
		}
		for i, ap := range r.AccessModes {
			if n := strconv.Itoa(i); form.Get("_InstID_"+n) != ap["_InstID"] {
				r.t.Errorf("network %d is wrong in %q", i, body)
			} else {
				ap["ACLPolicy"] = form.Get("ACLPolicy_" + n)
			}
		}
	case tag == wps:
		if form.Get("_InstID") != "-1" || form.Get("WPSChoose") != map[string]string{"0": "Disabled", "1": "PBC"}[form.Get("Enable")] {
			r.t.Errorf("bad WPS change %q", body)
		}
		for _, w := range r.WPS {
			if w["_InstID"] == form.Get("SSID_InstID") {
				w["Enable"], w["WPSMode"] = form.Get("Enable"), form.Get("WPSMode")
			}
		}
	case tag == dhcp:
		r.writeDHCP(form)
		if r.OnDHCPWrite != nil {
			if id := r.OnDHCPWrite(); id != "" {
				fmt.Fprintf(w, "<r><IF_ERRORID>%s</IF_ERRORID><IF_ERRORSTR>made up</IF_ERRORSTR></r>", id)
				return
			}
		}
	case tag == "wlan_wlansssidconf_lua.lua":
		for _, ap := range r.APs {
			if ap["_InstID"] != form.Get("_InstID") {
				continue
			}
			for _, name := range []string{"Enable", "ESSID", "ESSIDHideEnable", "VapIsolationEnable", "MaxUserNum", "WebSecType"} {
				if form.Has(name) {
					ap[name] = form.Get(name)
				}
			}
			// The page sends the old BeaconType, and the router corrects it.
			switch form.Get("WebSecType") {
			case "WPA2_PSK_AES":
				ap["BeaconType"] = "11i"
			case "WPA2_PSK_WPA3_SAE_AES":
				ap["BeaconType"] = "11iandWPA3"
			case "WPA_WPA2_PSK_AES":
				ap["BeaconType"] = "WPAand11i"
			case "WPA3_SAE_AES":
				ap["BeaconType"] = "WPA3"
			}
			if form.Get("_PSKCONIG") == "Y" {
				r.Passwords[strings.TrimPrefix(ap["_InstID"], "DEV.WIFI.")] = r.decrypt(form, "KeyPassphrase")
			}
		}
		if r.BandSteering && form.Get("_InstID") == "DEV.WIFI.AP1" {
			for _, ap := range r.APs {
				id := strings.TrimPrefix(ap["_InstID"], "DEV.WIFI.")
				if id != "AP5" && id != "AP9" {
					continue
				}
				names := []string{"Enable", "ESSID", "ESSIDHideEnable", "VapIsolationEnable"}
				if id == "AP5" { // 6 GHz stays on WPA3
					names = append(names, "WebSecType", "BeaconType")
				}
				for _, name := range names {
					ap[name] = r.APs[0][name]
				}
				r.Passwords[id] = r.Passwords["AP1"]
			}
		}
	default:
		r.t.Errorf("unexpected write to %s", tag)
	}
	io.WriteString(w, "<r><IF_ERRORSTR>SUCC</IF_ERRORSTR></r>")
}

const (
	portForwards = "firewall_portforwarding_lua.lua"
	reservations = "Localnet_LanMgrIpv4_DHCPStaticRule_lua.lua"
	dnsHosts     = "dns_hostname_lua.lua"
	accessModes  = "wlan_macfilteraclpolicy_lua.lua"
	accessRules  = "wlan_macfilterrule_lua.lua"
	wps          = "wlan_wps_lua.lua"
	dhcp         = "Localnet_LanMgrIpv4_DHCPBasicCfg_lua.lua"
)

// list returns the object name, entries and ID prefix of an endpoint that lists
// entries which can be added and removed. The entries are nil for others.
func (r *Router) list(tag string) (object string, entries *[]map[string]string, prefix string) {
	switch tag {
	case portForwards:
		return "OBJ_FWPM_ID", &r.PortForwards, "DEV.NAT.PtMapping"
	case reservations:
		return "OBJ_DHCPBIND_ID", &r.Reservations, "DEV.V4DP.Sr.Pl1.Bd"
	case dnsHosts:
		return "ALLDNSHOST", &r.DNSHosts, "IGD.DNSHL"
	case accessRules:
		return "OBJ_ACLCFG_ID", &r.AccessRules, "DEV.ACL"
	}
	return "", nil, ""
}

// writeList keeps the IDs of other entries. A new entry doesn't fill a gap in the
// numbers, but the highest number is used again after its entry is removed.
func (r *Router) writeList(list *[]map[string]string, prefix string, form url.Values) {
	id := form.Get("_InstID")
	i := slices.IndexFunc(*list, func(entry map[string]string) bool { return entry["_InstID"] == id })
	switch {
	case form.Get("IF_ACTION") == "Delete" && i >= 0:
		*list = slices.Delete(*list, i, i+1)
		return
	case id == "-1" && form.Get("IF_ACTION") == "Apply":
		n := 1
		for _, entry := range *list {
			used, _ := strconv.Atoi(strings.TrimPrefix(entry["_InstID"], prefix))
			n = max(n, used+1)
		}
		i = len(*list)
		entry := map[string]string{"_InstID": prefix + strconv.Itoa(n)}
		if prefix == "DEV.NAT.PtMapping" {
			entry["Interface"] = ""
		}
		*list = append(*list, entry)
	case i < 0:
		r.t.Errorf("write to unknown entry %q", id)
		return
	}
	for name := range form {
		if list == &r.DNSHosts && (name == "OBJID" || name == "LeaseTime") {
			continue // the router doesn't return these for names added by hand
		}
		if name != "_InstID" && name != "IF_ACTION" && name != "_sessionTOKEN" {
			(*list)[i][name] = form.Get(name)
		}
	}
}

// channels has the lists for one country, shortened.
var channels = []map[string]string{
	{"CountryCode": "USI", "Band": "2.4GHz", "BandWidth": "20MHz", "ChannelList": "1,2,3"},
	{"CountryCode": "DEI", "Band": "2.4GHz", "BandWidth": "20MHz", "ChannelList": "1,2,3,4,5,6,7,8,9,10,11,12,13"},
	{"CountryCode": "DEI", "Band": "2.4GHz", "BandWidth": "40MHz", "ChannelList": "1,2,3,4,5,6,7,8,9,10,11,12,13"},
	{"CountryCode": "DEI", "Band": "6GHz", "BandWidth": "320MHz", "ChannelList": "1,37"},
	{"CountryCode": "DEI", "Band": "5GHz", "BandWidth": "20MHz", "ChannelList": "36,40,44,48,132,136,140"},
	{"CountryCode": "DEI", "Band": "5GHz", "BandWidth": "80MHz", "ChannelList": "36,40,44,48"},
	{"CountryCode": "DEI", "Band": "5GHz", "BandWidth": "160MHz", "ChannelList": "36,40,44,48"},
}

func (r *Router) writeRadio(form url.Values) {
	for _, radio := range r.Radios {
		if radio["_InstID"] != form.Get("_InstID") {
			continue
		}
		for name := range radio {
			switch {
			case name == "Channel" && form.Get(name) == "NULL":
			case form.Has(name):
				radio[name] = form.Get(name)
			case name != "RadioStatus" && name != "RtsCts" && name != "SideBand":
				r.t.Errorf("radio change without %s", name)
			}
		}
		// Seen at 6 GHz: the router picks the side itself, and keeps it when the
		// channel is automatic again.
		if radio["Band"] == "6GHz" && radio["Channel"] == "37" {
			radio["SideBand"] = "BelowControlChannel"
		}
	}
}

func (r *Router) writeDHCP(form url.Values) {
	for name := range r.DHCP {
		if !form.Has(name) {
			if form.Get("DnsServerSource") != "1" || !strings.HasPrefix(name, "DNSServer") {
				r.t.Errorf("DHCP change without %s", name)
			}
			continue
		}
		r.DHCP[name] = form.Get(name)
		if slices.Contains(encrypted[dhcp], name) {
			r.DHCP[name] = r.decrypt(form, name)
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

func (r *Router) decrypt(form url.Values, name string) string {
	key, iv, _ := strings.Cut(r.decryptRSA(form.Get("encode")), "+")
	k, v := sha256.Sum256([]byte(key)), sha256.Sum256([]byte(iv))
	data, _ := base64.StdEncoding.DecodeString(form.Get(name))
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
