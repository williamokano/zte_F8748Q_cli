# Go client: WiFi

- [x] Login/logout from ZTE_HOST, ZTE_USERNAME, ZTE_PASSWORD
- [x] `wifi list`: status, band, channel, width, standard, clients
- [x] `wifi on|off|set <ID>`: enable, SSID, password
- [x] Offline tests against a fake router
- [x] Live check of `wifi list` (read-only)
- [x] Live check of password change on AP3 (set, verified, restored)
- [x] Live check of rename and on/off on AP3 (all restored)
- [x] Cobra commands; login from flags, environment, config file, stdin or prompt
- [x] `auth check`, slog logs, AGENTS.md, release workflow
- [x] End-to-end tests on the fake router, connection block, CI, Dependabot
- [x] Warning on untested router versions
- [x] `wifi client list [--all]` and `wifi client count` (#1)
- [x] `lan`, `dhcp lease`, `system`, `wan`, `voip`, `usb`, `route`: read-only lists and status (#2 to #9)
- [x] Current settings, read-only: DHCP, port forwards, DNS names, radios, WPS, access lists, mesh, MLO, firewall, DMZ, UPnP
- [x] Conventional commits, semantic versions and a changelog in releases
- [ ] Unknown: does band steering link AP1/AP5/AP9 when one is changed?
