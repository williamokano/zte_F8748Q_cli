package f8748q

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/williamokano/zte_F8748Q_cli/internal/fakerouter"
)

func copyRadios(router *fakerouter.Router) []map[string]string {
	var radios []map[string]string
	for _, r := range router.Radios {
		radios = append(radios, maps.Clone(r))
	}
	return radios
}

func TestUpdateRadio(t *testing.T) {
	fixed := map[string]string{"AutoChannelEnabled": "0", "Channel": "6"}
	tests := []struct {
		name   string
		id     string
		before map[string]string // changes to the fake router's settings
		update RadioUpdate
		want   map[string]string // what changes
	}{
		{"power", "rd1", nil, RadioUpdate{Power: ptr(80)}, map[string]string{"TxPower": "80%"}},
		{"channel", "RD1", nil, RadioUpdate{Channel: ptr(6)}, fixed},
		{"router picks the side", "RD3", nil, RadioUpdate{Channel: ptr(37)},
			map[string]string{"AutoChannelEnabled": "0", "Channel": "37", "SideBand": "BelowControlChannel"}},
		{"automatic channel", "RD1", fixed, RadioUpdate{Channel: ptr(0)}, map[string]string{"AutoChannelEnabled": "1"}},
		{"width", "RD3", nil, RadioUpdate{Width: ptr(160)}, map[string]string{"BandWidth": "160MHz"}},
		{"automatic width", "RD2", nil, RadioUpdate{Width: ptr(0)}, map[string]string{"BandWidth": "Auto"}},
		{"both sides possible", "RD1", nil, RadioUpdate{Channel: ptr(6), Width: ptr(40)},
			map[string]string{"AutoChannelEnabled": "0", "Channel": "6", "BandWidth": "40MHz"}},
		{"only below possible", "RD1", nil, RadioUpdate{Channel: ptr(12), Width: ptr(40)},
			map[string]string{"AutoChannelEnabled": "0", "Channel": "12", "BandWidth": "40MHz", "SideBand": "BelowControlChannel"}},
		{"nothing new", "RD1", nil, RadioUpdate{Power: ptr(100)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			i := int(strings.ToUpper(tt.id)[2] - '1')
			maps.Copy(router.Radios[i], tt.before)
			want := copyRadios(router)
			maps.Copy(want[i], tt.want)
			if err := login(t, cfg).UpdateRadio(context.Background(), tt.id, tt.update); err != nil {
				t.Fatal(err)
			}
			for i := range want {
				if !maps.Equal(router.Radios[i], want[i]) {
					t.Errorf("got %v, want %v", router.Radios[i], want[i])
				}
			}
			if writes := min(len(tt.want), 1); len(router.Writes) != writes {
				t.Errorf("%d writes, want %d", len(router.Writes), writes)
			}
		})
	}
}

func TestUpdateRadioErrors(t *testing.T) {
	tests := []struct {
		name, id string
		before   map[string]string
		update   RadioUpdate
		want     string
	}{
		{"nothing", "RD1", nil, RadioUpdate{}, "nothing to change"},
		{"bad ID", "AP1", nil, RadioUpdate{Power: ptr(80)}, "invalid radio ID"},
		{"unknown ID", "RD9", nil, RadioUpdate{Power: ptr(80)}, "no radio RD9"},
		{"power", "RD1", nil, RadioUpdate{Power: ptr(50)}, "power must be"},
		{"width", "RD1", nil, RadioUpdate{Width: ptr(30)}, "width must be"},
		{"wide 2.4 GHz", "RD1", nil, RadioUpdate{Width: ptr(80)}, "not possible at 2.4GHz"},
		{"wide 5 GHz", "RD2", nil, RadioUpdate{Width: ptr(320)}, "not possible at 5GHz"},
		{"old standard", "RD1", map[string]string{"Standard": "b,g"}, RadioUpdate{Width: ptr(40)}, "standard b,g"},
		{"forbidden channel", "RD1", nil, RadioUpdate{Channel: ptr(14)}, "channel 14 is not allowed"},
		{"channel too narrow", "RD2", map[string]string{"AutoChannelEnabled": "0", "Channel": "140", "BandWidth": "20MHz"},
			RadioUpdate{Width: ptr(80)}, "channel 140 is not allowed"},
		{"no channel list", "RD1", map[string]string{"CountryCode": "XX"}, RadioUpdate{Channel: ptr(1)}, "not allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, cfg := newFakeRouter(t)
			for _, r := range router.Radios {
				maps.Copy(r, tt.before)
			}
			err := login(t, cfg).UpdateRadio(context.Background(), tt.id, tt.update)
			if err == nil || !strings.Contains(err.Error(), tt.want) || len(router.Writes) != 0 {
				t.Errorf("got %v, %d writes", err, len(router.Writes))
			}
		})
	}
	t.Run("missing field", func(t *testing.T) {
		router, cfg := newFakeRouter(t)
		delete(router.Radios[0], "PreambleType")
		err := login(t, cfg).UpdateRadio(context.Background(), "RD1", RadioUpdate{Power: ptr(80)})
		if err == nil || !strings.Contains(err.Error(), "PreambleType") || len(router.Writes) != 0 {
			t.Errorf("got %v", err)
		}
	})
	t.Run("ignored by router", func(t *testing.T) {
		router, cfg := newFakeRouter(t)
		router.IgnoreWrites = true
		err := login(t, cfg).UpdateRadio(context.Background(), "RD1", RadioUpdate{Power: ptr(80)})
		if err == nil || !strings.Contains(err.Error(), "not as expected") {
			t.Errorf("got %v", err)
		}
	})
}

func TestSwitchRadio(t *testing.T) {
	router, cfg := newFakeRouter(t)
	c := login(t, cfg)
	for _, step := range []struct {
		id      string
		enabled bool
		status  string
		writes  int
	}{{"RD1", false, "001", 1}, {"RD2", true, "011", 2}, {"RD2", true, "011", 2}, {"RD1", true, "111", 3}} {
		want := copyRadios(router)
		for i := range want {
			want[i]["RadioStatus"] = step.status[i : i+1]
		}
		if err := c.SwitchRadio(context.Background(), step.id, step.enabled); err != nil {
			t.Fatal(err)
		}
		for i := range want {
			if !maps.Equal(router.Radios[i], want[i]) {
				t.Errorf("%+v: got %v", step, router.Radios[i])
			}
		}
		if len(router.Writes) != step.writes {
			t.Errorf("%+v: %d writes", step, len(router.Writes))
		}
	}
	if err := c.SwitchRadio(context.Background(), "RD9", true); err == nil {
		t.Error("switched an unknown radio")
	}
}
