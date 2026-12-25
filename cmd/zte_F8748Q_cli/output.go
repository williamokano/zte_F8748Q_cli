package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

func printJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// printTable prints rows in columns. It removes characters that could control
// the terminal, because names come from other devices.
func printTable(out io.Writer, header []string, rows [][]string) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if header != nil {
		rows = append([][]string{header}, rows...)
	}
	for _, row := range rows {
		clean := make([]string, len(row))
		for i, cell := range row {
			clean[i] = strings.Map(func(r rune) rune {
				if !unicode.IsPrint(r) {
					return -1
				}
				return r
			}, cell)
			if clean[i] == "" {
				clean[i] = "-"
			}
		}
		if _, err := fmt.Fprintln(w, strings.Join(clean, "\t")); err != nil {
			return err
		}
	}
	return w.Flush()
}

// formatSeconds shortens a duration to its two largest units, such as 2d3h.
func formatSeconds(seconds int64) string {
	d := time.Duration(seconds) * time.Second
	days, hours, minutes := int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd%dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh%dm", hours, minutes)
	}
	return fmt.Sprintf("%dm%ds", minutes, seconds%60)
}

// printDetails prints one thing, with a name and value per row.
func printDetails(out io.Writer, rows [][]string) error { return printTable(out, nil, rows) }

func formatBytes(n int64) string {
	const units = "KMGTPE"
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value, unit := float64(n)/1024, 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %ciB", value, units[unit])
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

func macType(private bool) string {
	if private {
		return "private"
	}
	return "factory"
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

// printTotal ends a list of devices.
func (a *app) printTotal(online, total int, all bool) error {
	text := fmt.Sprintf("%d connected", online)
	if all {
		text += fmt.Sprintf(", %d not connected", total-online)
	}
	_, err := fmt.Fprintln(a.out, "\n"+text)
	return err
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}
