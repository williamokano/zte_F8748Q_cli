package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) dhcpCommand() *cobra.Command {
	return groupCommand("dhcp", "Work with the addresses the router gives to devices",
		a.dhcpShowCommand(),
		groupCommand("lease", "Work with addresses in use", a.dhcpLeaseListCommand()),
		groupCommand("reservation", "Work with fixed addresses", a.dhcpReservationListCommand()))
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
