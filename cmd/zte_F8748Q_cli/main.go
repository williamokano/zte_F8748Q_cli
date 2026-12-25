// Command zte_F8748Q_cli manages a ZTE F8748Q router.
package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/williamokano/zte_F8748Q_cli/f8748q"
)

const (
	appName        = "zte_F8748Q_cli"
	sessionTimeout = 2 * time.Minute
)

type routerClient interface {
	Device(context.Context) (f8748q.Device, error)
	ListWiFi(context.Context) ([]f8748q.WiFi, error)
	ListWiFiClients(context.Context) ([]f8748q.WiFiClient, error)
	ListAllWiFiClients(context.Context) ([]f8748q.WiFiClient, error)
	ListLANClients(context.Context) ([]f8748q.LANClient, error)
	ListAllLANClients(context.Context) ([]f8748q.LANClient, error)
	ListLANPorts(context.Context) ([]f8748q.LANPort, error)
	ListMACs(context.Context) ([]f8748q.MACEntry, error)
	ListLeases(context.Context) ([]f8748q.Lease, error)
	System(context.Context) (f8748q.System, error)
	ListWAN(context.Context) ([]f8748q.WAN, error)
	Fibre(context.Context) (f8748q.Fibre, error)
	VoIP(context.Context) (f8748q.VoIP, error)
	ListUSBStorage(context.Context) ([]f8748q.USBStorage, error)
	ListRoutes(context.Context) ([]f8748q.Route, error)
	ListReservations(context.Context) ([]f8748q.Reservation, error)
	DHCP(context.Context) (f8748q.DHCP, error)
	ListPortForwards(context.Context) ([]f8748q.PortForward, error)
	ListDNSHosts(context.Context) ([]f8748q.DNSHost, error)
	ListRadios(context.Context) ([]f8748q.Radio, error)
	ListWPS(context.Context) ([]f8748q.WPS, error)
	ListWiFiAccess(context.Context) ([]f8748q.WiFiAccess, error)
	Mesh(context.Context) (f8748q.Mesh, error)
	MLO(context.Context) (f8748q.Switch, error)
	Firewall(context.Context) (f8748q.Firewall, error)
	Filters(context.Context) (f8748q.Filters, error)
	DMZ(context.Context) (f8748q.DMZ, error)
	UPnP(context.Context) (f8748q.Switch, error)
	UpdateWiFi(context.Context, string, f8748q.WiFiUpdate) error
	UpdateRadio(context.Context, string, f8748q.RadioUpdate) error
	SwitchRadio(context.Context, string, bool) error
	SetWiFiAccessMode(ctx context.Context, id, mode string, force bool) error
	AddWiFiAccessRule(context.Context, string, f8748q.WiFiAccessRule) (f8748q.WiFiAccessRule, error)
	RemoveWiFiAccessRule(context.Context, string) (f8748q.WiFiAccessRule, error)
	UpdateWPS(context.Context, string, bool) error
	AddPortForward(context.Context, f8748q.PortForward) (f8748q.PortForward, error)
	UpdatePortForward(context.Context, string, f8748q.PortForwardUpdate) (f8748q.PortForward, error)
	RemovePortForward(context.Context, string) (f8748q.PortForward, error)
	AddDNSHost(context.Context, f8748q.DNSHost) (f8748q.DNSHost, error)
	RemoveDNSHost(context.Context, string) (f8748q.DNSHost, error)
	UpdateDHCP(context.Context, f8748q.DHCPUpdate) (f8748q.DHCP, error)
	AddReservation(context.Context, f8748q.Reservation) (f8748q.Reservation, error)
	UpdateReservation(context.Context, string, f8748q.ReservationUpdate) (f8748q.Reservation, error)
	RemoveReservation(context.Context, string) (f8748q.Reservation, error)
	Close() error
}

