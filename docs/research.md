# SIA DC-09 Panel Simulator — Prior-Art Research

*Research date: 2026-07-08. All findings below were verified by fetching the linked source (GitHub repo/README, GitHub API, or vendor page) or, where noted, from search-result snippets when the site could not be fetched directly. No tool listed here is invented; each has a source URL in section 6.*

**Scope:** tools that simulate the *panel/dialler (transmitter) side* of ANSI/SIA DC-09 — i.e., send SIA-DCS / ADM-CID event frames over TCP/UDP to an alarm receiving centre (ARC) receiver. Receiver-side software is listed only where relevant as test counterparts.

---

## 1. Tools found

### 1a. Panel/dialler simulators (direct competitors)

| Tool | Type / License | Cost | Interface | Platforms | AES | ADM-CID | UDP | Heartbeats | Scripting / multi-account | Status |
|---|---|---|---|---|---|---|---|---|---|---|
| **fioletoven/dc09** — "DC09 Dialler and Receiver simulators" | Open source (MIT), Rust | Free | **CLI** (+ Docker) | Cross-platform (build from source; Dockerfiles provided) | Yes — "optional encryption with a user-provided key (16, 24, or 32 bytes)" (AES-128/192/256), per-account keys | Yes (`--token ADM-CID`) | Yes (`--udp` flag; TCP default) | Yes — null/heartbeat messages, configurable response mode | JSON config with per-account keys/settings; `--diallers N` spawns multiple concurrent diallers; message repetition, custom sequence numbers, timeouts. Bundled receiver validates and answers ACK/NAK/DUH, has HTTP API + Prometheus metrics | Active — v0.2.0 released 2026-03-07; 4 stars |
| **jvanovost/dc09_spt** — Python SPT (dialler) classes | Open source, Python; on PyPI as `dc09-spt` | Free | **CLI / library** (example app included) | Anywhere Python runs | Yes — AES-128 or AES-256 | Yes — SIA-DCS and ADM-CID (`spt.send_msg('ADM-CID', {...})`) | Yes | Yes — polls main + backup paths per EN 50136-1, routine/timed messages, configurable intervals, up to 4 paths per dialler | Example app creates independent diallers with configurable polling/routine messages; queued events re-sent until acknowledged; tracks receiver time offset | Dormant — last push 2024-07-30; 41 stars (most-starred DC-09 dialler project) |
| **Micro Seven DC09Tester / DC09Tester-EQT** | Commercial, closed source | **Paid lease**: $400/yr (basic), $500/yr (EQT encrypted version, US companies only); 1-week demo $250/$300 | Windows desktop app | Windows | EQT version only: AES 128/192/256 | Yes — Contact-ID and SIA-FORMAT IP messages | Site indicates IP alarm messages both directions (TCP/UDP specifics not confirmed — site has a TLS/cert error; details from vendor pages via search and price list) | Programmable sequence/receiver/account/timestamp fields; DC-09 2007 and 2013 variants | Transmitter **and** receiver in one tester | Niche vendor; site dated. Also sells hardware receiver/dialler simulators (LS15-E, ER15A) |
| **ATS Elektronik "SIA-Simulation"** (`de.atselektronik.siatester`) | Freeware, closed source | Free | **GUI (Android app)** | Android only | Not documented | Yes — "sends test messages in ANSI/SIA DC09 or ADM-CID Protocol to an alarm receiving device" | Not documented | Not documented | None documented | Abandoned — v1.0, last update 2018-02-13, ~5+ installs |
| **opc0de/AlarmSim** — "SIA IP Encrypted protocol simulator" | Open source (no license file), C++/Qt | Free | **GUI** (Qt desktop, Windows installer script) | Windows (Qt) | Claims encrypted SIA IP | Unknown | Unknown | Unknown | None | Dead — 2 commits, last activity 2012, no README, 2 stars |

### 1b. Protocol libraries (building blocks, not end-user tools)

