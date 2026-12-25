# Instructions for agents

This repository is the interface to a ZTE F8748Q router: a Go package and a
command line tool. Home Assistant and a Terraform provider are meant to be
built on top of it, so keep anything specific to them out.

## Layout

- `f8748q/`: the client package. Standard library only, because other projects
  import it. It must not read environment variables, files or the terminal.
  - `client.go`: login, logout, requests, signed writes
  - `crypto.go`: encryption of writes and of secret fields
  - `xml.go`: parsing of the router's replies
  - `device.go`: model and firmware, and the list of tested versions
  - `values.go`: reading numbers, codes and addresses from fields
  - `list.go`: reading back a list after a change, for entries with an ID
  - `wifi*.go`, `lan.go`, `wan.go` and so on: one file per feature
- `cmd/zte_F8748Q_cli/`: the command line tool (Cobra, Viper, `x/term`), with
  one file per domain, such as `auth.go` and `wifi.go`.
- `internal/fakerouter/`: the simulated router that tests use.
- `internal/dial/`: network connections, with the block that protects real
  routers from tests.
- `.goreleaser.yaml`, `.github/workflows/release.yml`: releases, started by hand
  on GitHub. Never start one or push a tag unless asked. Actions are pinned to
  commit hashes: keep the version comment in step.
- `.github/workflows/ci.yml`, `.github/dependabot.yml`: checks on every pull
  request, and weekly dependency updates.
- Features are tracked as GitHub issues, grouped in milestones. `tasks/todo.md` has
  what is done and what is still unknown.

## Commands

Every command follows this structure:

```
zte_F8748Q_cli <domain> <subcommand> [<subcommand> ...] [arguments] [flags]
```

For example `auth check`, `wifi list` and `wifi set AP3 --ssid NAME`.

- The first word is the domain: the thing being managed, as a noun. Everything
  about the login goes under `auth`, everything about WiFi under `wifi`.
- Never add an action at the top level, such as `check-login`. If no domain
  fits, add one, even for a single command.
- Nest deeper when a domain has parts of its own, rather than joining words with
  hyphens: `dhcp lease list`, not `dhcp list-leases`.
- The last word is an action: `list`, `set`, `on`, `check`. Use the same word for
  the same action in every domain.
- Create commands that only read with `viewCommand`, which adds `--json`.
- Create domains and their parts with `groupCommand`, in the domain's own file.
- The built-in `help` and `completion` commands are the only exceptions.

## Before you finish

```sh
gofmt -l .                      # must print nothing
go vet ./...
go test -race ./...             # offline, uses a fake router
go build -o bin/ ./cmd/...
```

New behaviour needs a test. Extend `internal/fakerouter` for router features, and
the stub in `cmd/zte_F8748Q_cli/main_test.go` for commands.

Automated tests must never reach a real router:

- Every test package that can log in calls `dial.LoopbackOnly()` in `TestMain`,
  which blocks all connections to other machines. Never remove or bypass it, or
  add a build tag, flag or variable that turns it off.
- Never use a self-hosted runner, or put router settings in GitHub secrets.
- The fake router only repeats what was seen on the real one. When a real one
  behaves differently, change the fake to match before fixing the client.

## The real router

It is someone's working internet connection.

- Commands that are known to only read may be run freely. A `GET` request, or a
  name that sounds harmless, is not proof. An endpoint counts as read-only when
  the router's page requests it just to show data, without a button or a
  confirmation. Check that in the page's JavaScript before the first request.
- If in doubt, treat it as a change. Never try an endpoint to find out what it
  does, and never loop over endpoints that haven't been checked one by one.
- These have side effects even if they look like reads: reboot, reset, upgrade,
  upload and download (`do_*`, `*restart*`, `*reset*`, `*upgrade*`,
  `updownload_prevent_ctl`), diagnostics such as ping, WiFi scans, WPS pairing and
  clearing counters or logs. The list is not complete.
- Before anything that changes a setting, show the owner what will change and how
  to roll it back, then wait for their confirmation. They may want to make a
  backup first. Approval for one change doesn't cover another.
- Before a live write test, save the current value. Restore it even if a step
  fails, then compare all related settings with how they were.
- Every login ends any open session in the web pages, whichever account it
  uses. Log in as rarely as possible, and do related work in one session.
- Never retry a failed login: the router locks after repeated failures.
- Never call reboot, reset, upgrade or upload endpoints.

### Tested versions

`tested` in `f8748q/device.go` and the table in `README.md` list the versions this
was tried on. Add one only after its owner ran the commands on that real router,
including a change that was read back and restored. Passing tests are not enough.

## How the router works

There is no documentation. The JavaScript in the router's own pages is the
reference: read what a page sends before implementing a write.

- Login: `sha256(password + login_token)`, see `Client.login`.
- Reads: open the page (`_type=menuView`), then get its data
  (`_type=menuData`). Without opening the page first, data may be refused.
- Writes: a form that ends with the page's `_sessionTOKEN`, plus a `Check`
  header with the RSA-encrypted SHA-256 of the exact body. Spaces must be sent
  as `%20`, not `+`.
- Lists of rules: `IF_ACTION=Apply` with `_InstID=-1` adds one, and `IF_ACTION=Delete`
  with its `_InstID` and all fields removes it. See `portForwardForm`.
- Port forwarding rules keep their ID when another one is removed, and a new rule
  doesn't fill the gap. But after the rule with the highest ID is removed, the
  next new rule gets that ID.
