// ============================================================
//
//	OLatency — Latency + Jitter Monitor (TCP RTT / DNS)
//	Author  : khaled.s.haddad
//	Website : owlsec.org
//	Language: Go (stdlib only, CGO disabled, static build) — OWL suite
//
//	Measure round-trip latency with the TCP handshake, DNS
//	resolution latency, and compare two targets head-to-head.
//	Live sparkline, jitter (mean successive difference), mdev,
//	standard deviation and loss — all from the standard library.
//
// ============================================================
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// CLI
// ---------------------------------------------------------------------------

func usage() {
	banner()
	sec := func(t string) { fmt.Println("  " + col(t, CY+B)) }
	sec("USAGE")
	fmt.Println("    " + APPNAME + " [flags]            (no flags → interactive TUI)")
	fmt.Println()
	sec("MODES")
	fmt.Println("    --monitor HOST[:port]   measure TCP handshake RTT (default port 443)")
	fmt.Println("    --http URL              measure HTTP(S) time-to-first-byte")
	fmt.Println("    --dns HOST              measure DNS resolution latency")
	fmt.Println("    --compare A,B           compare two TCP targets head-to-head")
	fmt.Println("    --targets A,B,C         probe many TCP targets in parallel, ranked")
	fmt.Println()
	sec("PARAMETERS")
	fmt.Println("    --samples N             number of probes (default 30 monitor / 10 http/dns)")
	fmt.Println("    --port STR              default port when HOST has none (default 443)")
	fmt.Println()
	sec("OUTPUT & GATES")
	fmt.Println("    --export FILE           write samples+stats to FILE (.csv, .json or .html)")
	fmt.Println("    --baseline FILE         compare with an earlier .json report of the same target")
	fmt.Println("    --sla-avg MS            exit 3 if average RTT exceeds MS")
	fmt.Println("    --sla-loss PCT          exit 3 if loss exceeds PCT percent")
	fmt.Println("    --quiet                 print only the average RTT in ms — scriptable")
	fmt.Println("    --no-color              disable ANSI colour")
	fmt.Println()
	sec("GENERAL")
	fmt.Println("    --demo  --selftest  --version  -h/--help")
	fmt.Println()
	sec("EXAMPLES")
	fmt.Println("    " + APPNAME + " --monitor 1.1.1.1:443 --samples 50 --export rtt.csv")
	fmt.Println("    " + APPNAME + " --http https://example.com --samples 20")
	fmt.Println("    " + APPNAME + " --monitor example.com --sla-avg 80 --sla-loss 5")
	fmt.Println("    " + APPNAME + " --dns example.com --samples 20 --export dns.json")
	fmt.Println("    " + APPNAME + " --targets 1.1.1.1,8.8.8.8,9.9.9.9 --samples 15")
	fmt.Println("    " + APPNAME + " --monitor 1.1.1.1 --baseline monday.json --export today.html")
	fmt.Println()
	sec("EXIT CODES")
	fmt.Println("    0 done, 1 no reply or file error, 2 wrong usage, 3 SLA missed")
	fmt.Println()
	rule()
}

// baselineFile is the JSON report of an earlier run to compare with (--baseline).
var baselineFile string

// finishRuns compares with --baseline and writes --export; the last value is
// the exit code, 1 if either was not possible.
func finishRuns(mode string, runs []run, quiet bool, export string) ([]change, string, int) {
	var diff []change
	when, rc := "", 0
	if baselineFile != "" {
		old, t, err := readBaseline(baselineFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "  [✘] "+err.Error())
			rc = 1
		} else {
			diff, when = changes(old, runs), t
			if when == "" {
				when = "an unknown time"
			}
		}
	}
	if export != "" {
		if err := writeReport(export, mode, runs, diff, when); err != nil {
			fmt.Fprintln(os.Stderr, "  [✘] "+err.Error())
			rc = 1
		} else if !quiet {
			okMsg("Wrote " + export)
		}
	}
	return diff, when, rc
}

