package f8748q

import (
	"context"
	"errors"
	"slices"
)

// Device identifies the router and its firmware.
type Device struct {
	Model    string `json:"model"`
	Hardware string `json:"hardware"`
	Firmware string `json:"firmware"`
}

// tested lists what this package was tried on, for real. Keep the table in
// README.md in step.
var tested = []Device{
	{Model: "F8748Q", Hardware: "V2.0", Firmware: "V2.0.10P1N6B"},
}

// Tested reports whether this package was tried on exactly this device. On any
// other, requests may fail or behave differently.
func (d Device) Tested() bool { return slices.Contains(tested, d) }

// Device reads the router's model and versions.
func (c *Client) Device(ctx context.Context) (Device, error) {
	device, _, err := c.device(ctx)
	return device, err
}

// device also returns the rest of the status page.
func (c *Client) device(ctx context.Context) (Device, objects, error) {
	if _, err := c.openPage(ctx, "statusMgr"); err != nil {
		return Device{}, nil, err
	}
	status, err := c.read(ctx, "devmgr_statusmgr_lua.lua")
	if err != nil {
		return Device{}, nil, err
	}
	info := status.find("OBJ_DEVINFO_ID", "IGD")
	if info["SoftwareVer"] == "" {
		return Device{}, nil, errors.New("router did not report its firmware version")
	}
	return Device{Model: info["ModelName"], Hardware: info["HardwareVer"], Firmware: info["SoftwareVer"]}, status, nil
}
