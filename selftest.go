package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
)

func runSelfTest() int {
	banner()
	header("Self-Test — statistics & helpers")
	pass, fail := 0, 0
	check := func(name string, cond bool) {
		if cond {
			pass++
			fmt.Println("  " + col("[✔] ", GRN) + col(name, W))
		} else {
			fail++
			fmt.Println("  " + col("[✘] ", R) + col(name, W))
		}
	}

	// calcStats on a known set {10,20,30,40,50}, no loss.
	s := calcStats([]float64{10, 20, 30, 40, 50}, 5)
	check("min = 10", approx(s.min, 10))
	check("max = 50", approx(s.max, 50))
	check("mean = 30", approx(s.mean, 30))
	check("std dev = sqrt(200)", approx(s.std, math.Sqrt(200)))
	check("mdev = 12", approx(s.mdev, 12))
	check("jitter (mean successive diff) = 10", approx(s.jitter, 10))
	check("loss = 0%", approx(s.loss, 0))

	// loss accounting: 3 of 5 responded.
	s2 := calcStats([]float64{5, 5, 5}, 5)
	check("loss = 40% when 3/5 respond", approx(s2.loss, 40))
	check("empty sample set = 100% loss", approx(calcStats(nil, 4).loss, 100))

	// percentile.
	sorted := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	check("p95 of 1..10 = 9.55", approx(percentile(sorted, 95), 9.55))
	check("p50 of 1..10 = 5.5", approx(percentile(sorted, 50), 5.5))
	check("p0 = min", approx(percentile(sorted, 0), 1))
	check("p100 = max", approx(percentile(sorted, 100), 10))

	// sparkline bounds: distinct min & max runes, right length.
	sp := sparkline([]float64{0, 1, 2, 3, 4, 5, 6, 7})
	spR := []rune(sp)
	check("sparkline length matches input", len(spR) == 8)
	check("sparkline low = ▁", len(spR) > 0 && spR[0] == '▁')
	check("sparkline high = █", len(spR) == 8 && spR[7] == '█')
	check("sparkline of empty = \"\"", sparkline(nil) == "")
	check("sparkline of flat line stays low", func() bool {
		r := []rune(sparkline([]float64{5, 5, 5}))
		return len(r) == 3 && r[0] == '▁'
	}())

	// parseHostPort.
	check("parseHostPort adds default port", parseHostPort("example.com", "443") == "example.com:443")
	check("parseHostPort keeps explicit port", parseHostPort("example.com:80", "443") == "example.com:80")
	check("parseHostPort empty = empty", parseHostPort("", "443") == "")
	check("parseHostPort IPv6 literal", parseHostPort("[2001:db8::1]:53", "443") == "[2001:db8::1]:53")

	// helpers.
	check("stripANSI removes colour", stripANSI(col("hi", CY)) == "hi")
	check("visw counts runes not bytes", visw("abc") == 3)
	check("atoiDef falls back", atoiDef("notnum", 7) == 7)
	check("atoiDef parses", atoiDef("42", 7) == 42)

	// v1.1: SLA gate.
	slaStats := stats{mean: 100, loss: 10}
	okAvg, _ := slaEval(slaStats, 50, 0)
	check("slaEval fails when avg over threshold", !okAvg)
	okAvg2, _ := slaEval(slaStats, 150, 0)
	check("slaEval passes when avg under threshold", okAvg2)
	okLoss, rs := slaEval(slaStats, 0, 5)
	check("slaEval fails on loss + gives a reason", !okLoss && len(rs) == 1)
	okNone, _ := slaEval(slaStats, 0, 0)
	check("slaEval with no thresholds passes", okNone)

	// v1.1: multi-target ranking — fastest first, unreachable last.
	rs2 := []targetResult{
		{target: "slow", st: stats{mean: 90}, ok: 3},
		{target: "down", st: stats{mean: 0}, ok: 0},
		{target: "fast", st: stats{mean: 10}, ok: 3},
	}
	rankResults(rs2)
	check("rankResults puts fastest first", rs2[0].target == "fast")
	check("rankResults sinks unreachable last", rs2[2].target == "down")

	// v1.1: CSV/JSON export round-trip.
	tmp := os.TempDir() + "/olat_selftest.json"
	_ = exportSamples(tmp, "t", []float64{1, 2, 3}, calcStats([]float64{1, 2, 3}, 3))
	jb, _ := os.ReadFile(tmp)
	var jv map[string]interface{}
	check("exportSamples writes valid JSON", json.Unmarshal(jb, &jv) == nil && jv["target"] == "t")
	os.Remove(tmp)
	tmpc := os.TempDir() + "/olat_selftest.csv"
	_ = exportSamples(tmpc, "t", []float64{1, 2}, calcStats([]float64{1, 2}, 2))
	cb, _ := os.ReadFile(tmpc)
	check("exportSamples writes CSV with header", strings.Contains(string(cb), "index,target,rtt_ms"))
	os.Remove(tmpc)

	fmt.Println()
	if fail == 0 {
		okMsg(fmt.Sprintf("all %d self-tests passed", pass))
		return 0
	}
	errMsg(fmt.Sprintf("%d passed, %d FAILED", pass, fail))
	return 1
}
