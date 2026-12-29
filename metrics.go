package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type cpuTimes struct{ user, nice, system, idle, iowait, irq, softirq, steal uint64 }

type memoryStats struct {
	Total     uint64 `json:"totalBytes"`
	Used      uint64 `json:"usedBytes"`
	Available uint64 `json:"availableBytes"`
}

type diskStats struct {
	Device     string  `json:"device"`
	Mountpoint string  `json:"mountpoint"`
	Total      uint64  `json:"totalBytes"`
	Used       uint64  `json:"usedBytes"`
	Available  uint64  `json:"availableBytes"`
	Percent    float64 `json:"percent"`
}

type networkStats struct {
	Name     string `json:"name"`
	RXBytes  uint64 `json:"rxBytes"`
	TXBytes  uint64 `json:"txBytes"`
	RXPerSec uint64 `json:"rxPerSecond"`
	TXPerSec uint64 `json:"txPerSecond"`
}

type processStats struct {
	PID         int    `json:"pid"`
	Name        string `json:"name"`
	MemoryBytes uint64 `json:"memoryBytes"`
}

type snapshot struct {
	GeneratedAt           time.Time      `json:"generatedAt"`
	Hostname              string         `json:"hostname"`
	Distribution          string         `json:"distribution"`
	Kernel                string         `json:"kernel"`
	Architecture          string         `json:"architecture"`
	Processor             string         `json:"processor"`
	Cores                 int            `json:"cores"`
	CPUPercent            float64        `json:"cpuPercent"`
	CPUAvailable          bool           `json:"cpuAvailable"`
	Memory                memoryStats    `json:"memory"`
	MemoryAvailable       bool           `json:"memoryAvailable"`
	Disks                 []diskStats    `json:"disks"`
	Networks              []networkStats `json:"networks"`
	NetworkRatesAvailable bool           `json:"networkRatesAvailable"`
	TemperatureC          *float64       `json:"temperatureC"`
	UptimeSeconds         uint64         `json:"uptimeSeconds"`
	Processes             []processStats `json:"processes"`
}

type collector struct {
	mu              sync.Mutex
	previousCPU     cpuTimes
	previousNet     map[string]networkStats
	previousTime    time.Time
	previousNetTime time.Time
}

func (c *collector) collect() snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	currentCPU, cpuErr := readCPUTime()
	cpu := 0.0
	cpuAvailable := cpuErr == nil && !c.previousTime.IsZero()
	if cpuErr == nil {
		if cpuAvailable {
			cpu = cpuPercent(c.previousCPU, currentCPU)
		}
		c.previousCPU, c.previousTime = currentCPU, now
	}

	networks := readNetworks()
	networkRatesAvailable := c.previousNet != nil
	if networkRatesAvailable {
		seconds := now.Sub(c.previousNetTime).Seconds()
		if seconds <= 0 {
			seconds = 1
		}
		for i := range networks {
			if previous, ok := c.previousNet[networks[i].Name]; ok {
				if networks[i].RXBytes >= previous.RXBytes {
					networks[i].RXPerSec = uint64(float64(networks[i].RXBytes-previous.RXBytes) / seconds)
				}
				if networks[i].TXBytes >= previous.TXBytes {
					networks[i].TXPerSec = uint64(float64(networks[i].TXBytes-previous.TXBytes) / seconds)
				}
			}
		}
	}
	c.previousNet = make(map[string]networkStats, len(networks))
	for _, item := range networks {
		c.previousNet[item.Name] = item
	}
	c.previousNetTime = now

	memory, memoryErr := readMemory()
	memoryAvailable := memoryErr == nil
	hostname, _ := os.Hostname()
	uptime, _ := readUptime()
	return snapshot{
		GeneratedAt: now, Hostname: hostname, Distribution: readDistribution(),
		Kernel: readText("/proc/sys/kernel/osrelease"), Architecture: runtime.GOARCH,
		Processor: readProcessor(), Cores: runtime.NumCPU(), CPUPercent: cpu, CPUAvailable: cpuAvailable,
		Memory: memory, MemoryAvailable: memoryAvailable, Disks: readDisks(), Networks: networks, NetworkRatesAvailable: networkRatesAvailable,
		TemperatureC: readTemperature(), UptimeSeconds: uptime, Processes: readProcesses(8),
	}
}

func cpuPercent(previous, current cpuTimes) float64 {
	before := previous.user + previous.nice + previous.system + previous.idle + previous.iowait + previous.irq + previous.softirq + previous.steal
	after := current.user + current.nice + current.system + current.idle + current.iowait + current.irq + current.softirq + current.steal
	if after <= before {
		return 0
	}
	total := after - before
	idle := (current.idle + current.iowait) - (previous.idle + previous.iowait)
	if idle > total {
		return 0
	}
	return 100 * float64(total-idle) / float64(total)
}

