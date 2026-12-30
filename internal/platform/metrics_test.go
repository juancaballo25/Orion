package main

import "testing"

func TestCPUPercentUsesIdleDelta(t *testing.T) {
	previous := cpuTimes{user: 100, system: 40, idle: 800, iowait: 10}
	current := cpuTimes{user: 120, system: 50, idle: 820, iowait: 10}

	got := cpuPercent(previous, current)
	if got < 60 || got > 61 {
		t.Fatalf("cpuPercent() = %.2f, want about 60.7", got)
	}
}

func TestCPUPercentReturnsZeroWithoutElapsedTicks(t *testing.T) {
	times := cpuTimes{user: 10, idle: 90}
	if got := cpuPercent(times, times); got != 0 {
		t.Fatalf("cpuPercent() = %.2f, want 0", got)
	}
}

func TestCollectorMarksFirstRatesAsNotYetMeasured(t *testing.T) {
	got := (&collector{}).collect()
	if got.CPUAvailable || got.NetworkRatesAvailable {
		t.Fatalf("first sample availability = cpu %t, network %t; want both false", got.CPUAvailable, got.NetworkRatesAvailable)
	}
}

func TestParseMemoryUsesAvailableMemory(t *testing.T) {
	data := "MemTotal: 1000 kB\nMemFree: 100 kB\nMemAvailable: 400 kB\nBuffers: 20 kB\n"
	got, err := parseMemory(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 1024000 || got.Available != 409600 || got.Used != 614400 {
		t.Fatalf("parseMemory() = %+v, want total 1024000, available 409600, used 614400", got)
	}
}