| Library | Language / License | Notes |
|---|---|---|
| **Swissdotnet/sia-dc-09-library** (mirrored at **SIA-Intrusion-Subcommittee/sia-dc-09-library**) | Java; dual-licensed — Polyform **Noncommercial** 1.0.0, commercial use requires a paid license from Swissdotnet | The library SIA itself publicized in Aug 2025 ("open-source library for ANSI/SIA DC-09"). Covers both transmission and reception; modular (parsing/commons/server/client); has manual test classes incl. a UDP client, but **no end-user simulator tool**. 9 stars. Note: the noncommercial license means it is *not* OSI open source. |
| **eavanvalkenburg/pysiaalarm** | Python, receiver-side | 55 stars, actively maintained (Jan 2026), powers the Home Assistant SIA integration. **Receiver only.** Its shipped test utilities (`tests/run.py`, `run_aio.py`, `run_re.py`) are receiver servers and regex/parsing demos — verified by reading them: `run.py` starts a `SIAClient` listener and collects events for 20 min; `run_re.py` parses hard-coded sample frames (incl. encrypted). **pysiaalarm ships no panel-simulator/sender utility.** Its internal `SIAEvent`/crypto code could nonetheless serve as a reference for frame format and CRC. |
| **thomas-hauth (Arduino-SIA-DC-09)**, **SiaWebhook (C#)**, **py-sia-dc-07** | Various | Small parse/compose libraries found via GitHub search; none is a usable simulator tool. |

### 1c. Receiver-side software (useful as *test counterparts* for the new app, not competitors)

| Tool | Notes |
|---|---|
| **fioletoven/dc09 receiver** | CLI receiver sim; ACK/NAK/DUH modes switchable at runtime via HTTP API; Prometheus metrics. Ideal CI counterpart. |
| **artis101/sia-dc09-dev-receiver** | Rust "development receiver for SIA DC-09 … for testing alarm integrations", pushed 2026-04-28. |
| **NiftyTools "DC09 SIA-IP Receiver"** | Free Windows GUI receiver, explicitly "No Frills — No Encryption support". |
| **AlarmFront SIA DC09 IP Receiver** | Commercial Windows GUI receiver (demo on request); supports AES, ADM-CID, heartbeats. |
| **ioBroker.sia** (npm) / **node-red-contrib-sia-ultimate** / **Home Assistant SIA integration** | Open-source receiver integrations. ioBroker.sia documents SIA-DCS, \*SIA-DCS, ADM-CID, \*ADM-CID over TCP/UDP with AES-128/192/256 hex keys — a good checklist of what real receivers expect. |
| **evalink talos virtual SIA DC-09 receiver** | Commercial SaaS virtual receiver. |
| **Sur-Gard SG-System I–5, Bold Manitou, MCDI SECURITHOR, EBS OSM.Server** | Full ARC receiver/automation platforms. Searches found **no public DC-09 panel-simulator utility shipped by any of them** — Manitou offers "on-test" workflow features and a Universal Connector, MCDI sells the DT42 receiver, EBS's OSM.Server became free (annual license) in Aug 2025 — all receiver-side. Nothing verifiable was found for "F1/WBB" or "ESM" branded test tools in public web sources. |

---

## 2. Feature-gap analysis vs the planned app

Planned app: **free, open-source, standalone Go binary with embedded web GUI, noob-friendly (download → double-click → fill 3 fields → send), TCP/UDP SIA-DCS to an ARC receiver.**

| Capability | Best existing coverage | Gap for planned app |
|---|---|---|
| Free + open source panel simulator | fioletoven/dc09, dc09_spt | Covered — but **CLI only** |
| **GUI** | DC09Tester (paid, Windows), ATS app (Android, abandoned, 2018), AlarmSim (dead, 2012) | **No free, current, desktop/cross-platform GUI exists — this is the gap** |
| Single-binary, zero-install | None (Rust build/Docker; Python + pip; Windows installers) | Open |
| AES-128/192/256 encrypted mode | fioletoven/dc09, dc09_spt, DC09Tester-EQT | Table stakes — must have to be credible |
| ADM-CID (Contact ID over DC-09) | fioletoven/dc09, dc09_spt, DC09Tester, ATS app | Table stakes |
| UDP transport | fioletoven/dc09, dc09_spt | Table stakes |
| Periodic heartbeats / null polls (EN 50136-style supervision) | dc09_spt (most complete: main+backup path polling), fioletoven/dc09 | Expected by real ARCs; needed for realistic supervision testing |
| Response validation (ACK/NAK/DUH parsing, timestamp handling) | fioletoven receiver side; dc09_spt checks answers before dequeuing | Differentiator when paired with a friendly UI (show "receiver said ACK in 43 ms") |
| Latency stats / metrics | fioletoven/dc09 (Prometheus, receiver side) | Open on the dialler side — easy win |
| Multiple simultaneous panels/accounts | fioletoven/dc09 (`--diallers`, per-account JSON) | Nice-to-have; CLI-only today |
| Scenario scripting (event sequences) | Partially: fioletoven JSON config, message repetition | No tool offers user-friendly scenario playback |
| DC-09 spec revisions | DC09Tester covers 2007 + 2013. **SIA published a 2026 revision of DC-09 (March 2026)** | Worth tracking the 2026 revision for correctness claims |

---

## 3. Features to adopt, ranked by value ÷ effort

1. **ADM-CID + SIA-DCS message types** (high value, low effort) — every credible tool has both; many ARCs provision accounts as Contact ID. Without ADM-CID the app fails the most common test case.
2. **TCP + UDP transport** (high value, low effort) — trivially cheap in Go; both are used in the field (UDP is common for events).
3. **ACK/NAK/DUH response parsing with plain-English verdict + round-trip latency display** (high value, low effort) — no existing tool surfaces this in a friendly way; it is exactly what an integrator on-site needs ("the receiver accepted it, in 43 ms" vs a raw hex dump). Include raw frame log as an expandable view.
4. **AES-128/192/256 encrypted mode (\*SIA-DCS / \*ADM-CID) with hex-key input** (high value, medium effort) — required for parity with fioletoven/dc09, dc09_spt and DC09Tester-EQT, and for testing real encrypted receiver lines. Match ioBroker.sia's convention (32/48/64 hex chars) so keys copy-paste across tools.
5. **Periodic automatic heartbeat/null polls with configurable interval** (high value, medium effort) — receivers flag supervised accounts as failed without them; dc09_spt shows the reference behaviour (EN 50136-1 polling).
6. **Multiple simultaneous panels/accounts** (medium value, medium effort) — fioletoven proves demand (`--diallers`); useful for load/soak testing a receiver. Keep it out of the "3 fields" happy path; hide behind an "advanced" tab.
7. **Scenario scripting / repeat-and-interval event sequences** (medium value, higher effort) — a simple "send burglary, wait 5 s, send restore, loop N times" table beats full scripting; ship JSON import/export for parity with fioletoven configs.
8. **DC-09 2007/2013 framing options** (timestamp inclusion, sequence handling) and awareness of the **2026 revision** (medium value, low-medium effort) — DC09Tester sells this as a feature; needed when receivers are picky about timestamp windows/NAK-and-retry behaviour.
9. **Receiver presets + copyable examples** (noob value, low effort) — presets for common receiver defaults (ports, e.g. the frequently cited UDP 2001) reduce the three fields to near-zero.

Anti-features (skip for v1): Prometheus metrics on the *simulator*, multi-path main/backup routing (dc09_spt territory, ARC-grade SPT emulation, not integrator testing), and building a receiver into the same app (plenty exist; maybe later as a "loopback self-test").

---

## 4. Repo-name recommendation

**Collision check (GitHub API, 2026-07-08):**
- `sia-dc09-panel-simulator` — **not taken**; no repo of this or a confusingly similar name exists.
- Search `dc09 in:name` returns only: `fioletoven/dc09`, `jvanovost/dc09_spt`, `artis101/sia-dc09-dev-receiver`, plus unrelated noise. Search `panel-simulator in:name` returns only solar-panel/aircraft-panel projects — nothing alarm-related.
- Nearby names in the space: `dc09` (taken, the Rust simulator), `dc09_spt`, `sia-dc-09-library` (Swissdotnet/SIA), `pysiaalarm`.

**Recommendation:** `sia-dc09-panel-simulator` is available, unambiguous, and keyword-perfect for discovery (contains all three search terms people actually use: *sia*, *dc09*, *simulator*). Use it. If a shorter name is preferred, `sia-dc09-sim` is also free; avoid bare `dc09-simulator` (too close to `fioletoven/dc09`, which describes itself as "DC09 … simulators"). Add GitHub topics `sia-dc-09`, `dc09`, `alarm`, `simulator`, `sia-dcs`, `adm-cid` — the existing `siadc-09` topic page is nearly empty, so topic tagging will dominate discovery.

---

## 5. Verdict: does a better free tool already exist?

**No — the specific niche (free + GUI + non-technical installer) is empty, but the protocol-engine niche is not.**

Honest assessment:

- **If the user can run a CLI or Docker, `fioletoven/dc09` already does almost everything** the planned app will do at the protocol level: TCP/UDP, AES, ADM-CID, heartbeats, multi-dialler, JSON scenarios, even a matching receiver. It is MIT-licensed, actively maintained (v0.2.0, March 2026), and is the benchmark to beat — or the codebase to study. It has 4 stars and zero discoverability, and it is emphatically not usable by a non-technical installer.
- The only GUI options are: **DC09Tester** (paid, ~$400–500/yr lease, Windows, dated vendor site), an **Android app from 2018** with v1.0 and single-digit installs, and a **dead 2012 Qt project** with no README. None passes "download, double-click, fill 3 fields, press send" on a modern laptop.
- Receiver vendors (Sur-Gard/DSC, Bold, MCDI, EBS, evalink) publish receiver software and on-test workflows, **not** freely downloadable panel simulators.
- pysiaalarm — the most popular open-source DC-09 project — is receiver-only and ships no sender utility, which itself signals the transmitter-side tooling gap.

So the planned app's value proposition is real, provided it (a) matches the protocol table stakes above (AES, ADM-CID, UDP, heartbeats), and (b) is genuinely one binary with an embedded UI. The competition is one obscure Rust CLI and a $400/yr Windows lease.

Suggested positioning line: *"Everything fioletoven/dc09 can send, but in one double-clickable binary with a web UI a non-technical installer can use."*

---

## 6. Sources

- https://github.com/fioletoven/dc09 — DC09 Dialler and Receiver simulators (Rust, MIT)
- https://github.com/jvanovost/dc09_spt and https://github.com/jvanovost/dc09_spt/blob/master/README.md — Python SIA-DC09 SPT/dialler
- https://pypi.org/project/dc09-spt/ — PyPI package for dc09_spt
- https://github.com/eavanvalkenburg/pysiaalarm — pysiaalarm (receiver library)
- https://github.com/eavanvalkenburg/pysiaalarm/blob/master/tests/run.py and .../tests/run_re.py — pysiaalarm shipped test utilities (verified receiver/parser only)
- https://pypi.org/project/pysiaalarm/ — pysiaalarm on PyPI
- https://github.com/Swissdotnet/sia-dc-09-library — Java ANSI/SIA DC-09 library (Polyform Noncommercial + commercial dual license)
- https://github.com/SIA-Intrusion-Subcommittee — SIA org hosting the DC-09 library fork
- https://www.securityindustry.org/2025/08/26/sia-releases-open-source-library-for-ansi-sia-dc-09-implementation/ — SIA press release on the library
- https://www.securityindustry.org/2026/03/03/security-industry-association-releases-2026-revision-to-dc-09-standard/ — DC-09 2026 revision
- http://microseveninc.com/DC09Tester.htm and http://www.microseveninc.com/DC09TesterEQT.htm and http://www.microseveninc.com/price8h.htm — Micro Seven DC09Tester / -EQT and pricing (site has TLS cert issue; details via search snippets of these pages)
- http://www.microseveninc.com/alarmreceivers.htm and http://www.microseveninc.com/brochIP107.htm — Micro Seven hardware simulators (LS15-E, ER15A)
- https://apkcombo.com/sia-simulation/de.atselektronik.siatester/ — ATS Elektronik "SIA-Simulation" Android app
- https://github.com/opc0de/AlarmSim — AlarmSim (Qt GUI, 2012)
- https://github.com/artis101/sia-dc09-dev-receiver — Rust dev receiver for DC-09
- https://niftytools.co.uk/niftydc09.html — free Windows DC09 SIA-IP receiver
- https://alarmfront.com/articles/sia-software.html — AlarmFront SIA DC09 IP receiver software
- https://github.com/schmupu/ioBroker.sia and https://www.npmjs.com/package/iobroker.sia — ioBroker SIA server (AES key conventions)
- https://github.com/Supergiovane/node-red-contrib-sia-ultimate — Node-RED SIA-DCS receiver
- https://www.home-assistant.io/integrations/sia/ — Home Assistant SIA integration
- https://www.evalink.io/marketplace/virtual-sia-dc-09-receiver and https://documentation.evalink.io/talos/admin/work-with-integrations/alarm-transmitter-integrations/configure-virtual-receivers/virtual-galaxy-receiver-integration/sia-dc09-specifics/ — evalink virtual receivers
- https://www.boldgroup.com/alarm-monitoring-software/manitou/ and https://www.boldgroup.com/alarm-monitoring-software/manitou-modules/ — Bold Manitou (receiver-side)
- https://securithor.com/features-and-description/ and https://mcdi.com/ — MCDI SECURITHOR / DT42 (receiver-side)
- https://ebssmart.com/knowledge-zone/software — EBS OSM.Server (receiver-side; free annual license since Aug 2025)
- https://www.tycosecurityproducts.in/Virtual-Receiver-SG-System-II.php — Sur-Gard virtual receiver
- GitHub API collision checks: https://api.github.com/search/repositories?q=dc09+in:name , ...?q=sia-dcs+OR+%22sia+dc-09%22 , ...?q=panel-simulator+in:name , ...?q=sia+simulator