func readCPUTime() (cpuTimes, error) {
	file, err := os.Open("/proc/stat")
	if err != nil {
		return cpuTimes{}, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return cpuTimes{}, errors.New("CPU statistics unavailable")
	}
	fields := strings.Fields(scanner.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}, errors.New("invalid CPU statistics")
	}
	values := make([]uint64, 8)
	for i := range values {
		if i+1 >= len(fields) {
			break
		}
		values[i], _ = strconv.ParseUint(fields[i+1], 10, 64)
	}
	return cpuTimes{values[0], values[1], values[2], values[3], values[4], values[5], values[6], values[7]}, nil
}

func parseMemory(data string) (memoryStats, error) {
	values := make(map[string]uint64)
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		if len(fields) > 2 && fields[2] == "kB" {
			value *= 1024
		}
		values[strings.TrimSuffix(fields[0], ":")] = value
	}
	total, ok := values["MemTotal"]
	if !ok || total == 0 {
		return memoryStats{}, errors.New("memory statistics unavailable")
	}
	available, ok := values["MemAvailable"]
	if !ok {
		available = values["MemFree"]
	}
	if available > total {
		available = total
	}
	return memoryStats{Total: total, Used: total - available, Available: available}, nil
}

func readMemory() (memoryStats, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return memoryStats{}, err
	}
	return parseMemory(string(data))
}

func readNetworks() []networkStats {
	file, err := os.Open("/proc/net/dev")
	if err != nil {
		return nil
	}
	defer file.Close()
	var out []networkStats
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.Contains(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		name := strings.TrimSpace(parts[0])
		if name == "lo" {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 9 {
			continue
		}
		rx, errRX := strconv.ParseUint(fields[0], 10, 64)
		tx, errTX := strconv.ParseUint(fields[8], 10, 64)
		if errRX == nil && errTX == nil {
			out = append(out, networkStats{Name: name, RXBytes: rx, TXBytes: tx})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readDisks() []diskStats {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil
	}
	var out []diskStats
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.HasPrefix(fields[0], "/dev/") || seen[fields[1]] {
			continue
		}
		seen[fields[1]] = true
		var stat syscall.Statfs_t
		if syscall.Statfs(fields[1], &stat) != nil || stat.Blocks == 0 {
			continue
		}
		total := stat.Blocks * uint64(stat.Bsize)
		available := stat.Bavail * uint64(stat.Bsize)
		if available > total {
			available = total
		}
		used := total - available
		out = append(out, diskStats{Device: fields[0], Mountpoint: fields[1], Total: total, Used: used, Available: available, Percent: 100 * float64(used) / float64(total)})
	}
	return out
}

func readTemperature() *float64 {
	files, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	hwmon, _ := filepath.Glob("/sys/class/hwmon/hwmon*/temp*_input")
	files = append(files, hwmon...)
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		if err != nil {
			continue
		}
		if value > 1000 {
			value /= 1000
		}
		if value >= -20 && value <= 150 {
			celsius := value
			return &celsius
		}
	}
	return nil
}

func readUptime() (uint64, error) {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0, errors.New("uptime unavailable")
	}
	seconds, err := strconv.ParseFloat(fields[0], 64)
	return uint64(seconds), err
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "Desconocido"
	}
	return strings.TrimSpace(string(data))
}

func readDistribution() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"'")
		}
	}
	return "Linux"
}

func readProcessor() string {
	file, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return "Desconocido"
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), ":", 2)
		if len(parts) == 2 && (strings.TrimSpace(parts[0]) == "model name" || strings.TrimSpace(parts[0]) == "Hardware") {
			return strings.TrimSpace(parts[1])
		}
	}
	return fmt.Sprintf("%d núcleos", runtime.NumCPU())
}

func readProcesses(limit int) []processStats {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []processStats
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "status"))
		if err != nil {
			continue
		}
		item := processStats{PID: pid}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "Name:") {
				item.Name = strings.TrimSpace(strings.TrimPrefix(line, "Name:"))
			}
			if strings.HasPrefix(line, "VmRSS:") {
				fields := strings.Fields(line)
				if len(fields) > 1 {
					kb, _ := strconv.ParseUint(fields[1], 10, 64)
					item.MemoryBytes = kb * 1024
				}
			}
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MemoryBytes > out[j].MemoryBytes })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
