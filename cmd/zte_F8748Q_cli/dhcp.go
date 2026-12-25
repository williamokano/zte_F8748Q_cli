package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) dhcpCommand() *cobra.Command {
	return groupCommand("dhcp", "Work with the addresses the router gives to devices",
		a.dhcpShowCommand(), a.dhcpSetCommand(),
		groupCommand("lease", "Work with addresses in use", a.dhcpLeaseListCommand()),
		groupCommand("reservation", "Work with fixed addresses", a.dhcpReservationListCommand(),
			a.dhcpReservationAddCommand(), a.dhcpReservationSetCommand(), a.dhcpReservationRemoveCommand()))
}

func (a *app) dhcpLeaseListCommand() *cobra.Command {
	return viewCommand(a, "list", "List addresses given to devices, wired and WiFi", routerClient.ListLeases,
		func(leases []f8748q.Lease) error {
			var rows [][]string
			for _, l := range leases {
				rows = append(rows, []string{l.Name, l.IP, l.MAC, macType(l.PrivateMAC), l.Port, formatLease(l.Left)})
			}
			return printTable(a.out, []string{"NAME", "IP", "MAC", "MAC TYPE", "PORT", "LEASE LEFT"}, rows)
		})
}

func (a *app) dhcpShowCommand() *cobra.Command {
	return viewCommand(a, "show", "Show the DHCP settings", routerClient.DHCP, a.printDHCP)
}

func (a *app) printDHCP(d f8748q.DHCP) error {
	lease := "never ends"
	if d.Lease >= 0 {
		lease = formatSeconds(d.Lease)
	}
	return printDetails(a.out, [][]string{
		{"Status", onOff(d.Enabled)},
		{"Router", d.RouterIP},
		{"Netmask", d.Netmask},
		{"Range", d.First + " to " + d.Last},
		{"Lease time", lease},
		{"DNS", strings.Join(d.DNS, ", ")},
		{"Domain", d.Domain},
	})
}

func (a *app) dhcpSetCommand() *cobra.Command {
	var addresses, lease, domain string
	var dns []string
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Change the DHCP settings",
		Long:  "Change the DHCP settings, then show them. Settings without a flag stay as they are.",
		Example: "  " + appName + " dhcp set --range 192.168.1.20-192.168.1.200 --lease-time 12h\n" +
			"  " + appName + " dhcp set --dns 192.168.1.1,192.168.1.30 --domain home",
		Args: exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			var update f8748q.DHCPUpdate
			if cmd.Flags().Changed("range") {
				first, last, found := strings.Cut(addresses, "-")
				if !found {
					return errors.New("--range: expected the first and last address, such as 192.168.1.20-192.168.1.200")
				}
				update.Range = &f8748q.AddressRange{First: first, Last: last}
			}
			if cmd.Flags().Changed("lease-time") {
				seconds, err := parseLeaseTime(lease)
				if err != nil {
					return fmt.Errorf("--lease-time: %w", err)
				}
				update.Lease = &seconds
			}
			if cmd.Flags().Changed("dns") {
				update.DNS = append([]string{}, dns...)
			}
			if cmd.Flags().Changed("domain") {
				update.Domain = &domain
			}
			if err := update.Validate(); err != nil {
				return err
			}
			var settings f8748q.DHCP
			err := a.session(cmd, func(ctx context.Context, c routerClient) (err error) {
				settings, err = c.UpdateDHCP(ctx, update)
				return err
			})
			if err != nil {
				return err
			}
			return a.printDHCP(settings)
		},
	}
	cmd.Flags().StringVar(&addresses, "range", "", "first and last address to give out, joined by a hyphen")
	cmd.Flags().StringVar(&lease, "lease-time", "", "how long a device keeps its address, such as 12h or 7d, or never for no end")
	cmd.Flags().StringSliceVar(&dns, "dns", nil, "one or two DNS servers for devices to use, joined by a comma")
	cmd.Flags().StringVar(&domain, "domain", "", "domain name of the local network")
	return cmd
}

