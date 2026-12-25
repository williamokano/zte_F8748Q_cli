package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) firewallCommand() *cobra.Command {
	return groupCommand("firewall", "Work with the firewall",
		viewCommand(a, "show", "Show the general firewall settings", routerClient.Firewall, func(f f8748q.Firewall) error {
			return printDetails(a.out, [][]string{
				{"Status", onOff(f.Enabled)}, {"Level", f.Level}, {"DoS protection", onOff(f.DoSProtection)},
			})
		}),
		groupCommand("filter", "Work with IP, MAC and URL filters",
			viewCommand(a, "list", "List the filters", routerClient.Filters, a.printFilters)))
}

func (a *app) printFilters(f f8748q.Filters) error {
	err := printDetails(a.out, [][]string{
		{"MAC filter", onOff(f.MAC.Enabled), "mode: " + f.MAC.Mode},
		{"URL filter", onOff(f.URL.Enabled), "mode: " + f.URL.Mode},
	})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(a.out); err != nil {
		return err
	}
	var rows [][]string
	for _, r := range f.IP {
		rows = append(rows, []string{"ip", r.ID, r.Name, onOff(r.Enabled), r.Action, r.Source + " to " + r.Destination + ", protocol " + r.Protocol})
	}
	for _, r := range f.MAC.Rules {
		rows = append(rows, []string{"mac", r.ID, r.Name, onOff(f.MAC.Enabled), f.MAC.Mode, r.Match})
	}
	for _, r := range f.URL.Rules {
		rows = append(rows, []string{"url", r.ID, r.Name, onOff(f.URL.Enabled), f.URL.Mode, r.Match})
	}
	return printTable(a.out, []string{"TYPE", "ID", "NAME", "STATUS", "ACTION", "MATCHES"}, rows)
}

func (a *app) dmzCommand() *cobra.Command {
	return groupCommand("dmz", "Work with the DMZ, which exposes a device to the internet",
		viewCommand(a, "show", "Show the DMZ settings", routerClient.DMZ, func(d f8748q.DMZ) error {
			return printDetails(a.out, [][]string{{"Status", onOff(d.Enabled)}, {"Target", d.Target}})
		}))
}

func (a *app) upnpCommand() *cobra.Command {
	return groupCommand("upnp", "Work with UPnP, which lets devices open ports by themselves",
		viewCommand(a, "show", "Show whether UPnP is on", routerClient.UPnP, a.printSwitch))
}

func (a *app) printSwitch(s f8748q.Switch) error {
	return printDetails(a.out, [][]string{{"Status", onOff(s.Enabled)}})
}

func (a *app) portForwardCommand() *cobra.Command {
	return groupCommand("port-forward", "Work with ports opened to the internet",
		viewCommand(a, "list", "List the port forwarding rules", routerClient.ListPortForwards, func(rules []f8748q.PortForward) error {
			var rows [][]string
			for _, r := range rules {
				source := r.SourceFirst
				if r.SourceLast != "" && r.SourceLast != source {
					source += "-" + r.SourceLast
				}
				if source == "" {
					source = "anywhere"
				}
				rows = append(rows, []string{r.ID, r.Name, onOff(r.Enabled), r.Protocol, portRange(r.ExternalFirst, r.ExternalLast),
					r.Target, portRange(r.InternalFirst, r.InternalLast), source})
			}
			return printTable(a.out, []string{"ID", "NAME", "STATUS", "PROTOCOL", "EXTERNAL PORT", "TARGET", "INTERNAL PORT", "SOURCE"}, rows)
		}))
}

func portRange(first, last int64) string {
	if last <= first {
		return fmt.Sprint(first)
	}
	return fmt.Sprintf("%d-%d", first, last)
}

func (a *app) dnsCommand() *cobra.Command {
	return groupCommand("dns", "Work with DNS",
		groupCommand("host", "Work with names in the local network",
			viewCommand(a, "list", "List names in the local network", routerClient.ListDNSHosts, func(hosts []f8748q.DNSHost) error {
				var rows [][]string
				for _, h := range hosts {
					rows = append(rows, []string{h.ID, h.Name, h.IP})
				}
				return printTable(a.out, []string{"ID", "NAME", "IP"}, rows)
			})))
}
