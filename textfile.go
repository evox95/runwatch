package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func writeTextfile(cfg config, result runResult) error {
	dir := cfg.TextfileDir
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}

	filename := filepath.Join(dir, fmt.Sprintf("runwatch_%s.prom", cfg.Name))

	// Read existing counters
	successCount, failureCount := readExistingCounters(filename, cfg.Name)
	if result.Success {
		successCount++
	} else {
		failureCount++
	}

	successVal := 0
	if result.Success {
		successVal = 1
	}
	now := time.Now().Unix()

	content := formatMetrics(cfg.Name, result.ExitCode, result.Duration.Seconds(), now, successVal, successCount, failureCount)

	// Atomic write: tmp file -> rename
	tmp := filename + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		return fmt.Errorf("write tmp: %w", err)
	}
	if err := os.Rename(tmp, filename); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("rename: %w", err)
	}

	return nil
}

func formatMetrics(name string, exitCode int, duration float64, timestamp int64, success int, successCount, failureCount int64) string {
	var b strings.Builder

	b.WriteString("# HELP runwatch_last_exit_code Exit code of the last job run\n")
	b.WriteString("# TYPE runwatch_last_exit_code gauge\n")
	fmt.Fprintf(&b, "runwatch_last_exit_code{name=%q} %d\n", name, exitCode)

	b.WriteString("# HELP runwatch_last_duration_seconds Duration of the last job run\n")
	b.WriteString("# TYPE runwatch_last_duration_seconds gauge\n")
	fmt.Fprintf(&b, "runwatch_last_duration_seconds{name=%q} %.3f\n", name, duration)

	b.WriteString("# HELP runwatch_last_run_timestamp_seconds Unix timestamp of the last job run\n")
	b.WriteString("# TYPE runwatch_last_run_timestamp_seconds gauge\n")
	fmt.Fprintf(&b, "runwatch_last_run_timestamp_seconds{name=%q} %d\n", name, timestamp)

	b.WriteString("# HELP runwatch_last_success Whether the last run succeeded (1=success, 0=failure)\n")
	b.WriteString("# TYPE runwatch_last_success gauge\n")
	fmt.Fprintf(&b, "runwatch_last_success{name=%q} %d\n", name, success)

	b.WriteString("# HELP runwatch_runs_total Total number of job runs\n")
	b.WriteString("# TYPE runwatch_runs_total counter\n")
	fmt.Fprintf(&b, "runwatch_runs_total{name=%q,status=\"success\"} %d\n", name, successCount)
	fmt.Fprintf(&b, "runwatch_runs_total{name=%q,status=\"failure\"} %d\n", name, failureCount)

	return b.String()
}

func readExistingCounters(filename, name string) (success, failure int64) {
	f, err := os.Open(filename)
	if err != nil {
		return 0, 0
	}
	defer f.Close()

	// Try to get a shared lock for reading
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		fmt.Fprintf(os.Stderr, "runwatch: flock %s: %v\n", filename, err)
	} else {
		defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		if !strings.HasPrefix(line, "runwatch_runs_total") {
			continue
		}
		// Parse: runwatch_runs_total{name="X",status="success"} 42
		if strings.Contains(line, fmt.Sprintf("name=%q", name)) {
			parts := strings.Fields(line)
			if len(parts) < 2 {
				continue
			}
			val, err := strconv.ParseInt(parts[len(parts)-1], 10, 64)
			if err != nil {
				continue
			}
			if strings.Contains(line, `status="success"`) {
				success = val
			} else if strings.Contains(line, `status="failure"`) {
				failure = val
			}
		}
	}
	return
}
