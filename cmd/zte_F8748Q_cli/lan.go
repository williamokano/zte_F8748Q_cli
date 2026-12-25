package main

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) lanCommand() *cobra.Command {
	return groupCommand("lan", "Work with the wired network",
		groupCommand("client", "Work with devices connected by cable", a.lanClientListCommand(), a.lanClientCountCommand()),
		groupCommand("port", "Work with the network sockets", a.lanPortListCommand()),
		groupCommand("mac", "Work with the MAC address table", a.lanMACListCommand()))
}

func (a *app) lanClientListCommand() *cobra.Command {
	var all bool
	cmd := viewCommand(a, "list", "List devices connected by cable",
		func(c routerClient, ctx context.Context) ([]f8748q.LANClient, error) {
			if all {
				return c.ListAllLANClients(ctx)
			}
			return c.ListLANClients(ctx)
		},
		func(clients []f8748q.LANClient) error {
			header := []string{"NAME", "IP", "MAC", "MAC TYPE", "PORT"}
			if all {
				header = append(header, "CONNECTED", "LEASE LEFT")
			}
			var rows [][]string
			online := 0
			for _, c := range clients {
				if c.Online {
					online++
				}
				row := []string{c.Name, c.IP, c.MAC, macType(c.PrivateMAC), c.Port}
				if all {
					row = append(row, yesNo(c.Online), formatLease(c.Lease))
				}
				rows = append(rows, row)
			}
			if err := printTable(a.out, header, rows); err != nil {
				return err
			}
			return a.printTotal(online, len(clients), all)
		})
	cmd.Flags().BoolVar(&all, "all", false, "also list devices that are gone, but still have an address in the router's DHCP table")
	return cmd
}

type portCount struct {
	Port         string `json:"port"`
	Connected    int    `json:"connected"`
	NotConnected int    `json:"not_connected"`
}

type lanClientCount struct {
	Connected    int         `json:"connected"`
	NotConnected int         `json:"not_connected"`
	Ports        []portCount `json:"ports"`
}

func (a *app) lanClientCountCommand() *cobra.Command {
	return viewCommand(a, "count", "Count wired devices per port, connected or recently gone",
		func(c routerClient, ctx context.Context) (lanClientCount, error) {
			clients, err := c.ListAllLANClients(ctx)
			return countLANClients(clients), err
		},
		func(count lanClientCount) error {
			var rows [][]string
			for _, p := range count.Ports {
				rows = append(rows, []string{p.Port, strconv.Itoa(p.Connected), strconv.Itoa(p.NotConnected)})
			}
			rows = append(rows, []string{"TOTAL", strconv.Itoa(count.Connected), strconv.Itoa(count.NotConnected)})
			return printTable(a.out, []string{"PORT", "CONNECTED", "NOT CONNECTED"}, rows)
		})
}

func countLANClients(clients []f8748q.LANClient) lanClientCount {
	count := lanClientCount{Ports: []portCount{}}
	for _, c := range clients {
		i := slices.IndexFunc(count.Ports, func(p portCount) bool { return p.Port == c.Port })
		if i < 0 {
			i = len(count.Ports)
			count.Ports = append(count.Ports, portCount{Port: c.Port})
		}
		if c.Online {
			count.Connected++
			count.Ports[i].Connected++
		} else {
			count.NotConnected++
			count.Ports[i].NotConnected++
		}
	}
	slices.SortFunc(count.Ports, func(x, y portCount) int { return cmp.Compare(x.Port, y.Port) })
	return count
}

func (a *app) lanPortListCommand() *cobra.Command {
	return viewCommand(a, "list", "List the network sockets", routerClient.ListLANPorts, func(ports []f8748q.LANPort) error {
		var rows [][]string
		for _, p := range ports {
			speed := ""
			if p.Speed > 0 {
				speed = fmt.Sprintf("%d Mbps", p.Speed)
			}
			rows = append(rows, []string{p.ID, p.Status, speed, p.Duplex, formatBytes(p.RxBytes), formatBytes(p.TxBytes),
				fmt.Sprintf("%d/%d", p.RxErrors, p.TxErrors)})
		}
		return printTable(a.out, []string{"PORT", "STATUS", "SPEED", "DUPLEX", "RECEIVED", "SENT", "RX/TX ERRORS"}, rows)
	})
}

func (a *app) lanMACListCommand() *cobra.Command {
	return viewCommand(a, "list", "List MAC addresses the router has recently seen, wired and WiFi", routerClient.ListMACs,
		func(entries []f8748q.MACEntry) error {
			var rows [][]string
			for _, e := range entries {
				rows = append(rows, []string{e.MAC, macType(e.PrivateMAC), e.Port, formatSeconds(int64(e.Expires))})
			}
			return printTable(a.out, []string{"MAC", "MAC TYPE", "PORT", "EXPIRES IN"}, rows)
		})
}