// finishCLI handles the shared tail: export, SLA gate, and (non-quiet) table.
func finishCLI(mode, title, label string, samples []float64, st stats, n int, quiet bool, export string, slaAvg, slaLoss float64) int {
	runs := []run{{label, n, samples, st}}
	diff, when, rc := finishRuns(mode, runs, quiet, export)
	if len(samples) == 0 && rc == 0 {
		rc = 1
	}
	slaOn := slaAvg > 0 || slaLoss > 0
	ok, reasons := slaEval(st, slaAvg, slaLoss)
	if slaOn && !ok {
		rc = 3
	}
	if quiet {
		if len(samples) == 0 {
			fmt.Println("no reply")
		} else {
			fmt.Printf("%.2f\n", st.mean)
		}
	} else {
		banner()
		header(title)
		statsTable(st, n, len(samples))
		if slaOn {
			fmt.Println()
			if ok {
				okMsg("SLA met")
			} else {
				errMsg("SLA breach: " + strings.Join(reasons, "; "))
			}
		}
		if when != "" {
			showChanges(diff, when)
		}
	}
	return rc
}

func cliMonitor(target string, n int, quiet bool, export string, slaAvg, slaLoss float64) int {
	if n <= 0 {
		n = 30
	}
	samples, st := monitor(target, n, false)
	return finishCLI("TCP latency", "TCP RTT — "+target, target, samples, st, n, quiet, export, slaAvg, slaLoss)
}

func cliHTTP(url string, n int, quiet bool, export string, slaAvg, slaLoss float64) int {
	if n <= 0 {
		n = 10
	}
	samples, st, _ := monitorHTTP(url, n)
	return finishCLI("HTTP latency", "HTTP TTFB — "+url, url, samples, st, n, quiet, export, slaAvg, slaLoss)
}

func cliMulti(spec string, n int, port string, quiet bool, export string) int {
	if n <= 0 {
		n = 10
	}
	var targets []string
	for _, t := range strings.Split(spec, ",") {
		if hp := parseHostPort(t, port); hp != "" {
			targets = append(targets, hp)
		}
	}
	if len(targets) == 0 {
		errMsg("--targets needs at least one host")
		return 2
	}
	res := multiTarget(targets, n)
	var runs []run
	for _, r := range res {
		runs = append(runs, run{r.target, r.n, r.samples, r.st})
	}
	diff, when, rc := finishRuns("Multi-target", runs, quiet, export)
	if quiet {
		for _, r := range res {
			if r.ok == 0 {
				fmt.Println(r.target + " unreachable")
				continue
			}
			fmt.Printf("%s %.2f\n", r.target, r.st.mean)
		}
		return rc
	}
	banner()
	header("Multi-Target Ranking")
	rows := [][]string{}
	for i, r := range res {
		avg := fmt.Sprintf("%.2f ms", r.st.mean)
		if r.ok == 0 {
			avg = "unreachable"
		}
		rows = append(rows, []string{fmt.Sprintf("%d", i+1), r.target, avg,
			strings.TrimSuffix(msText(r.st.p95, r.ok), " ms"), fmt.Sprintf("%.0f%%", r.st.loss)})
	}
	table([]string{"Rank", "Target", "Avg", "p95", "Loss"}, rows)
	if when != "" {
		showChanges(diff, when)
	}
	return rc
}

func cliDNS(host string, n int, quiet bool) int {
	return cliDNSFull(host, n, quiet, "", 0, 0)
}

func cliDNSFull(host string, n int, quiet bool, export string, slaAvg, slaLoss float64) int {
	if n <= 0 {
		n = 10
	}
	var samples []float64
	r := &net.Resolver{}
	for i := 0; i < n; i++ {
		start := time.Now()
		_, err := r.LookupHost(context.Background(), host)
		el := float64(time.Since(start).Microseconds()) / 1000.0
		if err == nil {
			samples = append(samples, el)
		}
	}
	return finishCLI("DNS latency", "DNS latency — "+host, host, samples, calcStats(samples, n), n, quiet, export, slaAvg, slaLoss)
}

