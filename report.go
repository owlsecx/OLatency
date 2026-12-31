package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Reports: CSV / JSON / HTML and the comparison with an earlier JSON report
// ---------------------------------------------------------------------------

// run is one measured target.
type run struct {
	Target  string    `json:"target"`
	Sent    int       `json:"sent"`
	Samples []float64 `json:"samples"`
	st      stats
}

func statMap(st stats) map[string]float64 {
	return map[string]float64{
		"min": st.min, "avg": st.mean, "p95": st.p95, "max": st.max,
		"std": st.std, "mdev": st.mdev, "jitter": st.jitter, "loss": st.loss,
	}
}

// msText is a time, or "no reply" when nothing was measured.
func msText(v float64, replies int) string {
	if replies == 0 {
		return "no reply"
	}
	return fmt.Sprintf("%.2f ms", v)
}

// readBaseline returns the targets of an earlier JSON report.
func readBaseline(path string) ([]run, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var doc struct {
		Tool      string `json:"tool"`
		Generated string `json:"generated"`
		run
		Results []run `json:"results"`
	}
	if err := json.Unmarshal(b, &doc); err != nil || doc.Tool != APPNAME {
		return nil, "", fmt.Errorf("%s: not a JSON report of %s", path, APPNAME)
	}
	list := doc.Results
	if len(list) == 0 {
		list = []run{doc.run}
	}
	for i := range list {
		if list[i].Target == "" {
			return nil, "", fmt.Errorf("%s: a report without a target", path)
		}
		// reports of version 1 hold no number of probes, only the loss
		if list[i].Sent == 0 {
			var old struct {
				Stats map[string]float64 `json:"stats"`
			}
			json.Unmarshal(b, &old)
			list[i].Sent = len(list[i].Samples)
			if l := old.Stats["loss"]; l > 0 && l < 100 {
				list[i].Sent = int(math.Round(float64(len(list[i].Samples)) / (1 - l/100)))
			}
		}
		list[i].st = calcStats(list[i].Samples, list[i].Sent)
	}
	return list, doc.Generated, nil
}

type change struct {
	target, metric, before, now, diff string
	worse, better                     bool
}

// changes compares the targets that both runs have. Less than 5 % or 1 ms is
// the noise of any two measurements and not marked.
func changes(old, now []run) []change {
	var out []change
	for _, n := range now {
		for _, o := range old {
			if o.Target != n.Target {
				continue
			}
			for _, m := range []struct {
				name string
				a, b float64
			}{{"Avg", o.st.mean, n.st.mean}, {"p95", o.st.p95, n.st.p95}, {"Jitter", o.st.jitter, n.st.jitter}} {
				c := change{target: n.Target, metric: m.name, before: msText(m.a, len(o.Samples)), now: msText(m.b, len(n.Samples)), diff: "–"}
				if len(o.Samples) > 0 && len(n.Samples) > 0 {
					d := m.b - m.a
					c.diff = fmt.Sprintf("%+.2f ms", d)
					if math.Abs(d) >= 1 && math.Abs(d) >= m.a*0.05 {
						c.worse, c.better = d > 0, d < 0
					}
				}
				out = append(out, c)
			}
			d := n.st.loss - o.st.loss
			out = append(out, change{n.Target, "Loss", fmt.Sprintf("%.1f %%", o.st.loss), fmt.Sprintf("%.1f %%", n.st.loss),
				fmt.Sprintf("%+.1f %%", d), d > 0, d < 0})
			break
		}
	}
	return out
}

func (c change) mark() string {
	switch {
	case c.worse:
		return "worse"
	case c.better:
		return "better"
	}
	return "same"
}

// showChanges prints the comparison with an earlier run.
func showChanges(list []change, when string) {
	fmt.Println()
	if len(list) == 0 {
		warnMsg("the earlier report holds none of these targets")
		return
	}
	info("Compared with the run of " + when)
	rows := [][]string{}
	for _, c := range list {
		m := c.mark()
		switch m {
		case "worse":
			m = col(m, R)
		case "better":
			m = col(m, GRN)
		}
		rows = append(rows, []string{c.target, c.metric, c.before, c.now, c.diff, m})
	}
	table([]string{"Target", "Metric", "Before", "Now", "Change", ""}, rows)
}

