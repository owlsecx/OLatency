<h1 align="center">🦉 OLatency</h1>

<p align="center"><b>Latency &amp; Jitter Monitor</b><br/>
TCP RTT · HTTP TTFB · DNS · multi-target · SLA gates · export</p>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-Linux-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/Category-ONet-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/License-GPL--3.0--only-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/Go-1.22%2B-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/OwlSec-Toolkit-0a0a0a?style=flat-square&labelColor=b30000"/>
  <img src="https://img.shields.io/badge/Version-2.0.0-0a0a0a?style=flat-square&labelColor=b30000"/>
</p>

<p align="center">
  <a href="https://github.com/owlsecx/OLatency/releases/tag/v2.0.0"><b>⬇️ Download v2.0.0</b></a> ·
  <a href="https://owlsec.org"><b>owlsec.org</b></a>
</p>

---

> ⚠️ **AUTHORISED USE ONLY** — Measure only hosts and services you own or are authorised to probe. Unauthorised use is illegal.

---

## 📌 Overview

> 🔓 **OLatency is fully open source.** The complete source code is published in
> this repository under the GNU GPL-3.0. Nothing is hidden: read it, build it, audit it.

`ping` tells you ICMP is up. OLatency tells you what your service actually feels like: the TCP handshake RTT to a port, the HTTP time-to-first-byte of a URL, DNS resolution time — with percentiles, jitter and a live sparkline, not just an average. It compares targets head to head, probes a whole list in parallel and ranks them, and can gate a pipeline on an SLA so a slow or lossy link fails a check instead of quietly degrading.

---

## 💭 Why I built this

ping tells you ICMP is up; it does not tell you what a service feels like. I wanted TCP handshake RTT, HTTP TTFB and DNS timing with percentiles, jitter and an SLA gate I could drop into a pipeline. That is OLatency.

— Khaled.s.Haddad

---

## ✨ Features

- **TCP handshake RTT** with percentiles and jitter
- **HTTP TTFB** and **DNS** resolution timing
- **Compare / multi-target** probes ranked fastest-first
- **SLA gates** for CI and pipelines
- CSV / JSON export, live sparkline in the TUI
- Interactive menu, demo and built-in self-test
- Standard library only — one static binary, fully offline
- **HTML report** with the samples drawn in order
- **Comparison** with an earlier run: average, p95, jitter and loss, before and now

---

## ⚙️ Requirements

- **Linux**
- From source: Go 1.22 or newer (standard library only)

---

## 📥 Install / Download

**Prebuilt Linux x86-64 binary** — download `OLatency` from the
[v2.0.0 release](https://github.com/owlsecx/OLatency/releases/tag/v2.0.0):

```bash
chmod +x OLatency
./OLatency
```

**From source:**

```bash
git clone https://github.com/owlsecx/OLatency.git
cd OLatency
go build -o OLatency .
./OLatency
# or install it into your Go bin directory:
go install github.com/owlsecx/OLatency@latest
```

---

## 🚀 Usage

```bash
# TCP handshake RTT, 50 samples, exported to CSV
OLatency --monitor 1.1.1.1:443 --samples 50 --export rtt.csv

# HTTP time-to-first-byte
OLatency --http https://example.com --samples 20

# DNS resolution latency, exported
OLatency --dns example.com --samples 20 --export dns.json

# head-to-head between two targets
OLatency --compare 1.1.1.1,8.8.8.8

# probe a whole set in parallel, ranked fastest-first
OLatency --targets 1.1.1.1,8.8.8.8,9.9.9.9 --samples 15

# save a run, compare a later one with it
OLatency --monitor 1.1.1.1 --export monday.json
OLatency --monitor 1.1.1.1 --baseline monday.json --export today.html
```

Run `OLatency` with no flags for the interactive menu. `--help` lists every flag.

Exit codes: `0` done, `1` no reply or a file error, `2` wrong usage, `3` the SLA was missed.

---

---

## 🗂️ Project layout

```
main.go      flags, CLI modes and the demo
ui.go        colours, banner, prompts, tables and the sparkline
measure.go   TCP RTT, HTTP TTFB, stats/percentiles, ranking, SLA and export
tui.go       interactive menu and per-mode screens
help.go      in-app help pages
selftest.go  self-tests
report.go    CSV / JSON / HTML export and the comparison of two runs
html.go      the page frame of the HTML report
```

---

## 🔍 Transparency

OLatency is fully open source: the complete code is in this repository, so you can
read exactly what it does. **No telemetry, no analytics, no licence check-in.**
It uses only the Go standard library. Verify it yourself — read the source.

Release signing, GPL compliance and vulnerability reporting:
[**TRUST.md**](https://github.com/owlsecx/owl-os/blob/main/TRUST.md)

---

## 🤝 Feedback and security

Report suspected vulnerabilities privately to **team@owlsec.org**. See the [security policy](https://github.com/owlsecx/owl-os/blob/main/SECURITY.md).

For non-security bugs and suggestions, [open an issue](https://github.com/owlsecx/OLatency/issues). Pull requests are welcome.

---

## 📦 Part of OwlSec Toolkit

This tool is part of the [OwlSec collection](https://github.com/owlsecx/owl-os#tools) of 313 open-source tools. [Owl OS 1.0 Security Core](https://owlsec.org) includes 275+ original tools and 100+ industry-standard tools.

🔗 [owlsec.org](https://owlsec.org)

---

## ©️ License

© 2026 Khaled.s.Haddad / Owlsec LLC

Released under the [GNU General Public License v3.0 only](LICENSE) (SPDX: `GPL-3.0-only`).
