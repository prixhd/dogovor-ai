package config

import "testing"

func TestDefaultPDFConcurrencyLeavesHalfTheCores(t *testing.T) {
	for cpus, want := range map[int]int{1: 1, 2: 1, 3: 1, 4: 2, 8: 4} {
		if got := defaultPDFConcurrency(cpus); got != want {
			t.Errorf("%d cores: %d conversions, want %d", cpus, got, want)
		}
	}
}
