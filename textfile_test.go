package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFormatMetrics(t *testing.T) {
	got := formatMetrics("backup-db", 0, 12.345, 1740700000, 1, 42, 3)

	expected := []string{
		`runwatch_last_exit_code{name="backup-db"} 0`,
		`runwatch_last_duration_seconds{name="backup-db"} 12.345`,
		`runwatch_last_run_timestamp_seconds{name="backup-db"} 1740700000`,
		`runwatch_last_success{name="backup-db"} 1`,
		`runwatch_runs_total{name="backup-db",status="success"} 42`,
		`runwatch_runs_total{name="backup-db",status="failure"} 3`,
	}

	for _, exp := range expected {
		if !strings.Contains(got, exp) {
			t.Errorf("missing metric line: %s\ngot:\n%s", exp, got)
		}
	}
}

func TestFormatMetricsFailure(t *testing.T) {
	got := formatMetrics("import", 1, 5.0, 1740700000, 0, 10, 5)

	if !strings.Contains(got, `runwatch_last_exit_code{name="import"} 1`) {
		t.Error("expected exit code 1")
	}
	if !strings.Contains(got, `runwatch_last_success{name="import"} 0`) {
		t.Error("expected success 0")
	}
}

func TestWriteTextfile(t *testing.T) {
	dir := t.TempDir()

	cfg := config{
		Name:        "test-job",
		TextfileDir: dir,
	}
	result := runResult{
		ExitCode: 0,
		Success:  true,
		Duration: 2500 * time.Millisecond,
	}

	err := writeTextfile(cfg, result)
	if err != nil {
		t.Fatalf("writeTextfile: %v", err)
	}

	filename := filepath.Join(dir, "runwatch_test-job.prom")
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatalf("read prom file: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, `runwatch_last_exit_code{name="test-job"} 0`) {
		t.Error("missing exit code metric")
	}
	if !strings.Contains(content, `runwatch_runs_total{name="test-job",status="success"} 1`) {
		t.Error("expected success counter = 1")
	}
	if !strings.Contains(content, `runwatch_runs_total{name="test-job",status="failure"} 0`) {
		t.Error("expected failure counter = 0")
	}
}

func TestWriteTextfileIncrementsCounters(t *testing.T) {
	dir := t.TempDir()

	cfg := config{
		Name:        "counter-test",
		TextfileDir: dir,
	}

	// First run: success
	err := writeTextfile(cfg, runResult{Success: true, Duration: time.Second})
	if err != nil {
		t.Fatalf("first write: %v", err)
	}

	// Second run: failure
	err = writeTextfile(cfg, runResult{Success: false, ExitCode: 1, Duration: time.Second})
	if err != nil {
		t.Fatalf("second write: %v", err)
	}

	// Third run: success
	err = writeTextfile(cfg, runResult{Success: true, Duration: time.Second})
	if err != nil {
		t.Fatalf("third write: %v", err)
	}

	filename := filepath.Join(dir, "runwatch_counter-test.prom")
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, `runwatch_runs_total{name="counter-test",status="success"} 2`) {
		t.Errorf("expected success=2, got:\n%s", content)
	}
	if !strings.Contains(content, `runwatch_runs_total{name="counter-test",status="failure"} 1`) {
		t.Errorf("expected failure=1, got:\n%s", content)
	}
}

func TestReadExistingCountersNoFile(t *testing.T) {
	s, f := readExistingCounters("/nonexistent/path", "test")
	if s != 0 || f != 0 {
		t.Errorf("expected 0,0 got %d,%d", s, f)
	}
}