// writeReport saves the runs; the ending of the file decides the format.
func writeReport(path, mode string, runs []run, diff []change, when string) error {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") {
		return os.WriteFile(path, []byte(reportHTML(mode, runs, diff, when)), 0644)
	}
	if strings.HasSuffix(lower, ".json") {
		doc := map[string]interface{}{"tool": APPNAME, "version": VERSION, "mode": mode,
			"generated": time.Now().Format("2006-01-02 15:04:05")}
		one := func(x run) map[string]interface{} {
			s := x.Samples
			if s == nil {
				s = []float64{}
			}
			return map[string]interface{}{"target": x.Target, "sent": x.Sent, "samples": s, "stats": statMap(x.st)}
		}
		if len(runs) == 1 {
			for k, v := range one(runs[0]) {
				doc[k] = v
			}
		} else {
			var list []map[string]interface{}
			for _, x := range runs {
				list = append(list, one(x))
			}
			doc["results"] = list
		}
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(path, append(b, '\n'), 0644)
	}
	// default: CSV
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	w.Write([]string{"index", "target", "rtt_ms"})
	for _, x := range runs {
		for i, v := range x.Samples {
			w.Write([]string{strconv.Itoa(i + 1), x.Target, fmt.Sprintf("%.3f", v)})
		}
	}
	w.Write([]string{})
	head := []string{"metric"}
	if len(runs) == 1 {
		head = append(head, "value")
	} else {
		for _, x := range runs {
			head = append(head, x.Target)
		}
	}
	w.Write(head)
	for _, k := range []string{"min", "avg", "p95", "max", "jitter", "loss"} {
		row := []string{k}
		if k == "loss" {
			row[0] = "loss_pct"
		}
		for _, x := range runs {
			switch {
			case k == "loss":
				row = append(row, fmt.Sprintf("%.1f", x.st.loss))
			case len(x.Samples) == 0:
				row = append(row, "")
			default:
				row = append(row, fmt.Sprintf("%.3f", statMap(x.st)[k]))
			}
		}
		w.Write(row)
	}
	w.Flush()
	return os.WriteFile(path, []byte(buf.String()), 0644)
}

func reportHTML(mode string, runs []run, diff []change, when string) string {
	e := html.EscapeString
	var b strings.Builder
	if len(runs) == 1 {
		x := runs[0]
		n := len(x.Samples)
		b.WriteString(htmlTiles([][3]string{
			{"Average", msText(x.st.mean, n), "of " + strconv.Itoa(n) + " replies"}, {"p95", msText(x.st.p95, n), "95 % were faster"},
			{"Jitter", msText(x.st.jitter, n), "between two probes"}, {"Loss", fmt.Sprintf("%.1f %%", x.st.loss), strconv.Itoa(x.Sent) + " probes sent"}}))
	}
	b.WriteString("<h2>Targets</h2>")
	var rows [][]string
	for i, x := range runs {
		n := len(x.Samples)
		row := []string{strconv.Itoa(i + 1), e(x.Target)}
		for _, v := range []float64{x.st.min, x.st.mean, x.st.p95, x.st.max, x.st.jitter} {
			row = append(row, msText(v, n))
		}
		rows = append(rows, append(row, fmt.Sprintf("%.1f %%", x.st.loss)))
	}
	b.WriteString(htmlTable([]string{"#", "Target", "Min", "Avg", "p95", "Max", "Jitter", "Loss"}, rows, false))
	if len(diff) > 0 {
		b.WriteString("<h2>Compared with the run of " + e(when) + "</h2>")
		rows = nil
		for _, c := range diff {
			sev := map[string]string{"worse": "high", "better": "low", "same": "info"}[c.mark()]
			rows = append(rows, []string{e(c.target), c.metric, c.before, c.now, c.diff, htmlChip(c.mark(), sev)})
		}
		b.WriteString(htmlTable([]string{"Target", "Metric", "Before", "Now", "Change", ""}, rows, false))
	}
	for _, x := range runs {
		if len(x.Samples) > 1 {
			b.WriteString("<h2>" + e(x.Target) + "</h2>" + htmlLine(x.Samples))
		}
	}
	return htmlPage(APPNAME, VERSION, AUTHOR+" · "+WEBSITE, mode+" report",
		[][2]string{{"Measured", time.Now().Format("2006-01-02 15:04:05")}}, b.String(), "")
}

// htmlLine draws the samples in order; the highest one touches the top.
func htmlLine(v []float64) string {
	top := 0.0
	for _, x := range v {
		top = math.Max(top, x)
	}
	if top == 0 {
		top = 1
	}
	var p []string
	for i, x := range v {
		p = append(p, fmt.Sprintf("%.1f,%.1f", 10+float64(i)*880/float64(len(v)-1), 130-x*120/top))
	}
	return `<div class="card"><svg viewBox="0 0 900 140" width="100%" role="img" aria-label="Samples in order">` +
		`<line x1="10" y1="130" x2="890" y2="130" stroke="var(--line)"/><polyline fill="none" stroke="var(--accent,#e5484d)" stroke-width="2" points="` +
		strings.Join(p, " ") + `"/></svg><p>` + fmt.Sprintf("%d samples, 0 to %.2f ms", len(v), top) + "</p></div>\n"
}
