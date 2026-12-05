---
description: Run mwb manually, as a Linux systemd user service, or as a macOS LaunchAgent, and read its logs.
---

# Run mwb

First, [install mwb](../getting-started/install.md), complete your platform's input permissions, and [create the configuration](configuration.md).

## Manual run

```sh
mwb
mwb -config /path/to/config.toml
mwb -debug
```

| Flag | Effect |
| --- | --- |
| `-config` | Select another configuration file. The default is `~/.config/mwb/config.toml`. |
| `-debug` | Enable debug logging. Normal logging uses the info level. |

Logs go to standard error. Use `./mwb` instead of `mwb` when running the source build from the repository.
Press Ctrl+C to stop a manual run.
The client retries failed connections, with a delay that starts at 1 second and increases to a maximum of 30 seconds.

## Linux systemd user service

The source installation command `make install` places the root `mwb.service` in `~/.config/systemd/user/`.
That unit runs `~/go/bin/mwb`. The deb/rpm packages instead supply a user unit that runs `/usr/bin/mwb`.
A user-local unit takes precedence; do not keep an old source unit when switching to the packaged binary.

After installation and configuration:

```sh
systemctl --user daemon-reload
systemctl --user enable --now mwb
journalctl --user -u mwb -f
```

The unit restarts mwb on failure after 5 seconds.
To stop it and disable startup:

```sh
systemctl --user disable --now mwb
```

For a source installation, `make uninstall` removes the source-installed binary and user unit.
A Homebrew installation can use the [manual run](#manual-run); the cask has no service configuration.

## macOS LaunchAgent

The repository supplies [packaging/com.mwb.agent.plist](https://github.com/bketelsen/mwb/blob/main/packaging/com.mwb.agent.plist).
Its program path is `/usr/local/bin/mwb`.
Install the binary there, or edit your local plist copy to use your installed binary's absolute path.

Use 1 of the 2 blocks below: the first for a source checkout, the second for a Homebrew installation.
If the agent is already loaded, `launchctl load` fails. Run `launchctl unload ~/Library/LaunchAgents/com.mwb.agent.plist` first.

From the source checkout:

```sh
mkdir -p ~/Library/LaunchAgents
cp packaging/com.mwb.agent.plist ~/Library/LaunchAgents/
launchctl load ~/Library/LaunchAgents/com.mwb.agent.plist
```

For a Homebrew installation, download the plist and set its program path before loading it.
The `curl` command takes the plist from the `main` branch, which can be newer than your installed release.
To match your release, replace `main` in the URL with the release tag: `v` followed by the version that `brew info --cask bketelsen/tap/mwb` shows.

```sh
mkdir -p ~/Library/LaunchAgents
curl -fsSL -o ~/Library/LaunchAgents/com.mwb.agent.plist https://raw.githubusercontent.com/bketelsen/mwb/main/packaging/com.mwb.agent.plist
plutil -replace ProgramArguments.0 -string "$(brew --prefix)/bin/mwb" ~/Library/LaunchAgents/com.mwb.agent.plist
launchctl load ~/Library/LaunchAgents/com.mwb.agent.plist
```

The agent starts at login and restarts after an unsuccessful exit.
Its log paths are:

```sh
tail -f /tmp/mwb.log
tail -f /tmp/mwb.err.log
```

mwb writes its logs to standard error, so check `/tmp/mwb.err.log` first.
To stop and unload it:

```sh
launchctl unload ~/Library/LaunchAgents/com.mwb.agent.plist
```

## Refresh connections in PowerToys

On Windows, open PowerToys Mouse Without Borders and select **Refresh connections**.
When the client appears, drag it to the position you want in the device layout.

## If the connection is refused or the key does not load

mwb reads `key` from its configuration when it starts and uses that value for the handshake.
A refused TCP connection can be a network rejection as well as a closed port, so check the endpoint before the key.

1. Check the endpoint first. `host` must be the Windows machine's address, and `port` is the base port, not the message port: mwb connects to `port + 1` (15101 by default).
   A wrong host or base port, or a network path that rejects the connection, also produces a failed connection. If a different service listens on the message port, the TCP connection succeeds and mwb fails later in the handshake instead.
2. Check that PowerToys has a runtime key it can use. Whenever the runtime key is blank, PowerToys opens no Mouse Without Borders socket, so a connection attempt can be refused even when the host and base port are correct. mwb can log `connection failed` with a refused connection in that case; the log is a possible symptom, not proof of the cause.

PowerToys leaves the runtime key blank in these conditions:

- Service mode with no stored key. Service mode does not create a key, so there is nothing to load.
- Either mode with a stored value that cannot be read in the current mode: after a change between service mode and non-service mode, or when the stored value is damaged. The runtime key stays empty, even though a value is still stored.

Outside service mode, PowerToys generates a new key when none is stored. That key is not the value already in mwb's configuration, so after a key change mwb needs the matching value; a new key does not by itself make the connection succeed.

To read the key in PowerToys Settings:

- In service mode, a non-elevated Settings shows `********` when the stored value starts with `mwb-dpapi:`, and an empty field otherwise.
  `********` only means the stored value has that prefix. It does not mean a valid encrypted value exists or that PowerToys can load the key, and it is not the key. Never copy `********` or a `mwb-dpapi:` value into `key`.
- Run PowerToys Settings elevated (as administrator) in service mode to read the plaintext key when it is available.
  If loading fails, elevated Settings cannot show it either; generate a new key in PowerToys Settings, then set the same value in mwb's configuration.
- If you switch out of service mode while an unreadable stored value remains, normal (non-elevated) PowerToys Settings can generate a new key, which replaces the stored value.
  In service mode, generating a key requires elevated Settings.

Generating a new key replaces it for every machine that shares it.
Update every connected PowerToys machine and every mwb client to the same value; a peer with a different key is rejected in the handshake.
Generating a new key in PowerToys also clears that machine's Mouse Without Borders device layout: the saved arrangement of machines resets to the local machine alone.
After every machine runs on the new key, the peers may need to reconnect and you may need to arrange them again; see [Refresh connections in PowerToys](#refresh-connections-in-powertoys).
The reset happens in PowerToys when the key is generated; updating `key` in mwb's configuration does not change the layout.

After you update `key`, restart mwb so it reads the new value.
mwb uses the key it loaded at startup and does not reload its configuration during retries.

- Linux systemd user service: `systemctl --user restart mwb`. `enable --now` only starts an inactive unit; it does not restart a running one.
- macOS LaunchAgent: `launchctl unload ~/Library/LaunchAgents/com.mwb.agent.plist`, then `launchctl load ~/Library/LaunchAgents/com.mwb.agent.plist`.
- Manual run: stop it with Ctrl+C, then run `mwb` again.

Follow the [configuration instructions](configuration.md) for the file and key format.
Restarting mwb does not make PowerToys open its socket: PowerToys must also hold a key it can load.

If input devices cannot be created, check [Linux uinput access](../getting-started/linux.md) or [macOS Accessibility permission](../getting-started/macos.md).
For other connection failures, compare the configured host, base port, and security key with PowerToys, and read the logs above.
