package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// tcpRTT returns handshake time in ms; a "connection refused" still proves the
// host is reachable (the packet round-tripped), so it counts as a timed sample.
func tcpRTT(addr string, timeout time.Duration) (float64, bool) {
	start := time.Now()
	c, err := net.DialTimeout("tcp", addr, timeout)
	rtt := float64(time.Since(start).Microseconds()) / 1000.0
	if err == nil {
		c.Close()
		return rtt, true
	}
	if strings.Contains(err.Error(), "refused") {
		return rtt, true
	}
	return 0, false
}

type stats struct {
	min, max, mean, std, jitter, loss, mdev, p95 float64
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	rank := p / 100 * float64(len(sorted)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if hi >= len(sorted) {
		hi = len(sorted) - 1
	}
	frac := rank - float64(lo)
	return sorted[lo] + (sorted[hi]-sorted[lo])*frac
}

func calcStats(samples []float64, total int) stats {
	var s stats
	if len(samples) == 0 {
		s.loss = 100
		return s
	}
	s.min, s.max = samples[0], samples[0]
	sum := 0.0
	for _, v := range samples {
		if v < s.min {
			s.min = v
		}
		if v > s.max {
			s.max = v
		}
		sum += v
	}
	s.mean = sum / float64(len(samples))
	var vs, md float64
	for _, v := range samples {
		vs += (v - s.mean) * (v - s.mean)
		md += math.Abs(v - s.mean)
	}
	s.std = math.Sqrt(vs / float64(len(samples)))
	s.mdev = md / float64(len(samples))
	for i := 1; i < len(samples); i++ {
		s.jitter += math.Abs(samples[i] - samples[i-1])
	}
	if len(samples) > 1 {
		s.jitter /= float64(len(samples) - 1)
	}
	if total > 0 {
		s.loss = 100 * float64(total-len(samples)) / float64(total)
	}
	sorted := append([]float64(nil), samples...)
	sort.Float64s(sorted)
	s.p95 = percentile(sorted, 95)
	return s
}

func parseHostPort(in, defPort string) string {
	in = strings.TrimSpace(in)
	if in == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(in); err == nil {
		return in
	}
	return net.JoinHostPort(in, defPort)
}

func atoiDef(s string, def int) int {
	if v, e := strconv.Atoi(strings.TrimSpace(s)); e == nil && v > 0 {
		return v
	}
	return def
}

func statsTable(s stats, n, ok int) {
	table([]string{"Metric", "Value"}, [][]string{
		{"Samples", fmt.Sprintf("%d / %d ok", ok, n)},
		{"Min", fmt.Sprintf("%.2f ms", s.min)},
		{"Avg", fmt.Sprintf("%.2f ms", s.mean)},
		{"p95", fmt.Sprintf("%.2f ms", s.p95)},
		{"Max", fmt.Sprintf("%.2f ms", s.max)},
		{"Std Dev", fmt.Sprintf("%.2f ms", s.std)},
		{"Mean Dev (mdev)", fmt.Sprintf("%.2f ms", s.mdev)},
		{"Jitter", fmt.Sprintf("%.2f ms", s.jitter)},
		{"Loss", fmt.Sprintf("%.1f %%", s.loss)},
	})
}

// monitor runs the live TCP-RTT loop. interactive controls the sparkline draw.
func monitor(target string, n int, live bool) ([]float64, stats) {
	var samples []float64
	window := []float64{}
	for i := 0; i < n; i++ {
		rtt, ok := tcpRTT(target, 2*time.Second)
		if ok {
			samples = append(samples, rtt)
			window = append(window, rtt)
			if len(window) > 40 {
				window = window[1:]
			}
		}
		if live {
			st := calcStats(samples, i+1)
			cur := "timeout"
			curCol := R
			if ok {
				cur = fmt.Sprintf("%.2fms", rtt)
				curCol = GRN
				if st.mean > 0 && rtt > st.mean*2 {
					curCol = YLW
				}
			}
			fmt.Printf("\r  %s  last:%s avg:%s loss:%s   ",
				col(sparkline(window), CY),
				col(cur, curCol),
				col(fmt.Sprintf("%.2fms", st.mean), W),
				col(fmt.Sprintf("%.0f%%", st.loss), W))
			time.Sleep(250 * time.Millisecond)
		}
	}
	return samples, calcStats(samples, n)
}

// httpTTFB times a single GET: DNS+connect+TLS up to the first response byte.
// Returns total ms to first byte and the HTTP status code.
func httpTTFB(url string, timeout time.Duration) (float64, int, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		url = "https://" + url
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, 0, err
	}
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	var start time.Time
	var ttfb time.Duration
	trace := &httptrace.ClientTrace{
		GotFirstResponseByte: func() { ttfb = time.Since(start) },
	}
	req = req.WithContext(httptrace.WithClientTrace(ctx, trace))
	client := &http.Client{
		// don't follow redirects: we measure the first endpoint.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start = time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if ttfb == 0 {
		ttfb = time.Since(start)
	}
	return float64(ttfb.Microseconds()) / 1000.0, resp.StatusCode, nil
}

