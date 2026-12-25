package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) wifiCommand() *cobra.Command {
	return groupCommand("wifi", "List and change WiFi networks",
		a.wifiListCommand(), a.wifiSwitchCommand("on", true), a.wifiSwitchCommand("off", false), a.wifiSetCommand(),
		a.wifiClientCommand(), a.wifiRadioCommand(), a.wifiAccessCommand(), a.wifiMeshCommand(),
		a.wifiMLOCommand(), a.wifiWPSCommand())
}

func (a *app) wifiListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List WiFi networks and their status",
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			var networks []f8748q.WiFi
			err := a.session(cmd, func(ctx context.Context, c routerClient) (err error) {
				networks, err = c.ListWiFi(ctx)
				return err
			})
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(a.out, networks)
			}
			if err := printWiFi(a.out, networks); err != nil {
				return err
			}
			a.warnLocked(networks)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func (a *app) wifiSwitchCommand(name string, enabled bool) *cobra.Command {
	return &cobra.Command{
		Use:   name + " ID",
		Short: "Turn a WiFi network " + name,
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.updateWiFi(cmd, args[0], f8748q.WiFiUpdate{Enabled: &enabled})
		},
	}
}

func (a *app) wifiSetCommand() *cobra.Command {
	var (
		enabled, hidden, isolated, fromStdin bool
		ssid, security                       string
		maxClients                           int
		password                             secretFlag
	)
	cmd := &cobra.Command{
		Use:   "set ID",
		Short: "Change a WiFi network",
		Example: `  ` + appName + ` wifi set AP3 --ssid "Guests" --wifi-password="new password"
  ` + appName + ` wifi set AP3 --wifi-password      # asks for it, twice
  ` + appName + ` wifi set AP3 --enabled=false
  ` + appName + ` wifi set AP3 --hidden --max-clients 10
  ` + appName + ` wifi set AP3 --security wpa2+wpa3`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var update f8748q.WiFiUpdate
			if cmd.Flags().Changed("enabled") {
				update.Enabled = &enabled
			}
			if cmd.Flags().Changed("ssid") {
				update.SSID = &ssid
			}
			if cmd.Flags().Changed("hidden") {
				update.Hidden = &hidden
			}
			if cmd.Flags().Changed("isolated") {
				update.Isolated = &isolated
			}
			if cmd.Flags().Changed("max-clients") {
				update.MaxClients = &maxClients
			}
			if cmd.Flags().Changed("security") {
				update.Security = &security
			}
			if password.set || fromStdin {
				value, err := a.wifiPassword(cmd.Context(), password, fromStdin)
				if err != nil {
					return fmt.Errorf("WiFi password: %w", err)
				}
				update.Password = &value
			}
			return a.updateWiFi(cmd, args[0], update)
		},
	}
	flags := cmd.Flags()
	flags.BoolVar(&enabled, "enabled", false, "turn the network on or off")
	flags.StringVar(&ssid, "ssid", "", "network name")
	flags.BoolVar(&hidden, "hidden", false, "don't broadcast the network name")
	flags.BoolVar(&isolated, "isolated", false, "stop devices on this network from reaching each other")
	flags.IntVar(&maxClients, "max-clients", 0, "how many devices can connect, 1 to 32")
	flags.StringVar(&security, "security", "", "one of "+strings.Join(f8748q.SecurityNames(), ", "))
	addSecretFlag(flags, &password, "wifi-password", "", "WiFi password as --wifi-password=VALUE; without a value, ask for it")
	flags.BoolVar(&fromStdin, "wifi-password-stdin", false, "read the WiFi password from standard input")
	cmd.MarkFlagsMutuallyExclusive("wifi-password", "wifi-password-stdin")
	return cmd
}

func (a *app) wifiPassword(ctx context.Context, flag secretFlag, fromStdin bool) (string, error) {
	if fromStdin {
		if a.login.passwordStdin {
			return "", errors.New("only one password can come from standard input")
		}
		return readSecret(a.in)
	}
	if !flag.ask {
		return flag.value, nil
	}
	first, err := a.prompt(ctx, "New WiFi password")
	if err != nil {
		return "", err
	}
	second, err := a.prompt(ctx, "Repeat new WiFi password")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("the two entries differ")
	}
	return first, nil
}

// updateWiFi checks the input first, so that mistakes don't cost a login.
func (a *app) updateWiFi(cmd *cobra.Command, id string, update f8748q.WiFiUpdate) error {
	id, err := f8748q.ParseWiFiID(id)
	if err != nil {
		return err
	}
	if err := update.Validate(); err != nil {
		return err
	}
	err = a.session(cmd, func(ctx context.Context, c routerClient) error {
		return c.UpdateWiFi(ctx, id, update)
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, id, "updated")
	return err
}

// warnLocked explains why some networks can't be changed.
func (a *app) warnLocked(networks []f8748q.WiFi) {
	locked := map[string][]string{}
	for _, n := range networks {
		if n.LockedBy != "" {
			locked[n.LockedBy] = append(locked[n.LockedBy], n.ID)
		}
	}
	tips := []struct{ feature, tip string }{
		{f8748q.BandSteering, "they take their name and password from AP1, so change that one. The router's web pages have no switch for band steering. Without it, the router would no longer move devices to the best band, and each network would have its own name and password"},
		{f8748q.MLO, "MLO can be turned off in the router's web pages. Without it, WiFi 7 devices use one band at a time"},
	}
	for _, t := range tips {
		if ids := locked[t.feature]; ids != nil {
			a.log.Warn("some networks can't be changed while "+t.feature+" is on", "ids", strings.Join(ids, ","), "tip", t.tip)
		}
	}
}

func printWiFi(out io.Writer, networks []f8748q.WiFi) error {
	var rows [][]string
	for _, n := range networks {
		status := "off"
		if n.Enabled {
			status = "on"
			if !n.RadioOn {
				status = "radio off"
			}
		}
		channel := fmt.Sprint(n.Channel)
		if n.AutoChannel {
			channel += " (auto)"
		}
		modifiable := "yes"
		if n.LockedBy != "" {
			modifiable = "no (" + n.LockedBy + ")"
		}
		rows = append(rows, []string{n.ID, n.SSID, status, n.Band, channel, n.Width, n.Standard, fmt.Sprint(n.Clients), n.Security, modifiable})
	}
	return printTable(out, []string{"ID", "SSID", "STATUS", "BAND", "CHANNEL", "WIDTH", "STANDARD", "CLIENTS", "SECURITY", "MODIFIABLE"}, rows)
}
