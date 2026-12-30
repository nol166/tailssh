# tsnet-ssh-forward

A standalone `tsnet` CLI that joins a Tailnet as an app-scoped userspace node and forwards Tailnet TCP port 22 to local macOS Remote Login (SSH) on `127.0.0.1:22`. It does not install a system VPN or change routing.

## Build

```sh
go build -o tsnet-ssh-forward .
```

Enable **System Settings -> General -> Sharing -> Remote Login** on the Mac before connecting.

## First run and authentication

Run `./tsnet-ssh-forward`. On first use, `tsnet` prints an interactive login URL; open it and authenticate. Alternatively, supply an auth key through the environment without putting it in the LaunchAgent template:

```sh
TS_AUTHKEY='<your-auth-key>' ./tsnet-ssh-forward
```

The default state directory is `~/Library/Application Support/tsnet-ssh-forward` on macOS and `~/.local/share/tsnet-ssh-forward` elsewhere. Configuration is available through `-hostname`/`TSNET_HOSTNAME`, `-state-dir`/`TSNET_STATE_DIR`, `-listen`/`TSNET_LISTEN`, `-target`/`TSNET_TARGET`, `-dial-timeout`/`TSNET_DIAL_TIMEOUT`, and `-ephemeral`/`TSNET_EPHEMERAL`.

## LaunchAgent

Replace `/path/to/tsnet-ssh-forward` in `launchd/com.local.tsnet-ssh-forward.plist.example` with the absolute path to the built binary, then install and load it:

```sh
cp launchd/com.local.tsnet-ssh-forward.plist.example "$HOME/Library/LaunchAgents/com.local.tsnet-ssh-forward.plist"
launchctl load "$HOME/Library/LaunchAgents/com.local.tsnet-ssh-forward.plist"
```

Unload it with:

```sh
launchctl unload "$HOME/Library/LaunchAgents/com.local.tsnet-ssh-forward.plist"
```

The template writes logs to `/tmp/tsnet-ssh-forward.out.log` and `/tmp/tsnet-ssh-forward.err.log`.

## Connect from Termius

For **Termius -> `herdr`**, open the `herdr` connection (or create one with that label), set the host to the Mac's Tailnet IP, use port `22`, and authenticate with your macOS login credentials.
