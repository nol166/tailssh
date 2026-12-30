# tailssh

App-scoped Tailscale SSH forwarder for macOS, available as a lightweight menu-bar app (**`TailSSH.app`**) and a standalone Go CLI. It uses [`tailscale.com/tsnet`](https://pkg.go.dev/tailscale.com/tsnet) to join your Tailnet in userspace and forward port `22` to `127.0.0.1:22` without a system-wide VPN.

## Prerequisites

- **macOS Remote Login enabled:** `System Settings → General → Sharing → Remote Login`
- **Tailscale** enabled on the device you SSH from

## Menu-Bar App (`TailSSH.app`)

Build from source (requires Go and Xcode Command Line Tools):

```bash
./scripts/build-app.sh
open dist/TailSSH.app
```

Move `dist/TailSSH.app` to `/Applications/` if you'd like. The app is ad-hoc signed; for downloaded releases, run `xattr -cr TailSSH.app` once before opening.

From the menu bar you can **Start / Stop**, open the **Tailscale Login** link on first run, **Copy Tailnet IP / MagicDNS**, **Copy Recent Logs**, and toggle **Launch at Login**.

## Standalone CLI

```bash
go build -o tailssh .
./tailssh
```

On first run, open the login URL printed to stderr (or pass `TS_AUTHKEY`). State persists in `~/Library/Application Support/tailssh` on macOS (`~/.local/share/tailssh` elsewhere).

| Flag | Env Var | Default | Description |
| --- | --- | --- | --- |
| `-hostname` | `TSNET_HOSTNAME` | `mac-ssh` | Tailnet node hostname |
| `-state-dir` | `TSNET_STATE_DIR` | OS app-data dir | `tsnet` state directory (`0700`) |
| `-listen` | `TSNET_LISTEN` | `:22` | Tailnet listen address |
| `-target` | `TSNET_TARGET` | `127.0.0.1:22` | Local SSH upstream target |
| `-dial-timeout` | `TSNET_DIAL_TIMEOUT` | `10s` | Upstream TCP dial timeout |
| `-ephemeral` | `TSNET_EPHEMERAL` | `false` | Register as an ephemeral node |
| — | `TS_AUTHKEY` | unset | Optional headless auth key |

### Run at login (CLI only)

Skip this if you use `TailSSH.app`'s **Launch at Login** toggle. For the CLI, copy `launchd/com.local.tailssh.plist.example` to `~/Library/LaunchAgents/com.local.tailssh.plist`, replace `/path/to/tailssh`, and run:

```bash
launchctl load ~/Library/LaunchAgents/com.local.tailssh.plist
```

## Development

```bash
go test -v -race ./...
go vet ./...
./scripts/build-app.sh
```

`.github/workflows/release.yml` tests and builds `TailSSH-macos-arm64.zip` on `macos-15`, publishing a GitHub Release on `v*` tags.
