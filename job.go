package cds

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type JobConfig struct {
	Dataset string
	Target  string
	Request map[string]any
	Client  ClientConfig
}

type ClientConfig struct {
	URL               string
	Key               string
	VerifyTLS         *bool
	TimeoutSeconds    int
	RetryMax          int
	SleepMaxSeconds   int
	WaitUntilComplete *bool
	DeleteOnFinalize  *bool
	Progress          *bool
	FullStack         *bool
}

func LoadJobConfig(path string) (*JobConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	format := strings.ToLower(filepath.Ext(path))
	if format == "" {
		format = ".toml"
	}

	var cfg JobConfig
	switch format {
	case ".json":
		cfg, err = parseJSONJobConfig(data)
		if err != nil {
			return nil, fmt.Errorf("parse json config: %w", err)
		}
	case ".toml":
		cfg, err = parseJobConfig(string(data))
		if err != nil {
			return nil, fmt.Errorf("parse toml config: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported config format %q: use .toml or .json", format)
	}
	if cfg.Dataset == "" {
		return nil, fmt.Errorf("config %s: dataset is required", path)
	}
	if len(cfg.Request) == 0 {
		return nil, fmt.Errorf("config %s: request is required", path)
	}
	return &cfg, nil
}

func (cfg *JobConfig) ClientOptions() []Option {
	var opts []Option
	if cfg.Client.URL != "" {
		opts = append(opts, WithBaseURL(cfg.Client.URL))
	}
	if cfg.Client.Key != "" {
		opts = append(opts, WithAPIKey(cfg.Client.Key))
	}
	if cfg.Client.VerifyTLS != nil {
		opts = append(opts, WithVerifyTLS(*cfg.Client.VerifyTLS))
	}
	if cfg.Client.TimeoutSeconds > 0 {
		opts = append(opts, WithTimeout(time.Duration(cfg.Client.TimeoutSeconds)*time.Second))
	}
	if cfg.Client.RetryMax > 0 {
		opts = append(opts, WithRetryMax(cfg.Client.RetryMax))
	}
	if cfg.Client.SleepMaxSeconds > 0 {
		opts = append(opts, WithSleepMax(time.Duration(cfg.Client.SleepMaxSeconds)*time.Second))
	}
	if cfg.Client.WaitUntilComplete != nil {
		opts = append(opts, WithWaitUntilComplete(*cfg.Client.WaitUntilComplete))
	}
	if cfg.Client.DeleteOnFinalize != nil {
		opts = append(opts, WithDeleteOnFinalize(*cfg.Client.DeleteOnFinalize))
	}
	if cfg.Client.Progress != nil {
		opts = append(opts, WithProgress(*cfg.Client.Progress))
	}
	if cfg.Client.FullStack != nil {
		opts = append(opts, WithFullStack(*cfg.Client.FullStack))
	}
	return opts
}

func NewClientFromConfig(cfg ClientConfig, extraOpts ...Option) (*Client, error) {
	opts := cfgToOptions(cfg)
	opts = append(opts, extraOpts...)
	return NewClient(opts...)
}

func RunJob(ctx context.Context, cfg *JobConfig, extraOpts ...Option) (*Result, error) {
	if cfg == nil {
		return nil, fmt.Errorf("job config is nil")
	}
	client, err := NewClient(append(cfg.ClientOptions(), extraOpts...)...)
	if err != nil {
		return nil, err
	}
	if cfg.Target != "" {
		return client.Retrieve(ctx, cfg.Dataset, cfg.Request, cfg.Target)
	}
	return client.Retrieve(ctx, cfg.Dataset, cfg.Request)
}

func cfgToOptions(cfg ClientConfig) []Option {
	job := JobConfig{Client: cfg}
	return job.ClientOptions()
}

func parseJSONJobConfig(data []byte) (JobConfig, error) {
	type rawJobConfig struct {
		Dataset string         `json:"dataset"`
		Target  string         `json:"target"`
		Request map[string]any `json:"request"`
		Client  struct {
			URL               string `json:"url"`
			Key               string `json:"key"`
			VerifyTLS         *bool  `json:"verify_tls"`
			TimeoutSeconds    int    `json:"timeout_seconds"`
			RetryMax          int    `json:"retry_max"`
			SleepMaxSeconds   int    `json:"sleep_max_seconds"`
			WaitUntilComplete *bool  `json:"wait_until_complete"`
			DeleteOnFinalize  *bool  `json:"delete_on_finalize"`
			Progress          *bool  `json:"progress"`
			FullStack         *bool  `json:"full_stack"`
		} `json:"client"`
	}

	var raw rawJobConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return JobConfig{}, err
	}

	cfg := JobConfig{
		Dataset: raw.Dataset,
		Target:  raw.Target,
		Request: raw.Request,
		Client: ClientConfig{
			URL:               raw.Client.URL,
			Key:               raw.Client.Key,
			VerifyTLS:         raw.Client.VerifyTLS,
			TimeoutSeconds:    raw.Client.TimeoutSeconds,
			RetryMax:          raw.Client.RetryMax,
			SleepMaxSeconds:   raw.Client.SleepMaxSeconds,
			WaitUntilComplete: raw.Client.WaitUntilComplete,
			DeleteOnFinalize:  raw.Client.DeleteOnFinalize,
			Progress:          raw.Client.Progress,
			FullStack:         raw.Client.FullStack,
		},
	}
	if cfg.Request == nil {
		cfg.Request = map[string]any{}
	}
	return cfg, nil
}

