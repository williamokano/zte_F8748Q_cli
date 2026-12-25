package main

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) dhcpCommand() *cobra.Command {
	return groupCommand("dhcp", "Work with the addresses the router gives to devices",
		a.dhcpShowCommand(),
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
	return viewCommand(a, "show", "Show the DHCP settings", routerClient.DHCP, func(d f8748q.DHCP) error {
		return printDetails(a.out, [][]string{
			{"Status", onOff(d.Enabled)},
			{"Router", d.RouterIP},
			{"Netmask", d.Netmask},
			{"Range", d.First + " to " + d.Last},
			{"Lease time", formatSeconds(d.Lease)},
			{"DNS", strings.Join(d.DNS, ", ")},
			{"Domain", d.Domain},
		})
	})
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