// monitorHTTP probes a URL n times for TTFB and returns the samples + stats.
func monitorHTTP(url string, n int) ([]float64, stats, int) {
	var samples []float64
	lastCode := 0
	for i := 0; i < n; i++ {
		ms, code, err := httpTTFB(url, 5*time.Second)
		if err == nil {
			samples = append(samples, ms)
			lastCode = code
		}
	}
	return samples, calcStats(samples, n), lastCode
}

// targetResult holds one target's outcome in a multi-target run.
type targetResult struct {
	target string
	st     stats
	ok     int
	n      int
}

// multiTarget probes several TCP targets concurrently and ranks them by avg RTT.
func multiTarget(targets []string, n int) []targetResult {
	results := make([]targetResult, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, addr string) {
			defer wg.Done()
			var samples []float64
			for k := 0; k < n; k++ {
				if r, ok := tcpRTT(addr, 2*time.Second); ok {
					samples = append(samples, r)
				}
			}
			results[idx] = targetResult{target: addr, st: calcStats(samples, n), ok: len(samples), n: n}
		}(i, t)
	}
	wg.Wait()
	rankResults(results)
	return results
}

// rankResults sorts targets fastest-first; unreachable (no samples) sink last.
func rankResults(rs []targetResult) {
	sort.SliceStable(rs, func(i, j int) bool {
		if (rs[i].ok == 0) != (rs[j].ok == 0) {
			return rs[j].ok == 0 // reachable before unreachable
		}
		return rs[i].st.mean < rs[j].st.mean
	})
}

// exportSamples writes the per-sample series + summary to CSV or JSON by extension.
func exportSamples(path, label string, samples []float64, st stats) error {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".json") {
		payload := map[string]interface{}{
			"tool":    APPNAME,
			"version": VERSION,
			"target":  label,
			"samples": samples,
			"stats": map[string]float64{
				"min": st.min, "avg": st.mean, "p95": st.p95, "max": st.max,
				"std": st.std, "mdev": st.mdev, "jitter": st.jitter, "loss": st.loss,
			},
		}
		b, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(path, append(b, '\n'), 0644)
	}
	// default: CSV.
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"index", "target", "rtt_ms"})
	for i, v := range samples {
		w.Write([]string{strconv.Itoa(i + 1), label, fmt.Sprintf("%.3f", v)})
	}
	w.Write([]string{})
	w.Write([]string{"metric", "value"})
	for _, kv := range [][2]string{
		{"min", fmt.Sprintf("%.3f", st.min)}, {"avg", fmt.Sprintf("%.3f", st.mean)},
		{"p95", fmt.Sprintf("%.3f", st.p95)}, {"max", fmt.Sprintf("%.3f", st.max)},
		{"jitter", fmt.Sprintf("%.3f", st.jitter)}, {"loss_pct", fmt.Sprintf("%.1f", st.loss)},
	} {
		w.Write([]string{kv[0], kv[1]})
	}
	return w.Error()
}

// slaEval checks avg/loss against thresholds; returns (ok, reasons). A threshold
// <= 0 is ignored.
func slaEval(st stats, maxAvg, maxLoss float64) (bool, []string) {
	var reasons []string
	ok := true
	if maxAvg > 0 && st.mean > maxAvg {
		ok = false
		reasons = append(reasons, fmt.Sprintf("avg %.2fms > %.2fms", st.mean, maxAvg))
	}
	if maxLoss > 0 && st.loss > maxLoss {
		ok = false
		reasons = append(reasons, fmt.Sprintf("loss %.1f%% > %.1f%%", st.loss, maxLoss))
	}
	return ok, reasons
}

// ---------------------------------------------------------------------------
// Self-test — checks the statistics engine against hand-computed values.
// ---------------------------------------------------------------------------

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