// app holds what commands need from the outside, so tests can replace it.
type app struct {
	in      io.Reader
	out     io.Writer
	errOut  io.Writer
	prompt  func(ctx context.Context, label string) (string, error)
	connect func(context.Context, f8748q.Config) (routerClient, error)
	login   loginFlags

	log      *slog.Logger
	level    slog.LevelVar // info unless configured otherwise
	settings *viper.Viper  // set before a command runs
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := &app{in: os.Stdin, out: os.Stdout, errOut: os.Stderr, prompt: promptHidden, connect: connectRouter}
	if err := a.run(ctx, os.Args[1:]); err != nil {
		os.Exit(1)
	}
}

func connectRouter(ctx context.Context, cfg f8748q.Config) (routerClient, error) {
	return f8748q.Login(ctx, cfg)
}

func (a *app) run(ctx context.Context, args []string) error {
	// Logs go to the error output, so that they don't mix with results.
	a.log = slog.New(slog.NewTextHandler(a.errOut, &slog.HandlerOptions{Level: &a.level}))
	root := a.rootCommand()
	root.SetArgs(expandShortPassword(args))
	err := root.ExecuteContext(ctx)
	if err != nil {
		a.log.Error("command failed", "error", err)
	}
	return err
}

func (a *app) rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   appName,
		Short: "Manage a ZTE F8748Q router",
		Long: `Manage a ZTE F8748Q router.

The router login is taken from the first of these that has it:
  1. flags
  2. ZTE_HOST, ZTE_USERNAME and ZTE_PASSWORD
  3. the config file, with the keys host, username and password
  4. a hidden prompt, for the password only

Logs go to standard error. Set their level with --log-level, ZTE_LOG_LEVEL or
log_level in the config file.

Every command logs in, which ends any open session in the router's web pages.`,
		Version:       appVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return a.loadSettings(cmd)
		},
	}
	root.SetIn(a.in)
	root.SetOut(a.out)
	root.SetErr(a.errOut)
	a.login.register(root)
	root.AddCommand(a.authCommand(), a.wifiCommand(), a.lanCommand(), a.dhcpCommand(), a.systemCommand(),
		a.wanCommand(), a.voipCommand(), a.usbCommand(), a.routeCommand(), a.portForwardCommand(),
		a.dnsCommand(), a.firewallCommand(), a.dmzCommand(), a.upnpCommand())

	showHelp := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		hidePromptMarker(cmd)
		showHelp(cmd, args)
	})
	return root
}

// groupCommand is a domain or subdomain, such as "wifi". It only holds other
// commands: on its own it shows its help.
func groupCommand(name, short string, commands ...*cobra.Command) *cobra.Command {
	group := &cobra.Command{
		Use:   name,
		Short: short,
		Args:  cobra.NoArgs, // makes unknown subcommands an error
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	group.AddCommand(commands...)
	return group
}

// session runs fn between a login and a logout.
func (a *app) session(cmd *cobra.Command, fn func(context.Context, routerClient) error) error {
	cfg, err := a.routerConfig(cmd.Context())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), sessionTimeout)
	defer cancel()
	client, err := a.connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		// The work is done by now, and the router ends idle sessions itself.
		if err := client.Close(); err != nil {
			a.log.Warn("could not log out", "error", err)
		}
	}()
	a.checkDevice(ctx, client)
	return fn(ctx, client)
}

// checkDevice warns about untested firmware, but never stops a command.
func (a *app) checkDevice(ctx context.Context, client routerClient) {
	device, err := client.Device(ctx)
	if err != nil {
		a.log.Warn("could not read the router's version, so it may be untested", "error", err)
		return
	}
	a.log.Debug("router version", "model", device.Model, "hardware", device.Hardware, "firmware", device.Firmware)
	if !device.Tested() {
		a.log.Warn("this tool was not tested with this router version: be careful when changing settings",
			"model", device.Model, "hardware", device.Hardware, "firmware", device.Firmware)
	}
}

// exactArgs is like cobra.ExactArgs, but explains the likely mistake. It does
// not repeat the argument, which may be a password.
func exactArgs(n int) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) > n {
			return errors.New(`too many arguments: optional values need "=", as in --password=VALUE or --enabled=false`)
		}
		if len(args) < n {
			return errors.New("missing argument, see --help")
		}
		return nil
	}
}
