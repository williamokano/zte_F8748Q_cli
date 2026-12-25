package main

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) dnsCommand() *cobra.Command {
	return groupCommand("dns", "Work with DNS",
		groupCommand("host", "Work with names in the local network",
			viewCommand(a, "list", "List names in the local network", routerClient.ListDNSHosts, func(hosts []f8748q.DNSHost) error {
				var rows [][]string
				for _, h := range hosts {
					rows = append(rows, []string{h.ID, h.Name, h.IP})
				}
				return printTable(a.out, []string{"ID", "NAME", "IP"}, rows)
			}),
			a.dnsHostAddCommand(), a.dnsHostRemoveCommand()))
}

func (a *app) dnsHostAddCommand() *cobra.Command {
	var host f8748q.DNSHost
	cmd := &cobra.Command{
		Use:     "add",
		Short:   "Give an address a name in the local network",
		Example: "  " + appName + " dns host add --name nas.home --ip 192.168.1.30",
		Args:    exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := host.Validate(); err != nil {
				return err
			}
			return a.changeDNSHost(cmd, "added", func(ctx context.Context, c routerClient) (f8748q.DNSHost, error) {
				return c.AddDNSHost(ctx, host)
			})
		},
	}
	cmd.Flags().StringVar(&host.Name, "name", "", "host name, such as nas or nas.home")
	cmd.Flags().StringVar(&host.IP, "ip", "", "IPv4 address that the name stands for")
	for _, name := range []string{"name", "ip"} {
		if err := cmd.MarkFlagRequired(name); err != nil {
			panic(err) // only if the flag doesn't exist
		}
	}
	return cmd
}

func (a *app) dnsHostRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "remove ID",
		Short: "Remove a name from the local network",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParseDNSHostID(args[0])
			if err != nil {
				return err
			}
			return a.changeDNSHost(cmd, "removed", func(ctx context.Context, c routerClient) (f8748q.DNSHost, error) {
				return c.RemoveDNSHost(ctx, id)
			})
		},
	}
}

func (a *app) changeDNSHost(cmd *cobra.Command, done string, change func(context.Context, routerClient) (f8748q.DNSHost, error)) error {
	return changeItem(a, cmd, done, change, func(h f8748q.DNSHost) (string, string) { return h.ID, h.Name })
}
