package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"
)

type runResult struct {
	ExitCode   int
	Stdout     string
	Stderr     string
	Duration   time.Duration
	Success    bool
	Error      string
	HTTPStatus int
}

func run(cfg config) runResult {
	if cfg.URL != "" {
		return runURL(cfg)
	}
	return runCommand(cfg)
}

func runCommand(cfg config) runResult {
	var ctx context.Context
	var cancel context.CancelFunc
	if cfg.Timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(cfg.Timeout)*time.Second)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	defer cancel()

	var cmd *exec.Cmd
	if len(cfg.Command) == 1 {
		cmd = exec.CommandContext(ctx, "sh", "-c", cfg.Command[0])
	} else {
		cmd = exec.CommandContext(ctx, cfg.Command[0], cfg.Command[1:]...)
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &stdoutBuf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &stderrBuf)

	err := cmd.Run()

	result := runResult{
		Stdout: stdoutBuf.String(),
		Stderr: stderrBuf.String(),
	}

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			result.ExitCode = 124
			result.Error = fmt.Sprintf("timeout after %ds", cfg.Timeout)
		} else if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = 1
			result.Error = err.Error()
		}
	}

	result.Success = result.ExitCode == 0
	return result
}

func runURL(cfg config) runResult {
	var ctx context.Context
	var cancel context.CancelFunc
	if cfg.Timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(cfg.Timeout)*time.Second)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL, nil)
	if err != nil {
		msg := fmt.Sprintf("invalid URL: %v", err)
		fmt.Fprintln(os.Stderr, msg)
		return runResult{ExitCode: 1, Error: msg}
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var exitCode int
		var errMsg string
		if ctx.Err() == context.DeadlineExceeded {
			exitCode = 124
			errMsg = fmt.Sprintf("timeout after %ds", cfg.Timeout)
		} else {
			exitCode = 1
			errMsg = err.Error()
		}
		fmt.Fprintln(os.Stderr, errMsg)
		return runResult{ExitCode: exitCode, Error: errMsg}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 1MB limit
	bodyStr := string(body)

	// Tee response body to stdout
	fmt.Fprint(os.Stdout, bodyStr)

	result := runResult{
		Stdout:     bodyStr,
		HTTPStatus: resp.StatusCode,
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		result.ExitCode = 0
		result.Success = true
	} else {
		result.ExitCode = 1
		result.Error = fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
		fmt.Fprintln(os.Stderr, result.Error)
	}

	return result
}
