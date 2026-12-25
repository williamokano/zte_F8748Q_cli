package f8748q

import (
	"context"
	"strings"
	"testing"
)

func TestUpdateWPS(t *testing.T) {
	tests := []struct {
		id           string
		enabled      bool
		enable, mode string // of AP1, then of AP5
		writes       int
		want         string
	}{
		{"ap1", true, "11", "00", 1, ""}, // from PIN to button
		{"AP5", false, "00", "10", 1, ""},
		{"AP5", true, "01", "10", 0, ""},
		{"AP9", true, "01", "10", 0, "no WPS"},
		{"wrong", true, "01", "10", 0, "invalid WiFi ID"},
	}
	for _, tt := range tests {
		router, cfg := newFakeRouter(t)
		err := login(t, cfg).UpdateWPS(context.Background(), tt.id, tt.enabled)
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%+v: %v", tt, err)
		}
		enable := router.WPS[0]["Enable"] + router.WPS[1]["Enable"]
		mode := router.WPS[0]["WPSMode"] + router.WPS[1]["WPSMode"]
		if enable != tt.enable || mode != tt.mode || len(router.Writes) != tt.writes {
			t.Errorf("%+v: got %s, %s, %d writes", tt, enable, mode, len(router.Writes))
		}
	}
	router, cfg := newFakeRouter(t)
	router.IgnoreWrites = true
	if err := login(t, cfg).UpdateWPS(context.Background(), "AP5", false); err == nil || !strings.Contains(err.Error(), "did not apply") {
		t.Errorf("ignored: got %v", err)
	}
}
