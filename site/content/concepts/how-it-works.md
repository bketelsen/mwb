---
description: How mwb connects to PowerToys and delivers input to Linux or macOS.
---

# How mwb works

mwb connects over TCP to the Windows machine running PowerToys Mouse Without Borders.
The default message port is 15101: the [configured base port](../guides/configuration.md) plus 1.

The client and Windows peer exchange an encrypted handshake using AES-256-CBC.
The matching PowerToys security key supplies the key material, derived with PBKDF2-SHA512.
PowerToys versions use 1 of 3 stream schemes: a fixed salt with 50,000 iterations, or a random salt and IV for each connection with 50,000 or 100,000 iterations.
mwb finds the scheme from the first packet that Windows sends, and replies with the same scheme.
After the handshake, the client announces its machine identity and name with heartbeat and discovery messages.
This lets PowerToys add it to the device layout.

Windows sends mouse and keyboard events over the connection.
mwb injects them through Linux uinput virtual devices or macOS CoreGraphics events.
That is why [Linux device access](../getting-started/linux.md) or [macOS Accessibility permission](../getting-started/macos.md) is necessary.

If the connection ends, the client attempts to reconnect.
Use [Run mwb](../guides/run.md) to start the client, inspect logs, and refresh the device list in PowerToys.

## PowerToys compatibility

mwb was last checked against PowerToys [v0.102.3101](https://github.com/microsoft/PowerToys/releases/tag/v0.102.3101) (commit [`e84973c`](https://github.com/microsoft/PowerToys/commit/e84973c4f3724eeedd34d836559dac32734c3e22)) and the preview [v0.103.3151](https://github.com/microsoft/PowerToys/releases/tag/v0.103.3151) (commit [`2d817b0`](https://github.com/microsoft/PowerToys/commit/2d817b0a3a7e16cce7f66820932d91a86c863cc7)), on 2026-11-30.
No Mouse Without Borders change since commit [`a64c400`](https://github.com/microsoft/PowerToys/commit/a64c400b7ec7668a84844fe3b95626db46eb6bcb) ([#49600](https://github.com/microsoft/PowerToys/pull/49600), the 100,000-iteration scheme) changes the wire protocol.
The encryption code is the same in both releases.
It differs from `a64c400` by 2 checks only: both stream paths refuse a blank key, and the key validity check refuses a value that starts with `mwb-dpapi:`.
PowerToys still computes the 24-bit magic number and the PBKDF2 key from the plain runtime key, with the same algorithms and stream format.

The table lists each commit in `src/modules/MouseWithoutBorders` from `a64c400` to v0.103.3151, and why mwb needs no change.
v0.102.3101 holds #48769, #50480, and backports of #50883 and #51305.

| PowerToys PR | Commit | Change | Why mwb needs no change |
| --- | --- | --- | --- |
| [#48769](https://github.com/microsoft/PowerToys/pull/48769) | `103d376` | Creates received files as the signed-in Windows user. While a clipboard transfer is active, a new clipboard connection waits up to 3 seconds; if the transfer does not end in that time, PowerToys closes the new connection. | The receiver behavior changes, but the transfer format does not. mwb does not transfer files. |
| [#50480](https://github.com/microsoft/PowerToys/pull/50480) | `da4c274` | Checks the caller of the local settings-sync pipe. | A local named pipe on Windows, not the network connection. |
| [#50883](https://github.com/microsoft/PowerToys/pull/50883) | `e150110` | Replaces a .NET package reference. | Build dependencies only. |
| [#50738](https://github.com/microsoft/PowerToys/pull/50738) | `85d7ed7` | Changes how settings load and reload. | Local settings. PowerToys still sends the machine matrix when it changes. |
| [#51305](https://github.com/microsoft/PowerToys/pull/51305) | `5c9fddc` | Stores the security key encrypted with DPAPI in service mode. | Only the stored copy is encrypted. PowerToys computes the 24-bit magic number and the key derivation from the plain runtime key. |
| [#51041](https://github.com/microsoft/PowerToys/pull/51041) | `a5e83e5` | Adds UI tests and a session policy for test builds. | Other sessions need an opt-in that exists only in debug builds and in the UI-test build variant. Normal shipping builds keep the console session check. |
| [#51511](https://github.com/microsoft/PowerToys/pull/51511) | `16ea2b5` | Keeps clipboard helper messages in the active session. | Local IPC on Windows. |
| [#51778](https://github.com/microsoft/PowerToys/pull/51778) | `8f37f3a` | Fixes a UI test. | Tests only. |
| [#51646](https://github.com/microsoft/PowerToys/pull/51646), [#51647](https://github.com/microsoft/PowerToys/pull/51647), [#51648](https://github.com/microsoft/PowerToys/pull/51648) | `f772816`, `b8bb14a`, `99537d3` | Fixes code analysis warnings in the UI tests. | Tests only. |
| [#51855](https://github.com/microsoft/PowerToys/pull/51855) | `13669b7` | Changes shared UI test code. | Tests only. |
| [#51127](https://github.com/microsoft/PowerToys/pull/51127) | `f7bfb3d` | Uses name-to-IP rules from a policy when the user has none. | Windows uses these rules to find the address of a peer. The packets do not change. |

Two changes are visible to mwb users:

- In service mode, PowerToys Settings shows the key only when PowerToys runs as administrator. Otherwise it shows `********` when the stored key is in the encrypted form, and an empty field when it is not. `********` does not prove that PowerToys can load the key. See [Configuration](../guides/configuration.md) for how to get the key.
- When the PowerToys runtime key is blank, PowerToys opens no network socket for Mouse Without Borders. This happens in service mode when no key is stored, and in either mode when PowerToys cannot load the stored key in the current mode (for example, after a change to or from service mode, or when the stored value is damaged). Outside service mode, PowerToys makes a new key when none is stored. mwb can then log `connection failed` with `connection refused`. Complete the pairing setup in PowerToys. If the key changes, update `key` in the mwb configuration and restart mwb: mwb reads its key only at start.
