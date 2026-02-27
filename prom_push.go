package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func pushMetrics(cfg config, result runResult) error {
	hostname, _ := os.Hostname()

	successVal := 0
	if result.Success {
		successVal = 1
	}
	now := time.Now().Unix()

	var b strings.Builder
	b.WriteString("# HELP runwatch_last_exit_code Exit code of the last job run\n")
	b.WriteString("# TYPE runwatch_last_exit_code gauge\n")
	fmt.Fprintf(&b, "runwatch_last_exit_code{name=%q,host=%q} %d\n", cfg.Name, hostname, result.ExitCode)

	b.WriteString("# HELP runwatch_last_duration_seconds Duration of the last job run\n")
	b.WriteString("# TYPE runwatch_last_duration_seconds gauge\n")
	fmt.Fprintf(&b, "runwatch_last_duration_seconds{name=%q,host=%q} %.3f\n", cfg.Name, hostname, result.Duration.Seconds())

	b.WriteString("# HELP runwatch_last_run_timestamp_seconds Unix timestamp of the last job run\n")
	b.WriteString("# TYPE runwatch_last_run_timestamp_seconds gauge\n")
	fmt.Fprintf(&b, "runwatch_last_run_timestamp_seconds{name=%q,host=%q} %d\n", cfg.Name, hostname, now)

	b.WriteString("# HELP runwatch_last_success Whether the last run succeeded (1=success, 0=failure)\n")
	b.WriteString("# TYPE runwatch_last_success gauge\n")
	fmt.Fprintf(&b, "runwatch_last_success{name=%q,host=%q} %d\n", cfg.Name, hostname, successVal)

	req, err := http.NewRequest(http.MethodPost, cfg.PromURL, strings.NewReader(b.String()))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "text/plain")
	if cfg.PromUser != "" && cfg.PromPassword != "" {
		auth := base64.StdEncoding.EncodeToString([]byte(cfg.PromUser + ":" + cfg.PromPassword))
		req.Header.Set("Authorization", "Basic "+auth)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("push metrics: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("prom push returned HTTP %d", resp.StatusCode)
	}

	return nil
}
