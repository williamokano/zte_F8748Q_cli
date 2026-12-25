package f8748q

import (
	"context"
	"strings"
)

// VoIP is the state of the telephone service.
type VoIP struct {
	Lines  []VoIPLine  `json:"lines"`
	Phones []VoIPPhone `json:"phones"`
}

// VoIPLine is a telephone number at the provider.
type VoIPLine struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Status string `json:"status"` // inactive, registering, failed or registered
}

// VoIPPhone is a telephone socket.
type VoIPPhone struct {
	ID     string `json:"id"`
	Status string `json:"status"` // such as idle, ringing or in call
}

// VoIP reads the state of the lines and phones. It leaves out the login names.
func (c *Client) VoIP(ctx context.Context) (VoIP, error) {
	if _, err := c.openPage(ctx, "voipStatus"); err != nil {
		return VoIP{}, err
	}
	lines, err := c.read(ctx, "voipRegStatus_lua.lua")
	if err != nil {
		return VoIP{}, err
	}
	phones, err := c.read(ctx, "voipVpPhyinterface_lua.lua")
	if err != nil {
		return VoIP{}, err
	}
	voip := VoIP{Lines: []VoIPLine{}, Phones: []VoIPPhone{}}
	for _, l := range lines["OBJ_VOIPVPLINE_ID"] {
		voip.Lines = append(voip.Lines, VoIPLine{
			ID:     strings.TrimPrefix(lastPart(l["_InstID"]), "VL"),
			Number: l["DirectoryNumber"],
			Status: meaning(l["VoIPRegStatus"], "inactive", "registering", "failed", "registered"),
		})
	}
	for _, p := range phones["OBJ_VOIPVPPHYINTERFACE_ID"] {
		voip.Phones = append(voip.Phones, VoIPPhone{
			ID: strings.TrimPrefix(lastPart(p["_InstID"]), "VY"),
			Status: meaning(p["LanPortStatus"],
				"idle", "off hook", "dialing", "in call", "release", "dialing", "ringing", "ring back"),
		})
	}
	return voip, nil
}
