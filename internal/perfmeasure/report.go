package perfmeasure

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type Summary struct {
	N   int           `json:"n"`
	P50 time.Duration `json:"p50_ns"`
	P95 time.Duration `json:"p95_ns"`
	P99 time.Duration `json:"p99_ns"`
}

func Summarize(samples []time.Duration) Summary {
	n := len(samples)
	if n == 0 {
		return Summary{}
	}
	values := slices.Clone(samples)
	slices.Sort(values)
	return Summary{n, values[(50*n+99)/100-1], values[(95*n+99)/100-1], values[(99*n+99)/100-1]}
}

type Row struct {
	Case       string  `json:"case"`
	Metric     string  `json:"metric"`
	Time       Summary `json:"time"`
	Allocs     float64 `json:"allocs_per_frame,omitempty"`
	MemoryMiB  float64 `json:"memory_mib,omitempty"`
	CPUPercent float64 `json:"cpu_percent,omitempty"`
	Detail     string  `json:"detail,omitempty"`
}

type Process struct {
	Bytes        uint64
	MemoryMetric string
	CPU          time.Duration
}

func (p Process) MiB() float64 { return float64(p.Bytes) / (1 << 20) }

func Write(dir, name string, rows []Row) error {
	report := struct {
		OS   string `json:"os"`
		Arch string `json:"arch"`
		Go   string `json:"go"`
		Rows []Row  `json:"rows"`
	}{runtime.GOOS, runtime.GOARCH, runtime.Version(), rows}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), append(data, '\n'), 0644); err != nil {
		return err
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# %s (%s/%s, %s)\n\n", name, report.OS, report.Arch, report.Go)
	md.WriteString("| Case | Metric | N | P50 ms | P95 ms | P99 ms | Allocs/frame | MiB | CPU % | Detail |\n|---|---|---:|---:|---:|---:|---:|---:|---:|---|\n")
	for _, r := range rows {
		n, p50, p95, p99 := "—", "—", "—", "—"
		if r.Time.N != 0 {
			n = fmt.Sprint(r.Time.N)
			p50, p95, p99 = milliseconds(r.Time.P50), milliseconds(r.Time.P95), milliseconds(r.Time.P99)
		}
		allocs, mem, cpu := "—", "—", "—"
		if r.Metric == "scroll.frame" {
			allocs = fmt.Sprintf("%.1f", r.Allocs)
		}
		if r.MemoryMiB > 0 {
			mem = fmt.Sprintf("%.2f", r.MemoryMiB)
		}
		if r.Metric == "idle" {
			cpu = fmt.Sprintf("%.3f", r.CPUPercent)
		}
		detail := strings.NewReplacer("|", "\\|", "\n", " ").Replace(r.Detail)
		fmt.Fprintf(&md, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n", r.Case, r.Metric, n, p50, p95, p99, allocs, mem, cpu, detail)
	}
	return os.WriteFile(filepath.Join(dir, name+".md"), []byte(md.String()), 0644)
}

func milliseconds(d time.Duration) string {
	return fmt.Sprintf("%.3f", float64(d)/float64(time.Millisecond))
}
