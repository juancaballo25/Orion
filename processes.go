package main

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type procStat struct {
	PID        int
	Name       string
	State      string
	CPUTicks   uint64
	StartTicks uint64
}

func parseProcStat(data string) (procStat, error) {
	openParen := strings.IndexByte(data, '(')
	closeParen := strings.LastIndexByte(data, ')')
	if openParen < 0 || closeParen < openParen || closeParen+1 >= len(data) {
		return procStat{}, errors.New("invalid proc stat")
	}
	prefix := strings.Fields(data[:openParen])
	if len(prefix) == 0 {
		return procStat{}, errors.New("invalid proc pid")
	}
	pid, err := strconv.Atoi(prefix[0])
	if err != nil {
		return procStat{}, err
	}
	name := strings.TrimSpace(data[strings.IndexByte(data, '(')+1 : closeParen])
	fields := strings.Fields(data[closeParen+1:])
	if len(fields) <= 19 {
		return procStat{}, errors.New("truncated proc stat")
	}
	userTicks, err := strconv.ParseUint(fields[11], 10, 64)
	if err != nil {
		return procStat{}, err
	}
	systemTicks, err := strconv.ParseUint(fields[12], 10, 64)
	if err != nil {
		return procStat{}, err
	}
	startTicks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return procStat{}, err
	}
	return procStat{PID: pid, Name: name, State: fields[0], CPUTicks: userTicks + systemTicks, StartTicks: startTicks}, nil
}

func processCPUPercent(previousTicks, currentTicks uint64, elapsedSeconds float64) float64 {
	if elapsedSeconds <= 0 || currentTicks < previousTicks {
		return 0
	}
	return float64(currentTicks-previousTicks) / 100 / elapsedSeconds * 100
}

type procIdentity struct {
	startTicks uint64
	uid        uint64
}

func readProcIdentity(pid int) (procStat, uint64, uint64, int, error) {
	base := filepath.Join("/proc", strconv.Itoa(pid))
	statData, err := os.ReadFile(filepath.Join(base, "stat"))
	if err != nil {
		return procStat{}, 0, 0, 0, err
	}
	stat, err := parseProcStat(string(statData))
	if err != nil {
		return procStat{}, 0, 0, 0, err
	}
	file, err := os.Open(filepath.Join(base, "status"))
	if err != nil {
		return procStat{}, 0, 0, 0, err
	}
	defer file.Close()
	var uid, memoryKB uint64
	threads := 0
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "Uid:") {
			fields := strings.Fields(line)
			if len(fields) > 1 {
				uid, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		} else if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) > 1 {
				memoryKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		} else if strings.HasPrefix(line, "Threads:") {
			fields := strings.Fields(line)
			if len(fields) > 1 {
				threads, _ = strconv.Atoi(fields[1])
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return procStat{}, 0, 0, 0, err
	}
	return stat, uid, memoryKB * 1024, threads, nil
}

func criticalProcess(pid int, uid uint64, name, state string) bool {
	if pid <= 1 || uid == 0 || state == "K" {
		return true
	}
	switch name {
	case "systemd", "dbus-daemon", "polkitd", "sshd", "NetworkManager", "systemd-logind":
		return true
	default:
		return false
	}
}

var userNames = struct {
	sync.Once
	byID map[uint64]string
}{}

func processOwner(uid uint64) string {
	userNames.Do(func() {
		userNames.byID = make(map[uint64]string)
		file, err := os.Open("/etc/passwd")
		if err != nil {
			return
		}
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			fields := strings.SplitN(scanner.Text(), ":", 4)
			if len(fields) < 3 {
				continue
			}
			id, err := strconv.ParseUint(fields[2], 10, 64)
			if err == nil {
				userNames.byID[id] = fields[0]
			}
		}
	})
	if name := userNames.byID[uid]; name != "" {
		return name
	}
	return strconv.FormatUint(uid, 10)
}

