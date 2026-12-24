package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) wifiCommand() *cobra.Command {
	return groupCommand("wifi", "List and change WiFi networks",
		a.wifiListCommand(), a.wifiSwitchCommand("on", true), a.wifiSwitchCommand("off", false), a.wifiSetCommand())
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
				encoder := json.NewEncoder(a.out)
				encoder.SetIndent("", "  ")
				return encoder.Encode(networks)
			}
			return printWiFi(a.out, networks)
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
		enabled, fromStdin bool
		ssid               string
		password           secretFlag
	)
	cmd := &cobra.Command{
		Use:   "set ID",
		Short: "Change a WiFi network",
		Example: `  ` + appName + ` wifi set AP3 --ssid "Guests" --wifi-password="new password"
  ` + appName + ` wifi set AP3 --wifi-password      # asks for it, twice
  ` + appName + ` wifi set AP3 --enabled=false`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var update f8748q.WiFiUpdate
			if cmd.Flags().Changed("enabled") {
				update.Enabled = &enabled
			}
			if cmd.Flags().Changed("ssid") {
				update.SSID = &ssid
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

func printWiFi(out io.Writer, networks []f8748q.WiFi) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSSID\tSTATUS\tBAND\tCHANNEL\tWIDTH\tSTANDARD\tCLIENTS\tSECURITY")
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
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\n",
			n.ID, n.SSID, status, n.Band, channel, n.Width, n.Standard, n.Clients, n.Security)
	}
	return w.Flush()
}
