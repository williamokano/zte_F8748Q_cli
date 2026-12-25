package fakerouter

// replies holds made-up data in the format of the real router, for endpoints
// that tests only read.
var replies = map[string]map[string][]map[string]string{
	"Localnet_LanMgrIpv4_DHCPHostInfo_lua.lua": {"OBJ_DHCPHOSTINFO_ID": {
		{"HostName": "phone", "IPAddr": "192.0.2.10", "MACAddr": "02:00:00:00:00:10", "PhyPortName": "SSID3", "ExpiredTime": "3600"},
		{"HostName": "name-from-dhcp", "IPAddr": "192.0.2.11", "MACAddr": "02:00:00:00:00:11", "PhyPortName": "SSID3", "ExpiredTime": "-1"},
		{"HostName": "old-phone", "IPAddr": "192.0.2.20", "MACAddr": "00:00:5e:00:53:20", "PhyPortName": "SSID5", "ExpiredTime": "7200"},
		{"HostName": "desktop", "IPAddr": "192.0.2.30", "MACAddr": "00:00:5e:00:53:30", "PhyPortName": "LAN5", "ExpiredTime": "7200"},
		{"HostName": "old-laptop", "IPAddr": "192.0.2.31", "MACAddr": "00:00:5e:00:53:31", "PhyPortName": "LAN2", "ExpiredTime": "60"},
		{"HostName": "expired", "IPAddr": "", "MACAddr": "00:00:5e:00:53:40", "PhyPortName": "SSID5", "ExpiredTime": "0"},
	}},
	"accessdev_landevs_lua.lua": {"OBJ_ACCESSDEV_ID": {
		{"AliasName": "LAN5", "HostName": "", "IPAddress": "192.0.2.30", "IPV6Address": "", "MACAddress": "00:00:5e:00:53:30"},
	}},
	"status_lan_info_lua.lua": {"OBJ_PON_PORT_BASIC_STATUS_ID": {
		{"_InstID": "DEV.ETH.IF1", "Status": "1", "Speed": "10", "Duplex": "Half", "InBytes": "0", "OutBytes": "0"},
		{"_InstID": "DEV.ETH.IF5", "Status": "0", "Speed": "10000", "Duplex": "Full", "InBytes": "7086709774816", "OutBytes": "2048", "InError": "3"},
	}},
	"macinfo_mactable_lua.lua": {"OBJ_GETMACINST_ID": {
		{"MACAddr": "02:00:00:00:00:10", "LanName": "SSID3", "AgingTm": "298.33"},
		{"MACAddr": "00:00:5e:00:53:30", "LanName": "LAN5", "AgingTm": "76.67"},
	}},
	"wan_internetstatus_lua.lua": {"ID_WAN_COMFIG": {{
		"WANCName": "internet", "Enable": "1", "TransType": "PPPoE", "ConnStatus": "Connected", "ConnStatus6": "Unconfigured",
		"ConnError": "ERROR_NONE", "IPAddress": "198.51.100.7", "GateWay": "198.51.100.1", "DNS1": "203.0.113.1", "DNS2": "203.0.113.2",
		"DNS3": "0.0.0.0", "VlanEnable": "1", "VLANID": "10", "MTU": "1492", "UpTime": "41156", "RxBytes": "1047570029",
		"TxBytes": "421251352", "UserName": "secret-login-name",
	}}},
	"optical_info_lua.lua": {
		"OBJ_GPONREGSTATUS_ID":   {{"_InstID": "IGD", "RegStatus": "5"}},
		"OBJ_LOS_INFO_ID":        {{"_InstID": "IGD", "LosInfo": "0"}},
		"OBJ_PON_POWERONTIME_ID": {{"_InstID": "IGD", "PONOnTime": "90000"}},
		"OBJ_PON_OPTICALPARA_ID": {{"_InstID": "IGD", "RxPower": "-10.5109", "TxPower": "7.1853", "Temp": "64.234", "Volt": "3328", "Current": "41.304"}},
	},
	"voipRegStatus_lua.lua": {
		"OBJ_VOIPVPLINE_ID": {
			{"_InstID": "IGD.SV.VS1.VP1.VL1", "DirectoryNumber": "5550100", "VoIPRegStatus": "3"},
			{"_InstID": "IGD.SV.VS1.VP1.VL2", "DirectoryNumber": "", "VoIPRegStatus": "0"},
		},
		"OBJ_VOIPSIPLINE_ID": {{"_InstID": "IGD.SV.VS1.VP1.VL1.LS", "AuthUserName": "secret-login-name"}},
	},
	"voipVpPhyinterface_lua.lua": {"OBJ_VOIPVPPHYINTERFACE_ID": {
		{"_InstID": "IGD.SV.VS1.VY1", "LanPortStatus": "6"}, {"_InstID": "IGD.SV.VS1.VY2", "LanPortStatus": "99"},
	}},
	"usb_usbdevs_lua.lua": {"OBJ_USBSTORAGE_ID": {{"DiskName": "stick", "StorBlockSize": "2097152", "StorFreeSize": "1048576"}}},
	"route_routetableipv4_lua.lua": {"OBJ_ROUTETABLE_ID": {
		{"DestIP": "0.0.0.0", "DestIPMask": "0.0.0.0", "GWIP": "198.51.100.1", "Interface": "internet"},
		{"DestIP": "192.0.2.0", "DestIPMask": "255.255.255.0", "GWIP": "0.0.0.0", "Interface": "LAN"},
	}},
	"route_routetableipv6_lua.lua": {"OBJ_ROUTETABLE6_ID": {
		{"DestIP": "fe80::", "PrefixLen": "64", "GWIP": "::", "Interface": "LAN"},
	}},
	"Localnet_LanMgrIpv4_DHCPStaticRule_lua.lua": {"OBJ_DHCPBIND_ID": {
		{"_InstID": "DEV.V4DP.Sr.Pl1.Bd1", "Name": "nas", "MACAddr": "00:00:5e:00:53:30", "IPAddr": "192.0.2.30"},
	}},
	"Localnet_LanMgrIpv4_DHCPBasicCfg_lua.lua": {"OBJ_Br0AndDhcpsHosCfg_ID": {{
		"_InstID": "IGD", "ServerEnable": "1", "IPAddr": "192.0.2.1", "SubnetMask": "255.255.255.0", "MinAddress": "192.0.2.2",
		"MaxAddress": "192.0.2.254", "LeaseTime": "86400", "DNSServer1": "192.0.2.1", "DNSServer2": "0.0.0.0", "DomainName": "home",
	}}},
	"firewall_portforwarding_lua.lua": {"OBJ_FWPM_ID": {
		{"_InstID": "DEV.NAT.PtMapping1", "Alias": "web", "Enable": "1", "Protocol": "TCP", "ExternalPort": "8443", "ExternalPortEndRange": "8443",
			"InternalClient": "192.0.2.30", "InternalPort": "443", "InternalPortEndRange": "443", "RemoteHost": "0.0.0.0", "RemoteHostEndRange": "0.0.0.0"},
		{"_InstID": "DEV.NAT.PtMapping2", "Alias": "game", "Enable": "0", "Protocol": "BOTH", "ExternalPort": "7000", "ExternalPortEndRange": "7010",
			"InternalClient": "192.0.2.31", "InternalPort": "7000", "InternalPortEndRange": "7010", "RemoteHost": "203.0.113.5", "RemoteHostEndRange": "203.0.113.9"},
	}},
	"dns_hostname_lua.lua": {"OBJ_DNSHOST_ID": {{"_InstID": "DEV.DNS.Host1", "HostName": "nas", "IPAddress": "192.0.2.30"}}},
	"wlan_wps_lua.lua": {"OBJ_WPS_ID": {
		{"_InstID": "DEV.WIFI.AP1.WPS", "Enable": "0", "WPSMode": "1"},
		{"_InstID": "DEV.WIFI.AP5.WPS", "Enable": "1", "WPSMode": "0", "WpsPIN": "secret"},
		{"_InstID": "DEV.WIFI.AP5.WPS", "Enable": "1", "WPSMode": "0", "WpsPIN": "secret"}, // for 6 GHz, the router repeats 5 GHz
	}},
	"wlan_macfilteraclpolicy_lua.lua": {"OBJ_WLANAP_ID": {
		{"_InstID": "DEV.WIFI.AP1", "ACLPolicy": "Disabled"}, {"_InstID": "DEV.WIFI.AP3", "ACLPolicy": "Ban"},
	}},
	"wlan_macfilterrule_lua.lua": {"OBJ_ACLCFG_ID": {
		{"_InstID": "DEV.WIFI.ACL1", "Name": "neighbour", "Interface": "DEV.WIFI.AP3", "MACAddress": "00:00:5e:00:53:50"},
	}},
	"Localnet_NetSphere_Mode_lua.lua": {
		"OBJ_NETSPHERE_MAP_ID": {{"_InstID": "IGD", "Enable": "1", "Mode": "Master"}},
		"OBJ_MULTIAP_ROAM_ID":  {{"EnLegacyStaRoam": "0", "RoamRssiLmt24G": "-60", "RoamRssiLmt5G": "-70", "RoamRssiLmt6G": "-70"}},
		"OBJ_MAP_MASTER_ID":    {{"_InstID": "IGD", "En11rSteer": "0", "EnDevSteer": "1"}},
	},
	"firewall_config_lua.lua":       {"OBJ_FWLEVEL_ID": {{"_InstID": "IGD", "Enable": "1", "Level": "Middle"}}},
	"firewall_dos_lua.lua":          {"OBJ_FWDOS_ID": {{"_InstID": "IGD", "Enable": "1", "Threshold": "100"}}},
	"firewall_filterglobal_lua.lua": {"OBJ_FWBASE_ID": {{"MacFilterEnable": "1", "MacFilterTarget": "Permit", "UrlFilterEnable": "0", "UrlFilterTarget": "0"}}},
	"firewall_ipfilter_lua.lua": {"OBJ_FWIP_ID": {
		{"_InstID": "DEV.FW.IP1", "Name": "printer", "Enable": "1", "FilterTarget": "Discard", "Protocol": "6", "SourceIP": "192.0.2.40", "SourceIPMask": "32", "DestIP": "::"},
	}},
	"firewall_macfilterv3_lua.lua": {"OBJ_MACFILTER_ID": {
		{"_InstID": "DEV.FW.MAC1", "Name": "tv", "SrcMacAddr": "00:00:5e:00:53:60", "DstMacAddr": "00:00:00:00:00:00"},
	}},
	"firewall_urlfilter_m.lua": {"OBJ_FWURL_ID": {{"_InstID": "DEV.FW.URL1", "Name": "ads", "Url": "ads.example"}}},
	"firewall_dmz_lua.lua":     {"OBJ_FWDMZ_ID": {{"_InstID": "IGD.FWDMZ.FWDMZ1", "Enable": "0", "InternalClient": ""}}},
	"upnp_upnp_lua.lua":        {"OBJ_UPNPCONFIG_ID": {{"_InstID": "IGD", "EnableUPnPIGD": "1"}}},
}

// encrypted lists the fields that an endpoint encrypts, which it also names in
// its reply.
var encrypted = map[string][]string{
	"Localnet_LanMgrIpv4_DHCPBasicCfg_lua.lua": {"IPAddr", "MinAddress", "MaxAddress", "DNSServer1", "DNSServer2"},
}
