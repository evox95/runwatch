# runwatch

Universal command/URL wrapper that reports execution results to **Loki** (logs) and **Prometheus** (metrics). Zero dependencies, single static binary. Perfect as a crontab wrapper to monitor scheduled jobs.

runwatch wraps any command or URL check, captures its output and exit code, then pushes structured logs to Loki and writes metrics in Prometheus text exposition format. All reporters are optional - if no backends are configured, runwatch simply runs the command and passes through the exit code.

## Features

- **Command mode** - wrap any shell command, capture stdout/stderr
- **URL mode** - HTTP GET with status code checking (2xx = success)
- **Loki reporter** - push structured JSON logs with labels
- **Prometheus textfile collector** - write `.prom` files with gauges and counters
- **Prometheus push** - POST metrics to Pushgateway, VictoriaMetrics, or any compatible endpoint
- **Configurable timeout** with exit code 124 on timeout (like GNU timeout)
- **Transparent** - stdout/stderr are passed through to the caller
- **Non-intrusive** - reporter errors go to stderr but don't affect the exit code

## Installation

### Homebrew (macOS/Linux)

```bash
brew tap evox95/tap
brew install runwatch
```

### Binary

Download a prebuilt binary from [Releases](https://github.com/evox95/runwatch/releases) and place it in your PATH:

```bash
sudo mv runwatch /usr/local/bin/
```

### Build from source

Requires Go 1.22+.

```bash
make build
sudo mv runwatch /usr/local/bin/
```

## Usage

```
runwatch -n <job-name> [options] -- <command> [args...]
runwatch -n <job-name> [options] -u <url>
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-n` | (required) | Job name - used in labels and filenames |
| `-u` | | URL to fetch (URL mode, instead of command) |
| `-t` | `0` (no limit) | Timeout in seconds (0 = no limit) |
| `--no-prom` | `false` | Disable Prometheus reporters (textfile + push) |
| `--no-loki` | `false` | Disable Loki reporter |
| `--test` | `false` | Send test data to configured backends and exit |
| `--version` | | Print version and exit |

### Examples

```bash
# Wrap a backup script
runwatch -n backup-db -- /usr/local/bin/backup.sh

# Wrap with shell features (pipes, redirects)
runwatch -n cleanup -- "find /tmp -mtime +7 -delete"

# URL health check
runwatch -n api-health -u https://api.example.com/health

# With timeout
runwatch -n slow-job -t 60 -- ./long-running-task.sh

# Disable Loki, keep only Prometheus
runwatch -n local-job --no-loki -- ./task.sh

# Test connectivity to all configured backends
runwatch --test
```

### Crontab example

```cron
RUNWATCH_LOKI_URL=https://loki.example.com/loki/api/v1/push
RUNWATCH_LOKI_USER=myuser
RUNWATCH_LOKI_PASSWORD=secret123
RUNWATCH_PROM_TEXTFILE_DIR=/var/lib/node_exporter/textfile

*/5 * * * * runwatch -n backup-db -- /usr/local/bin/backup.sh
0 * * * * runwatch -n api-health -u https://api.example.com/health
```

## Configuration

runwatch reads configuration from two sources (in order of priority):

1. **Environment variables** (highest priority)
2. **Config file** `/etc/runwatch.conf` (lowest priority)

Environment variables always override values from the config file.

### Variables

| Variable | Description |
|----------|-------------|
| `RUNWATCH_DEFAULT_NAME` | Default job name (used when `-n` is not provided) |
| `RUNWATCH_DEFAULT_TIMEOUT` | Default timeout in seconds (used when `-t` is not provided) |
| `RUNWATCH_LOKI_URL` | Full Loki push endpoint URL |
| `RUNWATCH_LOKI_USER` | Loki basic auth username |
| `RUNWATCH_LOKI_PASSWORD` | Loki basic auth password |
| `RUNWATCH_LOKI_TENANT_ID` | Loki `X-Scope-OrgID` header (multi-tenant) |
| `RUNWATCH_PROM_TEXTFILE_DIR` | Path to node_exporter textfile collector directory |
| `RUNWATCH_PROM_URL` | Prometheus push endpoint URL (Pushgateway-compatible) |
| `RUNWATCH_PROM_USER` | Prometheus push basic auth username |
| `RUNWATCH_PROM_PASSWORD` | Prometheus push basic auth password |
All variables are optional. A reporter is enabled only when its required URL/path is set.

### Config file example

```bash
# /etc/runwatch.conf

# Defaults
# RUNWATCH_DEFAULT_NAME=my-job
# RUNWATCH_DEFAULT_TIMEOUT=60

# Loki
RUNWATCH_LOKI_URL=https://loki.example.com/loki/api/v1/push
RUNWATCH_LOKI_USER=myuser
RUNWATCH_LOKI_PASSWORD=secret123
RUNWATCH_LOKI_TENANT_ID=mytenant

# Prometheus - textfile collector
RUNWATCH_PROM_TEXTFILE_DIR=/var/lib/node_exporter/textfile

# Prometheus - push (Pushgateway / VictoriaMetrics)
# RUNWATCH_PROM_URL=https://pushgateway.example.com/metrics/job/runwatch
# RUNWATCH_PROM_USER=admin
# RUNWATCH_PROM_PASSWORD=secret
```

## Reporters

### Loki

Enabled when `RUNWATCH_LOKI_URL` is set and `--no-loki` is not used.

Pushes structured JSON log entries with stream labels:

```
job="runwatch", name="<name>", success="true|false", type="command|url", host="<hostname>"
```

Log entry fields: `name`, `duration_ms`, `exit_code`, `success`, `type`, `host`, `command`/`url`, `stdout`, `stderr`, `error_message`, `http_status`.

- **Basic auth**: used only when both `RUNWATCH_LOKI_USER` and `RUNWATCH_LOKI_PASSWORD` are set
- **Multi-tenant**: sends `X-Scope-OrgID` header when `RUNWATCH_LOKI_TENANT_ID` is set

### Prometheus textfile collector

Enabled when `RUNWATCH_PROM_TEXTFILE_DIR` is set and `--no-prom` is not used.

Writes `runwatch_<name>.prom` files to the configured directory. Files are written atomically (tmp + rename). Metrics:

| Metric | Type | Description |
|--------|------|-------------|
| `runwatch_last_exit_code` | gauge | Exit code of the last run |
| `runwatch_last_duration_seconds` | gauge | Duration of the last run |
| `runwatch_last_run_timestamp_seconds` | gauge | Unix timestamp of the last run |
| `runwatch_last_success` | gauge | 1 if last run succeeded, 0 otherwise |
| `runwatch_runs_total` | counter | Total runs by status (`success`/`failure`) |

Counters are persisted by reading the previous `.prom` file before writing.

### Prometheus push

Enabled when `RUNWATCH_PROM_URL` is set and `--no-prom` is not used.

POSTs metrics in Prometheus text exposition format (`Content-Type: text/plain`). Compatible with:

- [Prometheus Pushgateway](https://github.com/prometheus/pushgateway)
- [VictoriaMetrics](https://docs.victoriametrics.com/#how-to-import-data-in-prometheus-exposition-format) (`/api/v1/import/prometheus`)
- Any endpoint accepting Prometheus text format

The URL is used as-is (provide the full path, e.g. `https://pushgateway.example.com/metrics/job/runwatch`).

Metrics (gauges only - no counters, as those require local state):

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `runwatch_last_exit_code` | gauge | `name`, `host` | Exit code of the last run |
| `runwatch_last_duration_seconds` | gauge | `name`, `host` | Duration of the last run |
| `runwatch_last_run_timestamp_seconds` | gauge | `name`, `host` | Unix timestamp of the last run |
| `runwatch_last_success` | gauge | `name`, `host` | 1 if last run succeeded, 0 otherwise |

- **Basic auth**: used only when both `RUNWATCH_PROM_USER` and `RUNWATCH_PROM_PASSWORD` are set

## Exit codes

runwatch preserves the wrapped command's exit code. Special cases:

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | Command/URL failure |
| `2` | runwatch usage error (missing `-n`, no command) |
| `124` | Timeout exceeded |

## License

MIT
