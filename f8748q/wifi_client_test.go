package f8748q

import (
	"context"
	"testing"
)

func TestListWiFiClients(t *testing.T) {
	router, cfg := newFakeRouter(t)
	c := login(t, cfg)
	list, err := c.ListWiFiClients(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := WiFiClient{Name: "phone", IP: "192.0.2.10", IPv6: "2001:db8::10", MAC: "02:00:00:00:00:10", PrivateMAC: true, Online: true,
		WiFiID: "AP3", SSID: "Guest", Band: "2.4GHz", Width: "20MHz", Mode: "11n", MCS: 7, Signal: -59, Noise: -98, SNR: 39,
		RxRate: 65000, TxRate: 58000, RxBytes: 4173590848, TxBytes: 294848, RxPackets: 9762, TxPackets: 5589, Connected: 87538}
	if len(list) != 2 || list[0] != want {
		t.Errorf("got %+v", list)
	}

	router.Stations = nil
	if list, err = c.ListWiFiClients(context.Background()); err != nil || list == nil || len(list) != 0 {
		t.Errorf("no clients: got %v, err %v", list, err)
	}

	router.Stations = []map[string]string{{"AliasName": "DEV.WIFI.AP99", "RSSI": "strong"}}
	if list, err = c.ListWiFiClients(context.Background()); err != nil || len(list) != 1 || list[0].Signal != 0 || list[0].Band != "" {
		t.Errorf("unexpected values: got %+v, err %v", list, err)
	}
}

func TestListAllWiFiClients(t *testing.T) {
	_, cfg := newFakeRouter(t)
	c := login(t, cfg)
	list, err := c.ListAllWiFiClients(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Two connected devices and one that left. The cable and the expired lease
	// don't count.
	if len(list) != 3 {
		t.Fatalf("got %+v", list)
	}
	if list[0].Name != "phone" || !list[0].Online || list[0].Lease == nil || *list[0].Lease != 3600 {
		t.Errorf("connected: got %+v", list[0])
	}
	if list[1].Name != "name-from-dhcp" || list[1].Lease == nil || *list[1].Lease != -1 {
		t.Errorf("name and endless lease from DHCP: got %+v", list[1])
	}
	gone := list[2]
	if gone.Online || gone.PrivateMAC || gone.Name != "old-phone" || gone.WiFiID != "AP5" || gone.SSID != "Home" || gone.Band != "5GHz" ||
		gone.IP != "192.0.2.20" || gone.Lease == nil || *gone.Lease != 7200 {
		t.Errorf("gone: got %+v", gone)
	}
}
