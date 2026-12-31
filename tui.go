package main

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Interactive handlers
// ---------------------------------------------------------------------------

func doMonitor() {
	clear()
	banner()
	header("Live Latency + Jitter Monitor")
	target := parseHostPort(prompt("target host[:port] (default :443)"), "443")
	if target == "" {
		return
	}
	n := atoiDef(prompt("samples (default 30)"), 30)
	clear()
	banner()
	info("Live latency monitor → " + target + "  (TCP handshake RTT)")
	fmt.Println()
	samples, st := monitor(target, n, true)
	fmt.Print("\n\n")
	statsTable(st, n, len(samples))
	maybeExport("TCP latency", []run{{target, n, samples, st}})
	pause()
}

func doDNSLatency() {
	clear()
	banner()
	header("DNS Resolution Latency")
	host := prompt("hostname to resolve (e.g. example.com)")
	if host == "" {
		return
	}
	n := atoiDef(prompt("samples (default 10)"), 10)
	clear()
	banner()
	info("DNS resolution latency for " + host)
	fmt.Println()
	var samples []float64
	r := &net.Resolver{}
	for i := 0; i < n; i++ {
		start := time.Now()
		_, err := r.LookupHost(context.Background(), host)
		el := float64(time.Since(start).Microseconds()) / 1000.0
		if err == nil {
			samples = append(samples, el)
			fmt.Printf("  q%2d  %s %.2fms\n", i+1, col("ok", GRN), el)
		} else {
			fmt.Printf("  q%2d  %s %s\n", i+1, col("fail", R), err.Error())
		}
		time.Sleep(150 * time.Millisecond)
	}
	fmt.Println()
	st := calcStats(samples, n)
	statsTable(st, n, len(samples))
	maybeExport("DNS latency", []run{{host, n, samples, st}})
	pause()
}

func doCompare() {
	clear()
	banner()
	header("Compare Two Targets Head-to-Head")
	a := parseHostPort(prompt("target A host[:port] (default :443)"), "443")
	b := parseHostPort(prompt("target B host[:port] (default :443)"), "443")
	if a == "" || b == "" {
		return
	}
	n := atoiDef(prompt("samples each (default 15)"), 15)
	clear()
	banner()
	info(fmt.Sprintf("Comparing %s  vs  %s", a, b))
	fmt.Println()
	var sa, sb []float64
	for i := 0; i < n; i++ {
		if r, ok := tcpRTT(a, 2*time.Second); ok {
			sa = append(sa, r)
		}
		if r, ok := tcpRTT(b, 2*time.Second); ok {
			sb = append(sb, r)
		}
		fmt.Printf("\r  progress %d/%d", i+1, n)
		time.Sleep(150 * time.Millisecond)
	}
	fmt.Print("\n\n")
	st1, st2 := calcStats(sa, n), calcStats(sb, n)
	table([]string{"Metric", "A: " + a, "B: " + b}, [][]string{
		{"Avg", msText(st1.mean, len(sa)), msText(st2.mean, len(sb))},
		{"Min", msText(st1.min, len(sa)), msText(st2.min, len(sb))},
		{"p95", msText(st1.p95, len(sa)), msText(st2.p95, len(sb))},
		{"Max", msText(st1.max, len(sa)), msText(st2.max, len(sb))},
		{"Jitter", msText(st1.jitter, len(sa)), msText(st2.jitter, len(sb))},
		{"Loss", fmt.Sprintf("%.0f %%", st1.loss), fmt.Sprintf("%.0f %%", st2.loss)},
	})
	fmt.Println()
	switch {
	case len(sa) == 0 && len(sb) == 0:
		warnMsg("neither target responded")
	case len(sa) == 0:
		okMsg("only B responded")
	case len(sb) == 0:
		okMsg("only A responded")
	case st1.mean < st2.mean:
		okMsg(fmt.Sprintf("A is faster by %.2f ms avg", st2.mean-st1.mean))
	case st2.mean < st1.mean:
		okMsg(fmt.Sprintf("B is faster by %.2f ms avg", st1.mean-st2.mean))
	default:
		info("both targets are equal on average")
	}
	maybeExport("Comparison", []run{{a, n, sa, st1}, {b, n, sb, st2}})
	pause()
}

