package main

import (
	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) dhcpCommand() *cobra.Command {
	return groupCommand("dhcp", "Work with the addresses the router gives to devices",
		groupCommand("lease", "Work with addresses in use", a.dhcpLeaseListCommand()))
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