- DHCP reservations (`Bd1`) also keep their ID, and a new one doesn't fill a gap. The
  highest ID is used again after its reservation is removed. The page allows names of
  10 characters: it asks for 32, but divides that by 3. The router itself takes 30
  bytes and refuses 31.
- Local DNS names (`DNSHL1`) are in the object `ALLDNSHOST`. Their IDs work the same
  way. Names added by hand come back without the `OBJID` and `LeaseTime` that were
  sent. According to the page, a name from DHCP has another `LeaseTime` and can't be
  changed. None was ever seen.
- The RSA key differs per firmware, so it is read from the login page.
- A reply names its encrypted fields in an `<encode>` tag after the object. They
  aren't always secrets: the DHCP settings encrypt addresses. `readPage` decrypts
  them, `read` does not.
- A write must encrypt the same fields as the reply, all with one key, which goes in
  the `encode` field. See `dhcpForm`.
- The DHCP settings are written all together, including the router's address. The page
  hides the domain, but sends it. The reservations survived every change tried: domain,
  lease time, DNS and a range one address shorter. The page treats error `-1381` as
  success and then loads the reservations again; it was never seen.
- Secret fields are AES-encrypted. Values that are read use the page token as
  key, so they look different in every session. Values that are written use a
  random key, sent RSA-encrypted in the `encode` field.
- `IF_ERRORSTR` other than `SUCC` is an error, even with HTTP status 200.
- A write can be accepted without being applied. Read it back to confirm.
- The router never returns the WAN and TR-069 passwords.
- WiFi slots `AP1` to `AP12` are stable IDs. Names are not unique.
- While band steering is on (`EnBandSteer`), the page locks `AP5` and `AP9`, and MLO locks
  others: see `lockedBy`. The router copies `AP1` to them within seconds: name,
  password, on/off, hidden and isolated. It doesn't copy `MaxUserNum`. A change to WPA2 was
  copied to `AP5`, but not to `AP9`. No other security type was tried on `AP1`.
- `EnBandSteer` is only ever read: no page has a switch for it. Turning mesh on or off
  (`smNetSphereMAP`) reboots the router, so never use that to try it.
- A change of `WebSecType` is sent with the old `BeaconType`, which the router corrects.
- WPS exists for `AP1` and `AP5` only. For 6 GHz the router repeats `AP5`. Turning it off on
  `AP1` doesn't change `AP5`. `IF_ACTION=Refresh` makes a new PIN: never send it.
- Radio settings are one form per radio, but on/off is one form for all three. At 6 GHz the
  router chooses `SideBand` by itself when a channel is set, and keeps that and the last
  `Channel` when the channel is automatic again. All three radios were tried live.
- `VapIsolationEnable` ("SSID Isolation") doesn't protect the LAN: with it on for `AP3`, a phone
  that had reconnected still loaded a page from a wired computer over IPv4. Whether it
  separates devices on the same network is untested. All LAN ports and WiFi networks share one bridge
  (`BR1`) and subnet, and the IP filter can only choose LAN or WAN, not a WiFi network.
- WiFi access rules (`ACL1`) are numbered across all networks and keep their ID. A new one
  doesn't fill a gap. Names can have 30 bytes, like those of reservations. The mode is one
  form for all 12 networks. All modes were tried live: with `Allow`, a listed device stayed
  connected.

## Secrets

- Never log or print passwords, tokens, password hashes or form values. Log
  field names instead. `TestLogsHaveNoSecrets` guards this: extend it when you
  add a secret.
- Print tables with `printTable`: it removes terminal control characters from names
  that other devices choose.
- Error messages must not repeat arguments that could be a password.
- Never commit `.env` or `backups/`, or put real network names, passwords,
  serial numbers or addresses in code, tests or documents.

## Logs

Use `log/slog`. The package logs to `Config.Logger`; the tool writes to standard
error. Results go to standard output.

- Debug: each step and request. Be generous.
- Info (the default level): changes made to the router. Reads stay silent.
- Warn: something is wrong, but the command still succeeds.
- Error: the command failed. Return errors, and let `app.run` log them once.

## Style

- Prefer the standard library and simple code. Ask before adding a dependency.
- Comments explain why, not what.
- Check input before logging in, so that a mistake doesn't cost a session.
- Update `README.md` when commands or settings change.

## Commits

- Commit and push only when asked.
- Never add co-author lines.
- Use [Conventional Commits](https://www.conventionalcommits.org): `type: subject`,
  with a short imperative subject in lower case, such as
  `feat: add port forwarding list`. A scope is optional: `fix(wifi): ...`.
- `feat` and `fix` are for changes that users of the tool or package notice. They
  become the release notes, so write them for those users, one change per commit.
- `perf` also counts as a fix, and `build` is for dependencies. `docs`, `test`,
  `ci`, `refactor`, `style` and `chore` stay out of the release notes.
- Mark a breaking change with `!`, such as `feat!: rename wifi set`, and explain it
  in a `BREAKING CHANGE:` footer. Commands, flags, `--json` fields and exported Go
  names all count.
- To close an issue, put `Closes #N` in the body.

## Versions

- [Semantic versioning](https://semver.org), with a `v` in front: `v1.2.3`.
- Before `v1.0.0`, a feature or a breaking change raises the minor version, and
  a fix the patch version. Go to `v1.0.0` only when the owner asks.
- The release workflow calculates the next version from the commits, unless one
  is entered.
