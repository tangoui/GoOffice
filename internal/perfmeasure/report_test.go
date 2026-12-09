package perfmeasure

import (
	"testing"
	"time"
)

func TestSummarizeUsesNearestRank(t *testing.T) {
	samples := []time.Duration{20, 1, 3, 2, 4}
	got := Summarize(samples)
	if got.N != 5 || got.P50 != 3 || got.P95 != 20 || got.P99 != 20 || samples[0] != 20 {
		t.Fatalf("summary = %+v, samples = %v", got, samples)
	}
}

func TestProcessSnapshot(t *testing.T) {
	got, err := ReadProcess()
	if err != nil || got.Bytes == 0 || got.MemoryMetric == "" || got.CPU < 0 {
		t.Fatalf("process snapshot = %+v, err = %v", got, err)
	}
}