func readProcesses(limit int) []processStats {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	memory, _ := readMemory()
	uptime, _ := readUptime()
	out := make([]processStats, 0, len(entries))
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		stat, uid, rss, threads, err := readProcIdentity(pid)
		if err != nil {
			continue
		}
		critical := criticalProcess(pid, uid, stat.Name, stat.State)
		out = append(out, processStats{
			PID: pid, Name: stat.Name, User: processOwner(uid), MemoryBytes: rss,
			MemoryPercent: memoryPercent(rss, memory.Total), RuntimeSeconds: processRuntime(uptime, stat.StartTicks),
			State: stat.State, Threads: threads, StartTicks: stat.StartTicks,
			RequiresPrivileges: uid != uint64(os.Getuid()), Critical: critical,
			CanTerminate: uid == uint64(os.Getuid()) && pid > 1 && pid != os.Getpid() && !critical,
			cpuTicks:     stat.CPUTicks,
		})
	}
	if limit > 0 && len(out) > limit {
		sort.Slice(out, func(i, j int) bool { return out[i].MemoryBytes > out[j].MemoryBytes })
		out = out[:limit]
	}
	return out
}

func memoryPercent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(used) / float64(total)
}

func processRuntime(uptime, startTicks uint64) uint64 {
	started := startTicks / 100
	if started >= uptime {
		return 0
	}
	return uptime - started
}

type processSample struct {
	startTicks uint64
	cpuTicks   uint64
}

type processCollector struct {
	mu       sync.Mutex
	previous map[int]processSample
	sampled  time.Time
}

func (c *processCollector) list() []processStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	items := readProcesses(0)
	elapsed := now.Sub(c.sampled).Seconds()
	previous := make(map[int]processSample, len(items))
	for i := range items {
		current := processSample{startTicks: items[i].StartTicks, cpuTicks: items[i].cpuTicks}
		if prior, ok := c.previous[items[i].PID]; ok && prior.startTicks == current.startTicks {
			items[i].CPUPercent = processCPUPercent(prior.cpuTicks, current.cpuTicks, elapsed)
			items[i].CPUAvailable = elapsed > 0
		}
		previous[items[i].PID] = current
	}
	c.previous, c.sampled = previous, now
	sort.Slice(items, func(i, j int) bool {
		if items[i].MemoryBytes != items[j].MemoryBytes {
			return items[i].MemoryBytes > items[j].MemoryBytes
		}
		return items[i].PID < items[j].PID
	})
	return items
}

var (
	errProcessNotFound = errors.New("process not found")
	errProcessChanged  = errors.New("process identity changed")
	errProcessCritical = errors.New("critical process is protected")
	errProcessOwner    = errors.New("process belongs to another user")
)

func signalProcess(pid int, startTicks uint64, signal unix.Signal) error {
	if pid <= 1 || pid == os.Getpid() || startTicks == 0 {
		return errProcessCritical
	}
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	stat, uid, _, _, err := readProcIdentity(pid)
	if err != nil {
		return errProcessNotFound
	}
	if stat.PID != pid || stat.StartTicks != startTicks {
		return errProcessChanged
	}
	if criticalProcess(pid, uid, stat.Name, stat.State) {
		return errProcessCritical
	}
	if uid != uint64(os.Getuid()) {
		return errProcessOwner
	}
	return unix.PidfdSendSignal(fd, signal, nil, 0)
}

func validProcessSignal(signal string) (unix.Signal, bool) {
	switch signal {
	case "SIGTERM":
		return unix.SIGTERM, true
	case "SIGKILL":
		return unix.SIGKILL, true
	default:
		return 0, false
	}
}

func processSignalError(err error) (int, string, string) {
	switch {
	case errors.Is(err, errProcessNotFound), errors.Is(err, syscall.ESRCH):
		return 404, "PROCESS_NOT_FOUND", "El proceso ya no existe"
	case errors.Is(err, errProcessChanged):
		return 409, "PROCESS_CHANGED", "El PID ahora corresponde a otro proceso; actualiza la lista"
	case errors.Is(err, errProcessCritical):
		return 403, "PROCESS_PROTECTED", "OriónF protege este proceso crítico"
	case errors.Is(err, errProcessOwner), errors.Is(err, syscall.EPERM):
		return 403, "PRIVILEGE_REQUIRED", "El proceso pertenece a otro usuario y requiere privilegios especiales"
	case errors.Is(err, unix.ENOSYS), errors.Is(err, unix.EOPNOTSUPP):
		return 503, "PIDFD_UNAVAILABLE", "Este kernel no ofrece señales seguras mediante pidfd"
	default:
		return 500, "SIGNAL_FAILED", "No se pudo enviar la señal"
	}
}

func validProcessPID(value string) (int, bool) {
	pid, err := strconv.Atoi(value)
	return pid, err == nil && len(value) <= 10 && pid > 1 && pid != os.Getpid() && pid <= 1<<30
}

func processCommandAvailable() bool { return runtime.GOOS == "linux" }
