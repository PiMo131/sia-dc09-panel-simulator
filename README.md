<p align="center">
  <img src="assets/ecotax-logo.svg#gh-light-mode-only" alt="ECOTAX" height="56">
  <img src="assets/ecotax-logo-dark.svg#gh-dark-mode-only" alt="ECOTAX" height="56">
</p>

# SIA DC-09 Panel Simulator

**A free tool that pretends to be an alarm panel, so you can test any alarm
receiving centre (ARC) or DC-09 receiver — without touching real hardware.**

[![CI](https://github.com/PiMo131/sia-dc09-panel-simulator/actions/workflows/ci.yml/badge.svg)](https://github.com/PiMo131/sia-dc09-panel-simulator/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Downloads](https://img.shields.io/github/downloads/PiMo131/sia-dc09-panel-simulator/total)](https://github.com/PiMo131/sia-dc09-panel-simulator/releases)

Every alarm panel "phones home" to a monitoring station over the internet
using a protocol called **SIA DC-09**. When you're setting up or testing a
monitoring station, receiver, or integration, you normally need a real panel
on a bench to send test signals. This app replaces that panel: fill in three
fields, press one button, and a real burglary / fire / panic / test signal
arrives at your receiver — and you see in plain English whether it was
accepted.

![Screenshot of the simulator](docs/screenshot-light.png)

*Prefers dark? The app follows your system theme.*

## Download & run (no install)

1. **Download** the file for your system from the
   [latest release](https://github.com/PiMo131/sia-dc09-panel-simulator/releases/latest):
   - Windows: `sia-dc09-panel-simulator-windows.exe`
   - Linux: `sia-dc09-panel-simulator-linux` (`chmod +x` it, then run)
   - macOS (Apple Silicon): `sia-dc09-panel-simulator-macos`
2. **Double-click it.** Your browser opens the app automatically (it runs
   privately on your own computer — nothing goes to the internet except the
   test signals you send).
3. Fill in the receiver's **host**, **port**, and your **account ID**, pick an
   event, and press **Send test signal**.

> **Windows says "Windows protected your PC"?** That's SmartScreen being
> cautious because the file is new and unsigned. Click **More info → Run
> anyway**. The app is open source — you can read every line it runs, or
> build it yourself with `go build`.

### How do I know it worked?

| You see | Meaning | What to do |
|---|---|---|
| 🟢 **ACK** | The receiver accepted the signal. You're done. | Celebrate. |
| 🔴 **NAK** | The receiver answered but refused it. | Usually the **account ID isn't configured** on the receiver, the **clocks differ** by more than 40 s (enable NTP on both sides), or the **encryption key doesn't match**. |
| 🟠 **TIMEOUT** | Nothing answered. | Check host/port, TCP vs UDP, and firewalls in between. |
| 🟠 **ERROR** | Couldn't connect at all. | Wrong port, receiver not running, or connection refused by a firewall. |
| 🟠 **DUH** | Receiver can't handle the frame. | Try without a free-text message. |

Every log entry can be expanded to show the raw frames sent and received.

## Features

- **One file, no install** — a single native executable for Windows, Linux
  and macOS with an embedded web UI. No runtime, no dependencies, no admin
  rights.
- **Plaintext and encrypted** — AES-128/192/256 (`*SIA-DCS`), with the key
  entered exactly as configured on the receiver.
- **SIA-DCS and ADM-CID** — both DC-09 payload formats: SIA level-3 codes
  (`BA`, `FA`, …) or Contact ID (`1130 01 003`), auto-translated from the
  same event picker.
- **TCP and UDP** transports.
- **Human event picker** — "Burglary alarm (BA), zone 3", not hex strings.
  ~45 events: alarms, restores, arm/disarm, faults. An *Advanced* foldout
  accepts raw codes, free-text messages, and receiver/line numbers.
- **Demo sequence** — one click sends a realistic burglary → fire → fault →
  heartbeat → disarm → restore scenario.
- **Supervision heartbeats** — automatic `NULL` polls on a configurable
  interval, like a real supervised panel.
- **Plain-language verdicts** — color-coded ACK/NAK/timeout with hints about
  what to fix, plus round-trip latency for every signal.
- **Multiple accounts** — every account gets its own sequence counter; send
  as several panels from one window.
- Settings are remembered in a small JSON file next to the executable.
- Free, open source (MIT), no telemetry, no accounts, no license keys.

## How it's tested

This simulator is verified against
[pysiaalarm](https://github.com/eavanvalkenburg/pysiaalarm) — the reference
open-source DC-09 receiver implementation that also powers Home Assistant's
SIA integration. On every commit, CI starts a **real pysiaalarm receiver**
and asserts that every frame this app produces (plaintext + AES-encrypted,
SIA-DCS + ADM-CID, TCP + UDP, events + heartbeats) is parsed and **ACK**ed,
that wrong accounts are **NAK**ed, and that the CRC matches pysiaalarm's
reference implementation bit-for-bit. It has also been tested against a
commercial VMS's DC-09 receiver.

## Alternatives

We looked for an existing free, GUI, non-technical-user-friendly DC-09
simulator before building this — full notes in
[docs/research.md](docs/research.md). Honest summary:

- [fioletoven/dc09](https://github.com/fioletoven/dc09) — excellent Rust
  **CLI** dialler + receiver simulators (AES, ADM-CID, UDP, multi-dialler).
  If you live in a terminal, use it happily; it's the closest thing to this
  app without a GUI.
- [jvanovost/dc09_spt](https://github.com/jvanovost/dc09_spt) — thorough
  Python dialler **library** (EN 50136 path polling), dormant since 2024.
- **Micro Seven DC09Tester** — commercial Windows GUI, ~$400–500/yr lease.
- [pysiaalarm](https://github.com/eavanvalkenburg/pysiaalarm) — the receiver
  side (and our test oracle). Ships no sender.

Nothing free with a GUI that an installer can just download and double-click
existed — that's the gap this fills.

## Roadmap

- Scenario scripting (event / delay tables, loop N times, JSON import-export)
- Receiver presets and a partition (group) field for ADM-CID
- DC-09 2007/2013/2026 framing variants (timestamp omission, etc.)
- Multiple simultaneous heartbeat targets

## For developers

```bash
go run .                 # start locally (opens your browser)
go test ./...            # unit tests (CRC vectors, frame format, AES shape)
# oracle tests against a real pysiaalarm receiver:
CGO_ENABLED=0 go build -o sia-sim .
pip install -r oracle/requirements.txt
SIA_SIM_BIN=$PWD/sia-sim python -m pytest oracle/ -v
```

Flags: `--listen 127.0.0.1:PORT` (fixed UI port), `--no-browser`, `--version`.
The web UI binds to localhost only and refuses cross-origin requests.

---

Free tool by **[ECOTAX](https://www.ecotax.nl)** — no warranty. Simulator
only: it *sends* panel signals; it is not a receiver. MIT licensed.
