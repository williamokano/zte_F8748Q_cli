# zte_F8748Q_cli

Command line tool and Go package for managing a ZTE F8748Q router through the
requests its web interface makes. The router has no documented API, so a
firmware update may break this.

## Tested on

| Model | Hardware | Firmware |
|---|---|---|
| F8748Q | V2.0 | V2.0.10P1N6B |

Every command reads the router's version and logs a warning if it isn't in this
table. It still runs, but requests may fail or behave differently, so take care
when changing settings.

## Use

Download a build for Linux, Windows or macOS from the
[releases page](https://github.com/williamokano/zte_F8748Q_cli/releases). On a
Raspberry Pi, use `arm64` for a 64-bit system, or `armv7` or `armv6` for a 32-bit
one. Or install it with Go:

```sh
go install github.com/williamokano/zte_F8748Q_cli/cmd/zte_F8748Q_cli@latest
# or, from a checkout: go build -o bin/ ./cmd/...

zte_F8748Q_cli auth check
zte_F8748Q_cli wifi list [--json]
zte_F8748Q_cli wifi client list [--json]         # connected devices
zte_F8748Q_cli wifi client list --all            # also those that left recently
zte_F8748Q_cli wifi client count [--json]        # how many, per network
zte_F8748Q_cli wifi on AP3
zte_F8748Q_cli wifi off AP3
zte_F8748Q_cli wifi set AP3 --ssid "Name" --wifi-password="secret"
zte_F8748Q_cli wifi set AP3 --wifi-password                 # hidden prompt, asked twice
echo "secret" | zte_F8748Q_cli wifi set AP3 --wifi-password-stdin
zte_F8748Q_cli wifi set AP3 --hidden --isolated --max-clients 10
zte_F8748Q_cli wifi set AP3 --security wpa2+wpa3            # keeps the password
zte_F8748Q_cli wifi radio set RD1 --channel 6 --width 20 --power 80
zte_F8748Q_cli wifi radio set RD1 --channel auto
zte_F8748Q_cli wifi radio off RD3
zte_F8748Q_cli wifi wps off AP1
zte_F8748Q_cli wifi access add AP3 --name tablet --mac 00:00:5e:00:53:30
zte_F8748Q_cli wifi access set AP3 --mode block
zte_F8748Q_cli wifi access remove ACL1
zte_F8748Q_cli port-forward add --name web --external-port 8443 --target 192.168.1.30 --internal-port 443
zte_F8748Q_cli port-forward set PtMapping1 --name "New name"
zte_F8748Q_cli port-forward set PtMapping1 --enabled=false
zte_F8748Q_cli port-forward remove PtMapping1
zte_F8748Q_cli dhcp reservation add --name printer --mac 00:00:5e:00:53:30 --ip 192.168.1.30
zte_F8748Q_cli dhcp reservation set Bd1 --ip 192.168.1.31
zte_F8748Q_cli dhcp reservation remove Bd1
zte_F8748Q_cli dhcp set --range 192.168.1.20-192.168.1.200 --lease-time 12h
zte_F8748Q_cli dhcp set --dns 192.168.1.1,192.168.1.30 --domain home
zte_F8748Q_cli dns host add --name nas.home --ip 192.168.1.30
zte_F8748Q_cli dns host remove DNSHL1
```

These only read, and take `--json`:

| Command | Shows |
|---|---|
| `lan client list [--all]`, `lan client count` | Wired devices |
| `lan port list` | Network sockets: link, speed, traffic, errors |
| `lan mac list` | MAC addresses seen recently, wired and WiFi |
| `dhcp lease list` | Addresses given to devices, wired and WiFi |
| `system status` | Versions, load, temperature, uptime |
| `wan status` | Internet connection |
| `wan fibre status` | Optical signal and registration |
| `voip status` | Telephone lines and phones |
| `usb list` | USB storage. Never tried with a device plugged in |
| `route list` | Routing table |
| `dhcp show` | DHCP range, lease time, DNS |
| `dhcp reservation list` | Fixed addresses |
| `port-forward list` | Ports opened to the internet |
| `dns host list` | Names in the local network |
| `wifi radio list` | Channel, width, standard and power of each band |
| `wifi access list` | Devices allowed or blocked per network |
| `wifi mesh show`, `wifi mlo show`, `wifi wps show` | Mesh, MLO and WPS |
| `firewall show` | Firewall level and DoS protection |
| `firewall filter list` | IP, MAC and URL filters. Never tried with a rule |
| `dmz show`, `upnp show` | DMZ and UPnP |

### Router login

The first of these that has a value wins:

1. Flags: `--host`, `-u USER`, and `-pPASS` or `--password=PASS`. `-p` alone
   asks for the password, and `--password-stdin` reads it from a pipe.
   Passwords given as flags are visible in shell history and process lists.
2. Environment: `ZTE_HOST`, `ZTE_USERNAME`, `ZTE_PASSWORD`. To load them from
   `.env`: `set -a; . ./.env; set +a`
3. Config file: `~/.config/zte_F8748Q_cli/config.yaml`, or the one given with `--config`.
   Run `chmod 600` on it.

   ```yaml
   host: 192.168.1.1
   username: admin
   password: "secret"   # keep the quotes
   ```
4. A hidden prompt for the password, if there is a terminal.

### Logs

Logs go to standard error, so they don't mix with `--json` output. The level is
`info` by default. Change it with `--log-level debug`, `ZTE_LOG_LEVEL` or
`log_level` in the config file. Logs never contain passwords or tokens.

### WiFi IDs

`AP1` to `AP12` are the router's own slots. Each belongs to one band and keeps
its ID when the network is renamed or turned off. Changes are read back to
confirm that the router applied them.

### WiFi settings

`wifi set` changes only what you give it. To undo `--hidden` or `--isolated`, use
`--hidden=false` or `--isolated=false`. `--security` takes `wpa2`, `wpa+wpa2`,
`wpa2+wpa3` or `wpa3`, and 6 GHz networks only support `wpa3`. Networks without a
password can't be made with this tool. Devices may disconnect for a moment, and old
ones may not support `wpa3`.

**`--isolated` doesn't make a guest network.** In a live test, a device on an isolated
network still reached a computer on a LAN port. Whether it separates the devices on the same
network is untested. The router's pages have no way to give a WiFi network its own
subnet or firewall rules, so that takes another router.

While band steering is on, the router copies the settings of `AP1` to `AP5` and `AP9`, so
those two can't be changed. Turning off `AP1` turns off all three. Only the client limit
isn't copied, and `AP9` keeps its security type when `AP1` changes to `wpa2`. The
networks that MLO uses can't be changed either. The router's own page has the same limits.
`wifi list` shows these networks as not modifiable, with the reason, and as `locked_by`
with `--json`.

The router's web pages have no switch for band steering. Without it, the router would no
longer move devices to the best band, and each network would have its own name and
password. The mesh page has related settings, but nobody has tested whether they turn it
off, and turning mesh on or off restarts the router.

### Radios

`RD1`, `RD2` and `RD3` are the 2.4, 5 and 6 GHz bands. A change affects all networks of
the band and disconnects their devices for a moment, so don't turn off the one you are
using. `wifi radio set` changes only what you give it, and refuses channels that the
router doesn't list for your country and the width. The width can be 20 or 40, with 80
and 160 at 5 and 6 GHz, 320 at 6 GHz, or `auto`.

At 5 GHz, channels 52 to 144 are shared with radar. The router must listen before using
them, so the band can stay off for minutes. A width of 160 uses some of them too,
whatever the channel. The country and the standard can't be changed.

### WPS

WPS lets a device join without the password after someone presses the button on the
router. `wifi wps show` lists the networks that have it. `wifi wps on` and `off` don't
start pairing. 6 GHz networks have no WPS.

### WiFi access

Every network has its own list of devices and a mode: `off` ignores the list, `block`
refuses the listed devices, and `allow` refuses all others. Get the rule IDs from
`wifi access list`. A rule can't be changed, only removed and added again. If `add`
fails, list the rules before trying again, because the rule may have been added.

To prevent locking everyone out, `allow` needs at least one rule, and the last rule can't
be removed while it is on. It also refuses to cut off devices that are connected now,
unless you add `--force`. Devices that are not connected at that moment are not checked.

This doesn't stop an attacker, because a MAC address is easy to copy. Phones often use a
different, private MAC address for each network and may change it, so use the one that
`wifi client list` shows.

### Port forwarding

Get the rule IDs from `port-forward list`. A rule keeps its ID when it is renamed
or when another rule is removed. A new rule can get the ID of a removed one, so
check the name that `set` and `remove` print. Ports are a number or a range, such as
`7000-7010`. A new rule is on, uses `tcp`, accepts connections from anywhere and
keeps the port number, unless you say otherwise: see `port-forward add --help`.
`set` changes only what you give it, and `--source anywhere` removes a limit on who
can connect. If `add` fails, list the rules before trying again, because the rule
may have been added.

### DHCP settings

`dhcp set` changes only what you give it. `--dns` takes one or two servers, which
replace the current ones, and turns off the use of your provider's servers.
`--lease-time` takes a time such as `45m`, `12h` or `7d`, or `never`. The range can't
leave out an address that is reserved. Devices get the new settings when they renew
their address or connect again.

The router only accepts all DHCP settings together, so the command also sends back
those you didn't change, including the router's own address. It stops if it can't
read one of them, and checks all settings and reservations afterwards. Turning DHCP
on or off, the router's address, the netmask and IPv6 can't be changed.

### Fixed addresses

A reservation always gives a device the same address. Get the IDs from
`dhcp reservation list`: they work like those of port forwarding rules. The name
can have up to 30 characters, where accents and symbols count as 2 to 4. The router's
web page allows only 10, so it asks for a shorter name when you change such an entry
there. The address must be in the local network, and
neither it nor the MAC address may already have a reservation. A device that is
connected may keep its old address until it connects again. If `add` fails, list
the reservations before trying again.

### Local names

Devices that use the router as their DNS server can reach an address by a name you add
with `dns host add`. Get the IDs from `dns host list`: they work like those of port
forwarding rules. A name can only be added once. To change one, remove it and add it
again. Names that the router takes from DHCP can't be removed.

## Good to know

- Each command logs in, which ends any open session in the router's web pages.
- `wifi client list --all` and `lan client list --all` add devices that are gone but still have an address
  in the router's DHCP table. They disappear when `LEASE LEFT` runs out.
- A `private` MAC address was set by software, not assigned by the manufacturer.
  Phones do this for privacy, but so do virtual machines and some repeaters.
- Devices behind a switch are listed on the port that the switch uses.
- The traffic counters of WiFi devices probably start again from zero at 4 GiB.
- With `--json`, link rates are in kbit/s and times in seconds.

## Release

Run the **Release** workflow on GitHub from `main`. It runs the tests, then creates
the tag and the release, with a changelog made from the commits.

Versions follow [semantic versioning](https://semver.org). Leave the version empty
to calculate it from the [conventional commits](https://www.conventionalcommits.org)
since the last release, or enter one, such as `v0.2.0-rc.1`.

## Test

`go test ./...` runs against a simulated router on your own computer. The tests
cannot connect to any other machine, so they are safe to run at home. They catch
mistakes in this code, not changes in the router's firmware.
