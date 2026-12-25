package main

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) wifiClientCommand() *cobra.Command {
	return groupCommand("client", "Work with devices connected over WiFi", a.wifiClientListCommand(), a.wifiClientCountCommand())
}

func (a *app) wifiClientListCommand() *cobra.Command {
	var asJSON, all bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List devices connected over WiFi",
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			clients, err := a.wifiClients(cmd, all)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(a.out, clients)
			}
			return a.printWiFiClients(clients, all)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	cmd.Flags().BoolVar(&all, "all", false, "also list devices that are gone, but still have an address in the router's DHCP table")
	return cmd
}

func (a *app) wifiClients(cmd *cobra.Command, all bool) (clients []f8748q.WiFiClient, err error) {
	err = a.session(cmd, func(ctx context.Context, c routerClient) (err error) {
		if all {
			clients, err = c.ListAllWiFiClients(ctx)
		} else {
			clients, err = c.ListWiFiClients(ctx)
		}
		return err
	})
	return clients, err
}

func (a *app) printWiFiClients(clients []f8748q.WiFiClient, all bool) error {
	header := []string{"NAME", "IP", "MAC", "MAC TYPE", "SSID", "BAND", "MODE", "SIGNAL", "RX/TX MBPS", "CONNECTED"}
	if all {
		header = append(header, "LEASE LEFT")
	}
	var rows [][]string
	online := 0
	for _, c := range clients {
		macType := "factory"
		if c.PrivateMAC {
			macType = "private"
		}
		var signal, rate, connected string
		if c.Online {
			online++
			signal = fmt.Sprintf("%d dBm", c.Signal)
			rate = fmt.Sprintf("%d/%d", c.RxRate/1000, c.TxRate/1000)
			connected = formatSeconds(c.Connected)
		}
		row := []string{c.Name, c.IP, c.MAC, macType, c.SSID, c.Band, c.Mode, signal, rate, connected}
		if all {
			row = append(row, formatLease(c.Lease))
		}
		rows = append(rows, row)
	}
	if err := printTable(a.out, header, rows); err != nil {
		return err
	}
	total := fmt.Sprintf("%d connected", online)
	if all {
		total += fmt.Sprintf(", %d not connected", len(clients)-online)
	}
	_, err := fmt.Fprintln(a.out, "\n"+total)
	return err
}

func formatLease(seconds *int64) string {
	switch {
	case seconds == nil:
		return ""
	case *seconds < 0:
		return "never ends"
	}
	return formatSeconds(*seconds)
}

type networkCount struct {
	ID           string `json:"id"`
	SSID         string `json:"ssid"`
	Band         string `json:"band"`
	Connected    int    `json:"connected"`
	NotConnected int    `json:"not_connected"`
}

type clientCount struct {
	Connected    int            `json:"connected"`
	NotConnected int            `json:"not_connected"`
	Networks     []networkCount `json:"networks"`
}

func (a *app) wifiClientCountCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "count",
		Short: "Count WiFi devices per network, connected or recently gone",
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			clients, err := a.wifiClients(cmd, true)
			if err != nil {
				return err
			}
			count := countClients(clients)
			if asJSON {
				return printJSON(a.out, count)
			}
			var rows [][]string
			for _, n := range count.Networks {
				rows = append(rows, []string{n.ID, n.SSID, n.Band, strconv.Itoa(n.Connected), strconv.Itoa(n.NotConnected)})
			}
			rows = append(rows, []string{"TOTAL", "", "", strconv.Itoa(count.Connected), strconv.Itoa(count.NotConnected)})
			return printTable(a.out, []string{"ID", "SSID", "BAND", "CONNECTED", "NOT CONNECTED"}, rows)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func countClients(clients []f8748q.WiFiClient) clientCount {
	count := clientCount{Networks: []networkCount{}}
	for _, c := range clients {
		i := slices.IndexFunc(count.Networks, func(n networkCount) bool { return n.ID == c.WiFiID })
		if i < 0 {
			i = len(count.Networks)
			count.Networks = append(count.Networks, networkCount{ID: c.WiFiID, SSID: c.SSID, Band: c.Band})
		}
		if c.Online {
			count.Connected++
			count.Networks[i].Connected++
		} else {
			count.NotConnected++
			count.Networks[i].NotConnected++
		}
	}
	slot := func(id string) int {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "AP"))
		return n
	}
	slices.SortFunc(count.Networks, func(x, y networkCount) int { return cmp.Compare(slot(x.ID), slot(y.ID)) })
	return count
}
