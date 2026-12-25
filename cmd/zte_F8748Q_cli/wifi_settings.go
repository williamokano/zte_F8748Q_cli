package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) wifiRadioCommand() *cobra.Command {
	return groupCommand("radio", "Work with settings shared by all networks of a band",
		viewCommand(a, "list", "List the radios", routerClient.ListRadios, func(radios []f8748q.Radio) error {
			var rows [][]string
			for _, r := range radios {
				channel := ""
				if r.Channel > 0 {
					channel = strconv.FormatInt(r.Channel, 10)
				}
				if r.AutoChannel {
					channel += " (auto)"
				}
				rows = append(rows, []string{r.ID, r.Band, onOff(r.Enabled), channel, r.Width, r.MaxWidth, r.Standard, r.Power, r.Country})
			}
			return printTable(a.out, []string{"ID", "BAND", "STATUS", "CHANNEL", "WIDTH", "MAX WIDTH", "STANDARD", "POWER", "COUNTRY"}, rows)
		}))
}

func (a *app) wifiWPSCommand() *cobra.Command {
	return groupCommand("wps", "Work with WPS, which lets devices join without the password",
		viewCommand(a, "show", "Show whether WPS is on", routerClient.ListWPS, func(list []f8748q.WPS) error {
			var rows [][]string
			for _, w := range list {
				rows = append(rows, []string{w.WiFiID, onOff(w.Enabled), w.Mode})
			}
			return printTable(a.out, []string{"WIFI ID", "STATUS", "MODE"}, rows)
		}),
		a.wifiWPSSwitchCommand("on", true), a.wifiWPSSwitchCommand("off", false))
}

func (a *app) wifiWPSSwitchCommand(name string, enabled bool) *cobra.Command {
	return &cobra.Command{
		Use:   name + " ID",
		Short: "Turn WPS " + name + " for a network",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParseWiFiID(args[0])
			if err != nil {
				return err
			}
			err = a.session(cmd, func(ctx context.Context, c routerClient) error {
				return c.UpdateWPS(ctx, id, enabled)
			})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(a.out, id, "updated")
			return err
		},
	}
}

func (a *app) wifiAccessCommand() *cobra.Command {
	return groupCommand("access", "Work with lists of devices that may join or not",
		viewCommand(a, "list", "List the access mode and rules of each network", routerClient.ListWiFiAccess, func(list []f8748q.WiFiAccess) error {
			var rows [][]string
			for _, n := range list {
				if len(n.Rules) == 0 {
					rows = append(rows, []string{n.WiFiID, n.SSID, n.Mode, "", "", ""})
				}
				for _, r := range n.Rules {
					rows = append(rows, []string{n.WiFiID, n.SSID, n.Mode, r.ID, r.Name, r.MAC})
				}
			}
			return printTable(a.out, []string{"WIFI ID", "SSID", "MODE", "RULE", "NAME", "MAC"}, rows)
		}))
}

func (a *app) wifiMeshCommand() *cobra.Command {
	return groupCommand("mesh", "Work with mesh and roaming",
		viewCommand(a, "show", "Show the mesh and roaming settings", routerClient.Mesh, func(m f8748q.Mesh) error {
			return printDetails(a.out, [][]string{
				{"Status", onOff(m.Enabled)},
				{"Mode", m.Mode},
				{"Roaming limit 2.4 GHz", fmt.Sprintf("%d dBm", m.Limit24)},
				{"Roaming limit 5 GHz", fmt.Sprintf("%d dBm", m.Limit5)},
				{"Roaming limit 6 GHz", fmt.Sprintf("%d dBm", m.Limit6)},
				{"Roaming (802.11k/v)", onOff(m.Roaming)},
				{"Steering (802.11r)", onOff(m.FastSteering)},
				{"Device steering", onOff(m.Steering)},
			})
		}))
}

func (a *app) wifiMLOCommand() *cobra.Command {
	return groupCommand("mlo", "Work with MLO, which lets WiFi 7 devices use several bands at once",
		viewCommand(a, "show", "Show whether MLO is on", routerClient.MLO, a.printSwitch))
}
