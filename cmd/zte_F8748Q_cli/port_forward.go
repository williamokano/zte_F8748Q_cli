package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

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
		}),
		a.portForwardAddCommand(), a.portForwardSetCommand(), a.portForwardRemoveCommand())
}

func portRange(first, last int64) string {
	if last <= first {
		return fmt.Sprint(first)
	}
	return fmt.Sprintf("%d-%d", first, last)
}

func (a *app) portForwardAddCommand() *cobra.Command {
	var flags portForwardFlags
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Open a port to the internet",
		Example: `  ` + appName + ` port-forward add --name web --external-port 8443 --target 192.168.1.30 --internal-port 443
  ` + appName + ` port-forward add --name game --external-port 7000-7010 --target 192.168.1.31 --protocol tcp+udp`,
		Args: exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			settings, err := flags.update(cmd.Flags())
			if err != nil {
				return err
			}
			if settings.Internal == nil {
				settings.Internal = settings.External
			}
			rule := settings.Apply(f8748q.PortForward{Enabled: true, Protocol: "tcp"})
			if err := rule.Validate(); err != nil {
				return err
			}
			return a.changePortForward(cmd, "added", func(ctx context.Context, c routerClient) (f8748q.PortForward, error) {
				return c.AddPortForward(ctx, rule)
			})
		},
	}
	flags.register(cmd.Flags(), "internal port or range (default the external one)", "tcp", true)
	for _, name := range []string{"name", "external-port", "target"} {
		if err := cmd.MarkFlagRequired(name); err != nil {
			panic(err) // only if the flag doesn't exist
		}
	}
	return cmd
}

func (a *app) portForwardSetCommand() *cobra.Command {
	var flags portForwardFlags
	cmd := &cobra.Command{
		Use:   "set ID",
		Short: "Change or rename a port forwarding rule",
		Long:  "Change or rename a port forwarding rule. Settings without a flag stay as they are.",
		Example: `  ` + appName + ` port-forward set PtMapping1 --name "New name"
  ` + appName + ` port-forward set PtMapping1 --enabled=false
  ` + appName + ` port-forward set PtMapping1 --source anywhere`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParsePortForwardID(args[0])
			if err != nil {
				return err
			}
			update, err := flags.update(cmd.Flags())
			if err != nil {
				return err
			}
			if err := update.Validate(); err != nil {
				return err
			}
			return a.changePortForward(cmd, "updated", func(ctx context.Context, c routerClient) (f8748q.PortForward, error) {
				return c.UpdatePortForward(ctx, id, update)
			})
		},
	}
	flags.register(cmd.Flags(), "internal port or range", "", false)
	return cmd
}

func (a *app) portForwardRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "remove ID",
		Short: "Remove a port forwarding rule",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := f8748q.ParsePortForwardID(args[0])
			if err != nil {
				return err
			}
			return a.changePortForward(cmd, "removed", func(ctx context.Context, c routerClient) (f8748q.PortForward, error) {
				return c.RemovePortForward(ctx, id)
			})
		},
	}
}

func (a *app) changePortForward(cmd *cobra.Command, done string, change func(context.Context, routerClient) (f8748q.PortForward, error)) error {
	return changeItem(a, cmd, done, change, func(r f8748q.PortForward) (string, string) { return r.ID, r.Name })
}

// changeItem changes one entry of a list. It prints the name with the ID, so that
// a wrong ID is noticed.
func changeItem[T any](a *app, cmd *cobra.Command, done string, change func(context.Context, routerClient) (T, error), label func(T) (id, name string)) error {
	var item T
	err := a.session(cmd, func(ctx context.Context, c routerClient) (err error) {
		item, err = change(ctx, c)
		return err
	})
	if err != nil {
		return err
	}
	id, name := label(item)
	return printTable(a.out, nil, [][]string{{fmt.Sprintf("%s (%s) %s", id, name, done)}})
}

type portForwardFlags struct {
	name, protocol, external, target, internal, source string
	enabled                                            bool
}

func (f *portForwardFlags) register(flags *pflag.FlagSet, internalHelp, protocol string, enabled bool) {
	flags.StringVar(&f.name, "name", "", "name of the rule")
	flags.StringVar(&f.external, "external-port", "", "port or range on the internet side, such as 8443 or 7000-7010")
	flags.StringVar(&f.target, "target", "", "IPv4 address of the device that gets the traffic")
	flags.StringVar(&f.internal, "internal-port", "", internalHelp)
	flags.StringVar(&f.protocol, "protocol", protocol, "tcp, udp or tcp+udp")
	flags.StringVar(&f.source, "source", "", "IPv4 address or range that may connect, or anywhere")
	flags.BoolVar(&f.enabled, "enabled", enabled, "turn the rule on or off")
}

// update holds the flags that were given.
func (f *portForwardFlags) update(flags *pflag.FlagSet) (f8748q.PortForwardUpdate, error) {
	var u f8748q.PortForwardUpdate
	if flags.Changed("name") {
		u.Name = &f.name
	}
	if flags.Changed("enabled") {
		u.Enabled = &f.enabled
	}
	if flags.Changed("protocol") {
		u.Protocol = &f.protocol
	}
	if flags.Changed("target") {
		u.Target = &f.target
	}
	if flags.Changed("source") {
		u.Source = &f8748q.AddressRange{}
		if f.source != "anywhere" {
			if f.source == "" {
				return u, errors.New("--source: expected an address, a range or anywhere")
			}
			u.Source.First, u.Source.Last = splitRange(f.source)
		}
	}
	var err error
	if flags.Changed("external-port") {
		if u.External, err = parsePorts(f.external); err != nil {
			return u, fmt.Errorf("--external-port: %w", err)
		}
	}
	if flags.Changed("internal-port") {
		if u.Internal, err = parsePorts(f.internal); err != nil {
			return u, fmt.Errorf("--internal-port: %w", err)
		}
	}
	return u, nil
}

func parsePorts(text string) (*f8748q.PortRange, error) {
	first, last := splitRange(text)
	a, errFirst := strconv.ParseUint(first, 10, 16)
	b, errLast := strconv.ParseUint(last, 10, 16)
	if errFirst != nil || errLast != nil {
		return nil, errors.New("expected a port or a range, such as 8443 or 7000-7010")
	}
	return &f8748q.PortRange{First: int64(a), Last: int64(b)}, nil
}

// splitRange returns the same text twice if it isn't a range.
func splitRange(text string) (first, last string) {
	first, last, found := strings.Cut(text, "-")
	if !found {
		return text, text
	}
	return first, last
}
