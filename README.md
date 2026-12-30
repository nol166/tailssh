# tsnet-ssh-forward

A minimal, app-scoped Tailscale SSH forwarder for macOS — available as both a standalone Go CLI and a lightweight native SwiftUI menu-bar app (**`TSNetSSH.app`**).

It uses [`tailscale.com/tsnet`](https://pkg.go.dev/tailscale.com/tsnet) to join your Tailnet as a userspace node and forward incoming TCP connections on port `22` to your Mac's local SSH server (`127.0.0.1:22`). **No system-wide Tailscale VPN or routing changes required.**

## Why?

- Keep Tailscale scoped strictly to SSH access instead of routing all macOS traffic through a VPN client.
- Connect from mobile SSH clients (Termius, Blink, ShellFish, etc.) using your Tailnet IP or MagicDNS name.
- Optionally start/stop, copy your Tailnet IP/MagicDNS, open the Tailscale login URL, inspect logs, and toggle **Launch at Login** from a zero-dependency menu-bar app (`LSUIElement = true`, no Dock icon).

## Prerequisites

1. **Enable macOS Remote Login:**  
   `System Settings → General → Sharing → Remote Login` (ON).
2. **A Tailscale account** (and Tailscale enabled on the client device you're SSHing from).

## Option 1: macOS Menu-Bar App (`TSNetSSH.app`)

### Build from source
Requires Go and Xcode Command Line Tools (`swiftc`).

```bash
./scripts/build-app.sh
open dist/TSNetSSH.app
```

Move `dist/TSNetSSH.app` to `/Applications/` if you'd like. The app is ad-hoc signed (`codesign --sign -`), so if you download a release zip from GitHub Releases, clear the quarantine attribute once before opening:

```bash
xattr -cr TSNetSSH.app
```

### Menu items
- **Status indicator:** Stopped / Starting / Needs Login / Online
- **Open Tailscale Login…** (appears when first-time auth is required)
- **Copy Tailnet IP** / **Copy MagicDNS** (when online)
- **Start / Stop** toggle
- **Launch at Login** (`SMAppService.mainApp`)
- **Copy Recent Logs**
- **Quit** (cleanly stops the bundled `tsnet-ssh-forward` process)

## Option 2: Standalone CLI

```bash
go build -o tsnet-ssh-forward .
./tsnet-ssh-forward
```

On first run, open the `https://login.tailscale.com/...` URL printed to stderr (or set `TS_AUTHKEY`). State persists under `~/Library/Application Support/tsnet-ssh-forward` on macOS (`~/.local/share/tsnet-ssh-forward` elsewhere), so subsequent launches reconnect automatically.

### Flags & Environment Variables

| Flag | Env Var | Default | Description |
| --- | --- | --- | --- |
| `-hostname` | `TSNET_HOSTNAME` | `mac-ssh` | Tailnet node hostname |
| `-state-dir` | `TSNET_STATE_DIR` | OS app-data dir | `tsnet` state directory (`0700`) |
| `-listen` | `TSNET_LISTEN` | `:22` | Tailnet listen address |
| `-target` | `TSNET_TARGET` | `127.0.0.1:22` | Local SSH upstream target |
| `-dial-timeout` | `TSNET_DIAL_TIMEOUT` | `10s` | Upstream TCP dial timeout |
| `-ephemeral` | `TSNET_EPHEMERAL` | `false` | Register as an ephemeral node |
| — | `TS_AUTHKEY` | unset | Optional headless auth key |

## Connecting from Termius (or any SSH client)

- **Host:** `<hostname>.<your-tailnet>.ts.net` (or the node's `100.x.y.z` Tailnet IP)
- **Port:** `22`
- **Username:** your macOS username
- **Use Mosh:** OFF (raw TCP SSH forwarding)
- *(Optional)* Set a startup snippet such as `/opt/homebrew/bin/herdr` or `tmux attach` to drop straight into your terminal multiplexer.

Tip: in the Tailscale admin console, disable key expiry for the node if you don't want to re-authenticate every 180 days.

## Running the CLI via `launchd` (optional)

See `launchd/com.local.tsnet-ssh-forward.plist.example`. Copy it to `~/Library/LaunchAgents/com.local.tsnet-ssh-forward.plist`, replace `/path/to/tsnet-ssh-forward`, and load it with:

```bash
launchctl load ~/Library/LaunchAgents/com.local.tsnet-ssh-forward.plist
```

## Development & CI

```bash
go test -v -race ./...
go vet ./...
./scripts/build-app.sh
```

`.github/workflows/release.yml` runs tests, `go vet`, and `./scripts/build-app.sh` on `macos-15`, and attaches `TSNetSSH-macos-arm64.zip` to a GitHub Release whenever a `v*` tag is pushed.

All unit tests run completely offline against local loopback TCP listeners.
