package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var Version = "dev"

type config struct {
	Name    string
	URL     string
	Timeout int
	NoProm  bool
	NoLoki  bool
	Command []string
	// Loki
	LokiURL      string
	LokiUser     string
	LokiPassword string
	LokiTenantID string
	// Prometheus
	TextfileDir  string
	PromURL      string
	PromUser     string
	PromPassword string
}

func main() {
	name := flag.String("n", "", "Job name (required)")
	url := flag.String("u", "", "URL to fetch (URL mode)")
	timeout := flag.Int("t", 0, "Timeout in seconds (0 = no limit)")
	noProm := flag.Bool("no-prom", false, "Disable .prom textfile output")
	noLoki := flag.Bool("no-loki", false, "Disable Loki push")
	version := flag.Bool("version", false, "Print version and exit")
	testMode := flag.Bool("test", false, "Send test data to configured backends and exit")
	flag.Parse()

	if *name == "" {
		if v := os.Getenv("RUNWATCH_DEFAULT_NAME"); v != "" {
			*name = v
		}
	}

	var timeoutSet bool
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "t" {
			timeoutSet = true
		}
	})
	if !timeoutSet {
		if v := os.Getenv("RUNWATCH_DEFAULT_TIMEOUT"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				*timeout = n
			}
		}
	}

	if *version {
		fmt.Printf("runwatch %s\nhttps://github.com/evox95/runwatch\n", Version)
		os.Exit(0)
	}

	if *testMode && *name == "" {
		*name = "test"
	}

	if *name == "" {
		fmt.Fprintln(os.Stderr, "runwatch: -n (job name) is required")
		os.Exit(2)
	}

	cmd := flag.Args()
	if !*testMode && *url == "" && len(cmd) == 0 {
		fmt.Fprintln(os.Stderr, "runwatch: provide a command after -- or use -u for URL mode")
		os.Exit(2)
	}

	cfg := config{
		Name:    *name,
		URL:     *url,
		Timeout: *timeout,
		NoProm:  *noProm,
		NoLoki:  *noLoki,
		Command: cmd,
	}

	loadConfig(&cfg)

	if *testMode {
		os.Exit(runTest(cfg))
	}

	start := time.Now()
	result := run(cfg)
	result.Duration = time.Since(start)

	// Report to Prometheus textfile
	if !cfg.NoProm && cfg.TextfileDir != "" {
		if err := writeTextfile(cfg, result); err != nil {
			fmt.Fprintf(os.Stderr, "runwatch: textfile write error: %v\n", err)
		}
	}

	// Report to Loki
	if !cfg.NoLoki && cfg.LokiURL != "" {
		if err := pushToLoki(cfg, result); err != nil {
			fmt.Fprintf(os.Stderr, "runwatch: loki push error: %v\n", err)
		}
	}

	// Report to Prometheus push endpoint
	if !cfg.NoProm && cfg.PromURL != "" {
		if err := pushMetrics(cfg, result); err != nil {
			fmt.Fprintf(os.Stderr, "runwatch: prom push error: %v\n", err)
		}
	}

	os.Exit(result.ExitCode)
}

func runTest(cfg config) int {
	result := runResult{
		ExitCode: 0,
		Stdout:   "runwatch test",
		Stderr:   "",
		Duration: 0,
		Success:  true,
	}

	anyFailed := false

	// Loki
	if cfg.NoLoki {
		fmt.Println("Loki push ........... disabled")
	} else if cfg.LokiURL == "" {
		fmt.Println("Loki push ........... not configured")
	} else if err := pushToLoki(cfg, result); err != nil {
		fmt.Printf("Loki push ........... ERROR: %v\n", err)
		anyFailed = true
	} else {
		fmt.Println("Loki push ........... OK")
	}

	// Prometheus push
	if cfg.NoProm {
		fmt.Println("Prometheus push ..... disabled")
	} else if cfg.PromURL == "" {
		fmt.Println("Prometheus push ..... not configured")
	} else if err := pushMetrics(cfg, result); err != nil {
		fmt.Printf("Prometheus push ..... ERROR: %v\n", err)
		anyFailed = true
	} else {
		fmt.Println("Prometheus push ..... OK")
	}

	// Prometheus textfile
	if cfg.NoProm {
		fmt.Println("Prometheus textfile . disabled")
	} else if cfg.TextfileDir == "" {
		fmt.Println("Prometheus textfile . not configured")
	} else if err := writeTextfile(cfg, result); err != nil {
		fmt.Printf("Prometheus textfile . ERROR: %v\n", err)
		anyFailed = true
	} else {
		fmt.Println("Prometheus textfile . OK")
	}

	if anyFailed {
		return 1
	}
	return 0
}

func loadConfig(cfg *config) {
	// Load from config file first (lowest priority)
	loadConfigFile(cfg, "/etc/runwatch.conf")

	// Env vars override config file
	if v := os.Getenv("RUNWATCH_LOKI_URL"); v != "" {
		cfg.LokiURL = v
	}
	if v := os.Getenv("RUNWATCH_LOKI_USER"); v != "" {
		cfg.LokiUser = v
	}
	if v := os.Getenv("RUNWATCH_LOKI_PASSWORD"); v != "" {
		cfg.LokiPassword = v
	}
	if v := os.Getenv("RUNWATCH_LOKI_TENANT_ID"); v != "" {
		cfg.LokiTenantID = v
	}
	if v := os.Getenv("RUNWATCH_PROM_TEXTFILE_DIR"); v != "" {
		cfg.TextfileDir = v
	}
	if v := os.Getenv("RUNWATCH_PROM_URL"); v != "" {
		cfg.PromURL = v
	}
	if v := os.Getenv("RUNWATCH_PROM_USER"); v != "" {
		cfg.PromUser = v
	}
	if v := os.Getenv("RUNWATCH_PROM_PASSWORD"); v != "" {
		cfg.PromPassword = v
	}
}

func loadConfigFile(cfg *config, path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "RUNWATCH_LOKI_URL":
			if cfg.LokiURL == "" {
				cfg.LokiURL = val
			}
		case "RUNWATCH_LOKI_USER":
			if cfg.LokiUser == "" {
				cfg.LokiUser = val
			}
		case "RUNWATCH_LOKI_PASSWORD":
			if cfg.LokiPassword == "" {
				cfg.LokiPassword = val
			}
		case "RUNWATCH_LOKI_TENANT_ID":
			if cfg.LokiTenantID == "" {
				cfg.LokiTenantID = val
			}
		case "RUNWATCH_PROM_TEXTFILE_DIR":
			if cfg.TextfileDir == "" {
				cfg.TextfileDir = val
			}
		case "RUNWATCH_PROM_URL":
			if cfg.PromURL == "" {
				cfg.PromURL = val
			}
		case "RUNWATCH_PROM_USER":
			if cfg.PromUser == "" {
				cfg.PromUser = val
			}
		case "RUNWATCH_PROM_PASSWORD":
			if cfg.PromPassword == "" {
				cfg.PromPassword = val
			}
		}
	}
}