// parseLeaseTime returns seconds, or -1 for never. It also reads days, which
// Go's durations lack.
func parseLeaseTime(text string) (int64, error) {
	if text == "never" {
		return -1, nil
	}
	expected := errors.New("expected a time such as 45m, 12h, 7d or 1d12h, or never")
	var total time.Duration
	if days, rest, found := strings.Cut(text, "d"); found {
		n, err := strconv.ParseUint(days, 10, 16)
		if err != nil {
			return 0, expected
		}
		if total, text = time.Duration(n)*24*time.Hour, rest; rest == "" {
			text = "0s"
		}
	}
	d, err := time.ParseDuration(text)
	if err != nil || d < 0 || d%time.Second != 0 {
		return 0, expected
	}
	return int64((total + d) / time.Second), nil
}

func (a *app) dhcpReservationListCommand() *cobra.Command {
	return viewCommand(a, "list", "List fixed addresses", routerClient.ListReservations, func(list []f8748q.Reservation) error {
		var rows [][]string
		for _, r := range list {
			rows = append(rows, []string{r.ID, r.Name, r.MAC, r.IP})
		}
		return printTable(a.out, []string{"ID", "NAME", "MAC", "IP"}, rows)
	})
}

func (a *app) dhcpReservationAddCommand() *cobra.Command {
	var r f8748q.Reservation
	cmd := &cobra.Command{
		Use:     "add",
		Short:   "Always give a device the same address",
		Example: "  " + appName + " dhcp reservation add --name printer --mac 00:00:5e:00:53:30 --ip 192.168.1.30",
		Args:    exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := r.Validate(); err != nil {
				return err
			}
			return a.changeReservation(cmd, "added", func(ctx context.Context, c routerClient) (f8748q.Reservation, error) {
				return c.AddReservation(ctx, r)
			})
		},
	}
	reservationFlags(cmd.Flags(), &r)
	for _, name := range []string{"name", "mac", "ip"} {
		if err := cmd.MarkFlagRequired(name); err != nil {
			panic(err) // only if the flag doesn't exist
		}
	}
	return cmd
}

func (a *app) dhcpReservationSetCommand() *cobra.Command {
	var r f8748q.Reservation
	cmd := &cobra.Command{
		Use:     "set ID",
		Short:   "Change or rename a fixed address",
		Long:    "Change or rename a fixed address. Settings without a flag stay as they are.",
		Example: "  " + appName + " dhcp reservation set Bd1 --ip 192.168.1.31",
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParseReservationID(args[0])
			if err != nil {
				return err
			}
			var update f8748q.ReservationUpdate
			if cmd.Flags().Changed("name") {
				update.Name = &r.Name
			}
			if cmd.Flags().Changed("mac") {
				update.MAC = &r.MAC
			}
			if cmd.Flags().Changed("ip") {
				update.IP = &r.IP
			}
			if err := update.Validate(); err != nil {
				return err
			}
			return a.changeReservation(cmd, "updated", func(ctx context.Context, c routerClient) (f8748q.Reservation, error) {
				return c.UpdateReservation(ctx, id, update)
			})
		},
	}
	reservationFlags(cmd.Flags(), &r)
	return cmd
}

func (a *app) dhcpReservationRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "remove ID",
		Short: "Remove a fixed address",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParseReservationID(args[0])
			if err != nil {
				return err
			}
			return a.changeReservation(cmd, "removed", func(ctx context.Context, c routerClient) (f8748q.Reservation, error) {
				return c.RemoveReservation(ctx, id)
			})
		},
	}
}

func reservationFlags(flags *pflag.FlagSet, r *f8748q.Reservation) {
	flags.StringVar(&r.Name, "name", "", "name of the reservation, up to 30 characters")
	flags.StringVar(&r.MAC, "mac", "", "MAC address of the device")
	flags.StringVar(&r.IP, "ip", "", "IPv4 address to give it")
}

func (a *app) changeReservation(cmd *cobra.Command, done string, change func(context.Context, routerClient) (f8748q.Reservation, error)) error {
	return changeItem(a, cmd, done, change, func(r f8748q.Reservation) (string, string) { return r.ID, r.Name })
}
