package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func pushToLoki(cfg config, result runResult) error {
	hostname, _ := os.Hostname()

	jobType := "command"
	cmdStr := strings.Join(cfg.Command, " ")
	if cfg.URL != "" {
		jobType = "url"
		cmdStr = cfg.URL
	}

	logEntry := map[string]interface{}{
		"name":        cfg.Name,
		"duration_ms": result.Duration.Milliseconds(),
		"exit_code":   result.ExitCode,
		"success":     result.Success,
		"type":        jobType,
		"host":        hostname,
	}

	if cfg.URL != "" {
		logEntry["url"] = cfg.URL
		logEntry["response_body"] = truncate(result.Stdout, 10000)
		if result.HTTPStatus > 0 {
			logEntry["http_status"] = result.HTTPStatus
		}
	} else {
		logEntry["command"] = cmdStr
		logEntry["stdout"] = truncate(result.Stdout, 10000)
		logEntry["stderr"] = truncate(result.Stderr, 10000)
	}

	if result.Error != "" {
		logEntry["error_message"] = result.Error
	}

	logLine, err := json.Marshal(logEntry)
	if err != nil {
		return fmt.Errorf("marshal log: %w", err)
	}

	successStr := "true"
	if !result.Success {
		successStr = "false"
	}

	payload := map[string]interface{}{
		"streams": []map[string]interface{}{
			{
				"stream": map[string]string{
					"job":  "runwatch",
					"name": cfg.Name,
					"success":   successStr,
					"type":      jobType,
					"host":      hostname,
				},
				"values": [][]string{
					{fmt.Sprintf("%d", time.Now().UnixNano()), string(logLine)},
				},
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, cfg.LokiURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if cfg.LokiUser != "" && cfg.LokiPassword != "" {
		auth := base64.StdEncoding.EncodeToString([]byte(cfg.LokiUser + ":" + cfg.LokiPassword))
		req.Header.Set("Authorization", "Basic "+auth)
	}
	if cfg.LokiTenantID != "" {
		req.Header.Set("X-Scope-OrgID", cfg.LokiTenantID)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("push to loki: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("loki returned HTTP %d", resp.StatusCode)
	}

	return nil
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "...[truncated]"
}
