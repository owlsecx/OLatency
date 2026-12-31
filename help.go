package main

import (
	"fmt"
	"strings"
)

// ---------------------------------------------------------------------------
// Help & Usage  (interactive menu [H])
// ---------------------------------------------------------------------------

type owlHelpItem struct{ key, text string }

func owlHelpWrap(s string, width int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		for _, w := range words {
			if cur != "" && len([]rune(cur))+1+len([]rune(w)) > width {
				out = append(out, cur)
				cur = w
			} else if cur == "" {
				cur = w
			} else {
				cur += " " + w
			}
		}
		out = append(out, cur)
	}
	return out
}

func owlHelpTitle(t string) {
	fmt.Println()
	fmt.Println("  " + col("▸ "+t, B+CY))
}

func owlHelpPara(lines []string) {
	for _, l := range lines {
		for _, w := range owlHelpWrap(l, 60) {
			fmt.Println("    " + col(w, W))
		}
	}
}

func owlHelpRows(items []owlHelpItem) {
	kw := 0
	for _, it := range items {
		if n := len([]rune(it.key)); n > kw {
			kw = n
		}
	}
	for _, it := range items {
		k := "[" + it.key + "]" + strings.Repeat(" ", kw-len([]rune(it.key)))
		for i, w := range owlHelpWrap(it.text, 56-kw) {
			if i == 0 {
				fmt.Println("    " + col(k, YLW+B) + "  " + col(w, W))
			} else {
				fmt.Println("    " + strings.Repeat(" ", kw+2) + "  " + col(w, W))
			}
		}
	}
}

func owlHelpRule() { fmt.Println(col(strings.Repeat("─", 66), CY)) }

func tuiHelp() {
	clear()
	banner()
	owlHelpRule()
	fmt.Println("  " + col("⬡  Help & Usage — "+APPNAME, B+CY))
	owlHelpRule()
	owlHelpTitle("WHAT IT DOES")
	owlHelpPara(owlHelpAbout)
	owlHelpTitle("HOW TO USE THE MENU")
	owlHelpPara(owlHelpFlow)
	owlHelpTitle("MENU OPTIONS")
	owlHelpRows(owlHelpMenu)
	owlHelpTitle("TIPS")
	owlHelpRows(owlHelpTips)
	fmt.Println()
	owlHelpRule()
	fmt.Println("  " + col("Next page: command-line flags & copy-paste examples", DIM))
	pause()
	clear()
	usage()
	fmt.Println()
	fmt.Println("  " + col("Tip: the same reference is printed by  "+APPNAME+" --help", DIM))
	pause()
}

var owlHelpAbout = []string{
	"OLatency measures network round-trip latency and its variation (jitter) without root or raw sockets. It times the TCP three-way handshake to a host:port as a portable RTT probe, times DNS name resolution, and can race two targets head-to-head.",
	"A \"connection refused\" still proves the packet round-tripped, so it counts as a reachable, timed sample. Everything is computed from the Go standard library.",
}

var owlHelpFlow = []string{
	"Type the number of an option and press Enter. Each option asks for a target and a sample count; press Enter to accept the default shown in brackets. [H] opens this help, [0] or q quits.",
	"Targets are host or host:port (default port 443). The live monitor draws a sparkline that scales to the recent window; final statistics include min/avg/p95/max, standard deviation, mdev, jitter and loss.",
}

var owlHelpMenu = []owlHelpItem{
	{"1", "Live monitor: probe one target repeatedly with TCP-handshake RTT, drawing a live sparkline and running average, then a full statistics table. Offers to export the samples."},
	{"2", "DNS latency: time repeated resolutions of a hostname through the system resolver and summarise them."},
	{"3", "Compare targets: probe two hosts the same number of times and show which is faster on average, with per-target jitter and loss."},
	{"4", "HTTP TTFB: measure the time-to-first-byte of an HTTP(S) endpoint (DNS+connect+TLS+server), with the last HTTP status code."},
	{"5", "Multi-target rank: probe many TCP targets in parallel and rank them fastest-first; unreachable hosts sink to the bottom."},
}

var owlHelpTips = []owlHelpItem{
	{"*", "Jitter here is the mean of successive RTT differences (the ITU-T packet-delay-variation estimate), not the standard deviation."},
	{"*", "TCP-handshake RTT includes connection setup, so it is a little higher than ICMP ping but needs no privileges and traverses most firewalls on port 443."},
	{"*", "--quiet on the CLI prints only the average ms, handy in scripts: MS=$(OLatency --monitor host --quiet)."},
	{"*", "p95 is the 95th-percentile latency — a better tail-latency signal than max for noisy links."},
	{"*", "--export FILE saves the per-sample series + summary as .csv, .json or .html (chosen by extension); every menu run also offers this."},
	{"*", "--baseline FILE compares the run with an earlier .json export of the same target: average, p95, jitter and loss, before and now."},
	{"*", "--sla-avg MS and --sla-loss PCT turn OLatency into a CI/monitoring gate: it exits 3 if the threshold is breached."},
	{"*", "--targets a,b,c ranks many endpoints in parallel — handy for picking the closest mirror or resolver."},
}
