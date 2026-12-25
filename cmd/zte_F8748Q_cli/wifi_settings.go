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
		}),
		a.wifiRadioSetCommand(), a.wifiRadioSwitchCommand("on", true), a.wifiRadioSwitchCommand("off", false))
}

func (a *app) wifiRadioSetCommand() *cobra.Command {
	var (
		channel, width string
		power          int
	)
	cmd := &cobra.Command{
		Use:   "set ID",
		Short: "Change the settings of a band",
		Long: `Change the settings of a band. This affects all its networks, and disconnects
their devices for a moment. At 5 GHz, channels 52 to 144 are shared with radar: the
router must listen first, so the band can stay off for minutes. A width of 160 MHz
uses some of them too, whatever the channel.`,
		Example: `  ` + appName + ` wifi radio set RD1 --channel 6 --width 20
  ` + appName + ` wifi radio set RD2 --channel auto --power 80`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var update f8748q.RadioUpdate
			for _, f := range []struct {
				name, text string
				value      **int
			}{{"channel", channel, &update.Channel}, {"width", width, &update.Width}} {
				if !cmd.Flags().Changed(f.name) {
					continue
				}
				n := 0
				if f.text != "auto" {
					var err error
					if n, err = strconv.Atoi(f.text); err != nil || n <= 0 {
						return fmt.Errorf("%s must be a number or auto", f.name)
					}
				}
				*f.value = &n
			}
			if cmd.Flags().Changed("power") {
				update.Power = &power
			}
			if err := update.Validate(); err != nil {
				return err
			}
			return a.changeRadio(cmd, args[0], func(ctx context.Context, c routerClient, id string) error {
				return c.UpdateRadio(ctx, id, update)
			})
		},
	}
	cmd.Flags().StringVar(&channel, "channel", "", "channel number, or auto")
	cmd.Flags().StringVar(&width, "width", "", "20, 40, 80, 160 or 320 MHz, or auto")
	cmd.Flags().IntVar(&power, "power", 0, "20, 40, 60, 80 or 100 percent")
	return cmd
}

func (a *app) wifiRadioSwitchCommand(name string, enabled bool) *cobra.Command {
	return &cobra.Command{
		Use:   name + " ID",
		Short: "Turn a band " + name + ", with all its networks",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.changeRadio(cmd, args[0], func(ctx context.Context, c routerClient, id string) error {
				return c.SwitchRadio(ctx, id, enabled)
			})
		},
	}
}

func (a *app) changeRadio(cmd *cobra.Command, id string, change func(context.Context, routerClient, string) error) error {
	id, err := f8748q.ParseRadioID(id)
	if err != nil {
		return err
	}
	err = a.session(cmd, func(ctx context.Context, c routerClient) error { return change(ctx, c, id) })
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, id, "updated")
	return err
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
		}),
		a.wifiAccessSetCommand(), a.wifiAccessAddCommand(), a.wifiAccessRemoveCommand())
}

func (a *app) wifiAccessSetCommand() *cobra.Command {
	var (
		mode  string
		force bool
	)
	cmd := &cobra.Command{
		Use:   "set ID",
		Short: "Choose what the rules of a network do",
		Long: `Choose what the rules of a network do:
  off    ignore them, so every device can join
  block  refuse the listed devices
  allow  refuse all devices that are not listed`,
		Example: "  " + appName + " wifi access set AP3 --mode block",
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParseWiFiID(args[0])
			if err != nil {
				return err
			}
			if err := f8748q.ValidateAccessMode(mode); err != nil {
				return err
			}
			err = a.session(cmd, func(ctx context.Context, c routerClient) error {
				return c.SetWiFiAccessMode(ctx, id, mode, force)
			})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(a.out, id, "updated")
			return err
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "", "off, block or allow")
	cmd.Flags().BoolVar(&force, "force", false, "allow only listed devices, even if that cuts off connected ones")
	requireFlags(cmd, "mode")
	return cmd
}

func (a *app) wifiAccessAddCommand() *cobra.Command {
	var rule f8748q.WiFiAccessRule
	cmd := &cobra.Command{
		Use:     "add ID",
		Short:   "Add a device to the list of a network",
		Example: "  " + appName + " wifi access add AP3 --name tablet --mac 00:00:5e:00:53:30",
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParseWiFiID(args[0])
			if err != nil {
				return err
			}
			if err := rule.Validate(); err != nil {
				return err
			}
			return a.changeAccessRule(cmd, "added", func(ctx context.Context, c routerClient) (f8748q.WiFiAccessRule, error) {
				return c.AddWiFiAccessRule(ctx, id, rule)
			})
		},
	}
	cmd.Flags().StringVar(&rule.Name, "name", "", "name of the rule")
	cmd.Flags().StringVar(&rule.MAC, "mac", "", "MAC address of the device")
	requireFlags(cmd, "name", "mac")
	return cmd
}

func (a *app) wifiAccessRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "remove RULE",
		Short: "Remove a device from the list of a network",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.changeAccessRule(cmd, "removed", func(ctx context.Context, c routerClient) (f8748q.WiFiAccessRule, error) {
				return c.RemoveWiFiAccessRule(ctx, args[0])
			})
		},
	}
}

func (a *app) changeAccessRule(cmd *cobra.Command, done string, change func(context.Context, routerClient) (f8748q.WiFiAccessRule, error)) error {
	return changeItem(a, cmd, done, change, func(r f8748q.WiFiAccessRule) (string, string) { return r.ID, r.Name })
}

func requireFlags(cmd *cobra.Command, names ...string) {
	for _, name := range names {
		if err := cmd.MarkFlagRequired(name); err != nil {
			panic(err) // only if the flag doesn't exist
		}
	}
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
