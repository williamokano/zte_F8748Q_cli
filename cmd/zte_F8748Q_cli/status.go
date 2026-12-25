package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

func (a *app) systemCommand() *cobra.Command {
	return groupCommand("system", "Work with the router itself",
		viewCommand(a, "status", "Show versions, load, temperature and uptime", routerClient.System, func(s f8748q.System) error {
			var cores []string
			for _, load := range s.CPU {
				cores = append(cores, fmt.Sprintf("%d%%", load))
			}
			return printDetails(a.out, [][]string{
				{"Model", s.Model},
				{"Hardware", s.Hardware},
				{"Firmware", s.Firmware},
				{"CPU per core", strings.Join(cores, " ")},
				{"Memory used", fmt.Sprintf("%d%%", s.Memory)},
				{"Flash used", fmt.Sprintf("%d%%", s.Flash)},
				{"CPU temperature", fmt.Sprintf("%g °C", s.Temperature)},
				{"Uptime", formatSeconds(s.Uptime)},
			})
		}))
}

func (a *app) wanCommand() *cobra.Command {
	return groupCommand("wan", "Work with the internet connection",
		viewCommand(a, "status", "Show the internet connection", routerClient.ListWAN, a.printWAN),
		groupCommand("fibre", "Work with the optical connection",
			viewCommand(a, "status", "Show the optical connection", routerClient.Fibre, a.printFibre)))
}

func (a *app) printWAN(list []f8748q.WAN) error {
	if len(list) == 0 {
		_, err := fmt.Fprintln(a.out, "no internet connection configured")
		return err
	}
	for i, w := range list {
		if i > 0 {
			if _, err := fmt.Fprintln(a.out); err != nil {
				return err
			}
		}
		vlan := ""
		if w.VLAN > 0 {
			vlan = strconv.FormatInt(w.VLAN, 10)
		}
		err := printDetails(a.out, [][]string{
			{"Name", w.Name},
			{"Enabled", yesNo(w.Enabled)},
			{"Type", w.Type},
			{"IPv4", w.Status},
			{"IPv6", w.StatusV6},
			{"Last error", w.LastError},
			{"IP", w.IP},
			{"Gateway", w.Gateway},
			{"DNS", strings.Join(w.DNS, ", ")},
			{"VLAN", vlan},
			{"MTU", strconv.FormatInt(w.MTU, 10)},
			{"Uptime", formatSeconds(w.Uptime)},
			{"Received", formatBytes(w.RxBytes)},
			{"Sent", formatBytes(w.TxBytes)},
			{"RX/TX errors", fmt.Sprintf("%d/%d", w.RxErrors, w.TxErrors)},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *app) printFibre(f f8748q.Fibre) error {
	return printDetails(a.out, [][]string{
		{"Registration", f.Registration},
		{"Signal lost", yesNo(f.SignalLost)},
		{"Receive power", fmt.Sprintf("%.1f dBm", f.RxPower)},
		{"Send power", fmt.Sprintf("%.1f dBm", f.TxPower)},
		{"Module temperature", fmt.Sprintf("%.1f °C", f.Temperature)},
		{"Module voltage", fmt.Sprintf("%.0f mV", f.Voltage)},
		{"Laser current", fmt.Sprintf("%.1f mA", f.Current)},
		{"Uptime", formatSeconds(f.Uptime)},
	})
}

func (a *app) voipCommand() *cobra.Command {
	return groupCommand("voip", "Work with the telephone service",
		viewCommand(a, "status", "Show lines and phones", routerClient.VoIP, func(v f8748q.VoIP) error {
			var rows [][]string
			for _, l := range v.Lines {
				rows = append(rows, []string{"line", l.ID, l.Number, l.Status})
			}
			for _, p := range v.Phones {
				rows = append(rows, []string{"phone", p.ID, "", p.Status})
			}
			return printTable(a.out, []string{"TYPE", "ID", "NUMBER", "STATUS"}, rows)
		}))
}

func (a *app) usbCommand() *cobra.Command {
	return groupCommand("usb", "Work with USB devices",
		viewCommand(a, "list", "List USB storage", routerClient.ListUSBStorage, func(list []f8748q.USBStorage) error {
			var rows [][]string
			for _, u := range list {
				rows = append(rows, []string{u.Name, formatBytes(u.Total * 1024), formatBytes(u.Free * 1024)})
			}
			return printTable(a.out, []string{"NAME", "TOTAL", "FREE"}, rows)
		}))
}

func (a *app) routeCommand() *cobra.Command {
	return groupCommand("route", "Work with routes",
		viewCommand(a, "list", "List the routing table", routerClient.ListRoutes, func(routes []f8748q.Route) error {
			var rows [][]string
			for _, r := range routes {
				rows = append(rows, []string{r.Destination, r.Gateway, r.Interface})
			}
			return printTable(a.out, []string{"DESTINATION", "GATEWAY", "INTERFACE"}, rows)
		}))
}
