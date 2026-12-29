package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestParseProcStatHandlesParenthesesInProcessName(t *testing.T) {
	fields := make([]string, 20)
	for i := range fields {
		fields[i] = "0"
	}
	fields[0] = "R"
	fields[11] = "1200"
	fields[12] = "300"
	fields[19] = "9000"
	data := "456 (worker (io)) " + strings.Join(fields, " ")

	got, err := parseProcStat(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.PID != 456 || got.State != "R" || got.CPUTicks != 1500 || got.StartTicks != 9000 {
		t.Fatalf("parseProcStat() = %+v", got)
	}
}

func TestParseProcStatRejectsTruncatedData(t *testing.T) {
	if _, err := parseProcStat("21 (worker) S 1"); err == nil {
		t.Fatal("parseProcStat accepted a truncated stat record")
	}
}

func TestProcessCPUPercentUsesElapsedWallTime(t *testing.T) {
	if got := processCPUPercent(100, 300, 2); got != 100 {
		t.Fatalf("processCPUPercent() = %.2f, want 100", got)
	}
}

func TestSignalProcessUsesPIDFDAndRejectsStaleIdentity(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(sleep, "30")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	}()

	stat, _, _, _, err := readProcIdentity(command.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := signalProcess(command.Process.Pid, stat.StartTicks+1, unix.SIGTERM); !errors.Is(err, errProcessChanged) {
		t.Fatalf("stale identity error = %v, want errProcessChanged", err)
	}
	if err := signalProcess(command.Process.Pid, stat.StartTicks, unix.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err == nil {
		t.Fatal("SIGTERM did not terminate the test child")
	}
}

func TestSignalProcessProtectsPIDOne(t *testing.T) {
	if err := signalProcess(1, 1, unix.SIGTERM); !errors.Is(err, errProcessCritical) {
		t.Fatalf("signalProcess(PID 1) error = %v, want errProcessCritical", err)
	}
}

func TestProcessActionHandlerRequiresConfirmation(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/processes/999999/actions", strings.NewReader(`{"signal":"SIGTERM","startTicks":42,"confirm":false}`))
	request.SetPathValue("pid", "999999")
	request.Host = "127.0.0.1:4173"
	request.Header.Set("Origin", "http://127.0.0.1:4173")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	processActionHandler(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
}