func parseJobConfig(raw string) (JobConfig, error) {
	cfg := JobConfig{
		Request: map[string]any{},
	}
	section := ""
	scanner := bufio.NewScanner(strings.NewReader(raw))
	lineNo := 0

	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(stripComment(scanner.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			switch section {
			case "client", "request":
			default:
				return JobConfig{}, fmt.Errorf("line %d: unsupported section [%s]", lineNo, section)
			}
			continue
		}

		key, rawValue, ok := strings.Cut(line, "=")
		if !ok {
			return JobConfig{}, fmt.Errorf("line %d: expected key = value", lineNo)
		}
		key = strings.TrimSpace(key)
		rawValue = strings.TrimSpace(rawValue)
		value, err := parseTOMLValue(rawValue)
		if err != nil {
			return JobConfig{}, fmt.Errorf("line %d: %w", lineNo, err)
		}

		switch section {
		case "":
			switch key {
			case "dataset":
				s, ok := value.(string)
				if !ok {
					return JobConfig{}, fmt.Errorf("line %d: dataset must be a string", lineNo)
				}
				cfg.Dataset = s
			case "target":
				s, ok := value.(string)
				if !ok {
					return JobConfig{}, fmt.Errorf("line %d: target must be a string", lineNo)
				}
				cfg.Target = s
			default:
				return JobConfig{}, fmt.Errorf("line %d: unsupported root key %q", lineNo, key)
			}
		case "request":
			cfg.Request[key] = value
		case "client":
			if err := assignClientField(&cfg.Client, key, value, lineNo); err != nil {
				return JobConfig{}, err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return JobConfig{}, err
	}

	return cfg, nil
}

func assignClientField(cfg *ClientConfig, key string, value any, lineNo int) error {
	switch key {
	case "url":
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("line %d: client.url must be a string", lineNo)
		}
		cfg.URL = s
	case "key":
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("line %d: client.key must be a string", lineNo)
		}
		cfg.Key = s
	case "verify_tls":
		b, ok := value.(bool)
		if !ok {
			return fmt.Errorf("line %d: client.verify_tls must be a bool", lineNo)
		}
		cfg.VerifyTLS = &b
	case "timeout_seconds":
		n, ok := asInt(value)
		if !ok {
			return fmt.Errorf("line %d: client.timeout_seconds must be an integer", lineNo)
		}
		cfg.TimeoutSeconds = n
	case "retry_max":
		n, ok := asInt(value)
		if !ok {
			return fmt.Errorf("line %d: client.retry_max must be an integer", lineNo)
		}
		cfg.RetryMax = n
	case "sleep_max_seconds":
		n, ok := asInt(value)
		if !ok {
			return fmt.Errorf("line %d: client.sleep_max_seconds must be an integer", lineNo)
		}
		cfg.SleepMaxSeconds = n
	case "wait_until_complete":
		b, ok := value.(bool)
		if !ok {
			return fmt.Errorf("line %d: client.wait_until_complete must be a bool", lineNo)
		}
		cfg.WaitUntilComplete = &b
	case "delete_on_finalize":
		b, ok := value.(bool)
		if !ok {
			return fmt.Errorf("line %d: client.delete_on_finalize must be a bool", lineNo)
		}
		cfg.DeleteOnFinalize = &b
	case "progress":
		b, ok := value.(bool)
		if !ok {
			return fmt.Errorf("line %d: client.progress must be a bool", lineNo)
		}
		cfg.Progress = &b
	case "full_stack":
		b, ok := value.(bool)
		if !ok {
			return fmt.Errorf("line %d: client.full_stack must be a bool", lineNo)
		}
		cfg.FullStack = &b
	default:
		return fmt.Errorf("line %d: unsupported client key %q", lineNo, key)
	}
	return nil
}

func parseTOMLValue(raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty value")
	}
	if strings.HasPrefix(raw, "\"") {
		return strconv.Unquote(raw)
	}
	if raw == "true" {
		return true, nil
	}
	if raw == "false" {
		return false, nil
	}
	if strings.HasPrefix(raw, "[") {
		return parseArray(raw)
	}
	if i, err := strconv.Atoi(raw); err == nil {
		return i, nil
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return f, nil
	}
	return nil, fmt.Errorf("unsupported value %q", raw)
}

func parseArray(raw string) ([]any, error) {
	if !strings.HasPrefix(raw, "[") || !strings.HasSuffix(raw, "]") {
		return nil, fmt.Errorf("invalid array %q", raw)
	}
	inner := strings.TrimSpace(raw[1 : len(raw)-1])
	if inner == "" {
		return []any{}, nil
	}

	var (
		items   []any
		current strings.Builder
		inQuote bool
		depth   int
	)
	for _, r := range inner {
		switch r {
		case '"':
			current.WriteRune(r)
			inQuote = !inQuote
		case '[':
			current.WriteRune(r)
			if !inQuote {
				depth++
			}
		case ']':
			current.WriteRune(r)
			if !inQuote {
				depth--
			}
		case ',':
			if inQuote || depth > 0 {
				current.WriteRune(r)
				continue
			}
			value, err := parseTOMLValue(strings.TrimSpace(current.String()))
			if err != nil {
				return nil, err
			}
			items = append(items, value)
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}

	if strings.TrimSpace(current.String()) != "" {
		value, err := parseTOMLValue(strings.TrimSpace(current.String()))
		if err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	return items, nil
}

func stripComment(line string) string {
	var (
		b       strings.Builder
		inQuote bool
	)
	for _, r := range line {
		if r == '"' {
			inQuote = !inQuote
		}
		if r == '#' && !inQuote {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func asInt(v any) (int, bool) {
	n, ok := v.(int)
	return n, ok
}