func cliCompare(spec string, n int, port string, quiet bool, export string) int {
	parts := strings.SplitN(spec, ",", 2)
	if len(parts) != 2 {
		errMsg("--compare needs two targets: A,B")
		return 2
	}
	if n <= 0 {
		n = 15
	}
	a := parseHostPort(parts[0], port)
	b := parseHostPort(parts[1], port)
	if a == "" || b == "" {
		errMsg("--compare needs two targets: A,B")
		return 2
	}
	var sa, sb []float64
	for i := 0; i < n; i++ {
		if r, ok := tcpRTT(a, 2*time.Second); ok {
			sa = append(sa, r)
		}
		if r, ok := tcpRTT(b, 2*time.Second); ok {
			sb = append(sb, r)
		}
	}
	st1, st2 := calcStats(sa, n), calcStats(sb, n)
	diff, when, rc := finishRuns("Comparison", []run{{a, n, sa, st1}, {b, n, sb, st2}}, quiet, export)
	if quiet {
		word := func(v float64, k int) string {
			return strings.TrimSuffix(strings.ReplaceAll(msText(v, k), "no reply", "-"), " ms")
		}
		fmt.Println(word(st1.mean, len(sa)), word(st2.mean, len(sb)))
		return rc
	}
	banner()
	header("Compare — " + a + " vs " + b)
	table([]string{"Metric", "A: " + a, "B: " + b}, [][]string{
		{"Avg", msText(st1.mean, len(sa)), msText(st2.mean, len(sb))},
		{"p95", msText(st1.p95, len(sa)), msText(st2.p95, len(sb))},
		{"Jitter", msText(st1.jitter, len(sa)), msText(st2.jitter, len(sb))},
		{"Loss", fmt.Sprintf("%.0f %%", st1.loss), fmt.Sprintf("%.0f %%", st2.loss)},
	})
	if when != "" {
		showChanges(diff, when)
	}
	return rc
}

func runDemo() {
	banner()
	header("Demo — statistics on a fixed sample set")
	fixed := []float64{12.1, 13.4, 11.8, 40.2, 12.0, 12.6, 13.1, 12.9, 11.5, 60.4}
	info("Latency samples (ms):")
	fmt.Println("  " + col(fmt.Sprintf("%v", fixed), W))
	fmt.Println()
	info("Sparkline:  " + col(sparkline(fixed), CY))
	fmt.Println()
	statsTable(calcStats(fixed, len(fixed)), len(fixed), len(fixed))
	fmt.Println()
	info("Run --selftest to verify the statistics engine against known values.")
}

func main() {
	var (
		fMon    = flag.String("monitor", "", "")
		fDNS    = flag.String("dns", "", "")
		fCmp    = flag.String("compare", "", "")
		fHTTP   = flag.String("http", "", "")
		fTgts   = flag.String("targets", "", "")
		fN      = flag.Int("samples", 0, "")
		fPort   = flag.String("port", "443", "")
		fExport = flag.String("export", "", "")
		fSLAAvg = flag.Float64("sla-avg", 0, "")
		fSLALos = flag.Float64("sla-loss", 0, "")
		fQuiet  = flag.Bool("quiet", false, "")
		fNoCol  = flag.Bool("no-color", false, "")
		fDemo   = flag.Bool("demo", false, "")
		fSelf   = flag.Bool("selftest", false, "")
		fVer    = flag.Bool("version", false, "")
	)
	flag.StringVar(&baselineFile, "baseline", "", "")
	flag.Usage = usage
	flag.Parse()
	if *fNoCol {
		noColor = true
	}
	switch {
	case *fVer:
		fmt.Printf("%s %s  (OWL suite — %s / %s)\n", APPNAME, VERSION, AUTHOR, WEBSITE)
		return
	case *fSelf:
		os.Exit(runSelfTest())
	case *fDemo:
		runDemo()
		return
	case *fMon != "":
		os.Exit(cliMonitor(parseHostPort(*fMon, *fPort), *fN, *fQuiet, *fExport, *fSLAAvg, *fSLALos))
	case *fHTTP != "":
		os.Exit(cliHTTP(strings.TrimSpace(*fHTTP), *fN, *fQuiet, *fExport, *fSLAAvg, *fSLALos))
	case *fTgts != "":
		os.Exit(cliMulti(*fTgts, *fN, *fPort, *fQuiet, *fExport))
	case *fDNS != "":
		os.Exit(cliDNSFull(strings.TrimSpace(*fDNS), *fN, *fQuiet, *fExport, *fSLAAvg, *fSLALos))
	case *fCmp != "":
		os.Exit(cliCompare(*fCmp, *fN, *fPort, *fQuiet, *fExport))
	default:
		interactive()
	}
}