func doHTTP() {
	clear()
	banner()
	header("HTTP(S) Time-To-First-Byte")
	url := prompt("URL or host (e.g. example.com or https://site/path)")
	if url == "" {
		return
	}
	n := atoiDef(prompt("samples (default 10)"), 10)
	clear()
	banner()
	info("HTTP TTFB → " + url)
	fmt.Println()
	samples, st, code := monitorHTTP(url, n)
	if len(samples) == 0 {
		errMsg("no successful requests (check URL / connectivity)")
		pause()
		return
	}
	info("Sparkline:  " + col(sparkline(samples), CY) + "   last HTTP status: " + strconv.Itoa(code))
	fmt.Println()
	statsTable(st, n, len(samples))
	maybeExport("HTTP latency", []run{{url, n, samples, st}})
	pause()
}

func doMulti() {
	clear()
	banner()
	header("Multi-Target Ranking")
	raw := prompt("targets, comma-separated (host[:port],...)")
	if strings.TrimSpace(raw) == "" {
		return
	}
	var targets []string
	for _, t := range strings.Split(raw, ",") {
		if hp := parseHostPort(t, "443"); hp != "" {
			targets = append(targets, hp)
		}
	}
	if len(targets) == 0 {
		return
	}
	n := atoiDef(prompt("samples each (default 10)"), 10)
	clear()
	banner()
	info(fmt.Sprintf("Probing %d targets × %d samples (parallel)…", len(targets), n))
	fmt.Println()
	rows := [][]string{}
	var runs []run
	for i, r := range multiTarget(targets, n) {
		runs = append(runs, run{r.target, r.n, r.samples, r.st})
		status := fmt.Sprintf("%.2f ms", r.st.mean)
		if r.ok == 0 {
			status = col("unreachable", R)
		}
		rows = append(rows, []string{
			fmt.Sprintf("%d", i+1), r.target, status,
			strings.TrimSuffix(msText(r.st.p95, r.ok), " ms"), strings.TrimSuffix(msText(r.st.jitter, r.ok), " ms"),
			fmt.Sprintf("%.0f%%", r.st.loss),
		})
	}
	table([]string{"Rank", "Target", "Avg", "p95", "Jitter", "Loss"}, rows)
	maybeExport("Multi-target", runs)
	pause()
}

func maybeExport(mode string, runs []run) {
	var diff []change
	when := ""
	if p := strings.TrimSpace(prompt("compare with an earlier .json report? (path or blank)")); p != "" {
		old, t, err := readBaseline(p)
		if err != nil {
			errMsg(err.Error())
		} else {
			diff, when = changes(old, runs), t
			if when == "" {
				when = "an unknown time"
			}
			showChanges(diff, when)
			fmt.Println()
		}
	}
	out := strings.TrimSpace(prompt("export to file? (.csv/.json/.html path or blank)"))
	if out == "" {
		return
	}
	if err := writeReport(out, mode, runs, diff, when); err != nil {
		errMsg(err.Error())
	} else {
		okMsg("Wrote " + out)
	}
}

// ---------------------------------------------------------------------------
// Interactive menu
// ---------------------------------------------------------------------------

func menu(title string, items [][2]string) string {
	clear()
	banner()
	fmt.Println("  " + col("⬡  "+title, B+CY))
	fmt.Println()
	for i, it := range items {
		fmt.Println("  " + col(pad(fmt.Sprintf("[%d]", i+1), 4), CY+B) + "  " +
			col(pad(it[0], 28), W) + col("─ "+it[1], DIM))
	}
	fmt.Println()
	fmt.Println("  " + col(pad("[H]", 4), YLW+B) + "  " + col(pad("Help & Usage", 28), W) + col("─ How to use, every option, CLI flags & examples", DIM))
	fmt.Println("  " + col(pad("[0]", 4), R+B) + "  " + col(pad("Exit", 28), W) + col("─ Quit "+APPNAME, DIM))
	fmt.Println()
	rule()
	return prompt("Select option")
}

func interactive() {
	for {
		c := menu("Main Menu", [][2]string{
			{"Live monitor", "TCP handshake RTT + jitter, live sparkline"},
			{"DNS latency", "time repeated hostname resolutions"},
			{"Compare targets", "two hosts head-to-head"},
			{"HTTP TTFB", "time-to-first-byte of an HTTP(S) endpoint"},
			{"Multi-target rank", "probe many hosts in parallel, ranked"},
		})
		switch strings.ToLower(c) {
		case "1":
			doMonitor()
		case "2":
			doDNSLatency()
		case "3":
			doCompare()
		case "4":
			doHTTP()
		case "5":
			doMulti()
		case "h", "help", "?":
			tuiHelp()
		case "0", "00", "q", "exit", "":
			clear()
			okMsg("Goodbye — owlsec.org")
			return
		default:
			warnMsg("unknown selection")
			pause()
		}
	}
}
