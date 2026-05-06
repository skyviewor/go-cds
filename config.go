package cds

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultBaseURL = "https://cds.climate.copernicus.eu/api"
	envURL         = "CDSAPI_URL"
	envKey         = "CDSAPI_KEY"
	envRC          = "CDSAPI_RC"
)

type config struct {
	URL    string
	Key    string
	Verify bool
}

func resolveConfig(url, key string, verify *bool) (config, error) {
	cfg := config{
		URL:    strings.TrimSpace(url),
		Key:    strings.TrimSpace(key),
		Verify: true,
	}
	if verify != nil {
		cfg.Verify = *verify
	}

	if cfg.URL == "" {
		cfg.URL = strings.TrimSpace(os.Getenv(envURL))
	}
	if cfg.Key == "" {
		cfg.Key = strings.TrimSpace(os.Getenv(envKey))
	}

	rcPath := os.Getenv(envRC)
	if rcPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return config{}, err
		}
		rcPath = filepath.Join(home, ".cdsapirc")
	}

	if cfg.URL == "" || cfg.Key == "" || verify == nil {
		fileCfg, err := readConfigFile(rcPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return config{}, err
		}
		if cfg.URL == "" {
			cfg.URL = fileCfg.URL
		}
		if cfg.Key == "" {
			cfg.Key = fileCfg.Key
		}
		if verify == nil {
			cfg.Verify = fileCfg.Verify
		}
	}

	if cfg.URL == "" {
		cfg.URL = defaultBaseURL
	}
	if cfg.Key == "" {
		return config{}, errors.New("missing CDS API key; set CDSAPI_KEY or configure ~/.cdsapirc")
	}

	return cfg, nil
}

func readConfigFile(path string) (config, error) {
	f, err := os.Open(path)
	if err != nil {
		return config{}, err
	}
	defer f.Close()

	cfg := config{Verify: true}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		switch key {
		case "url":
			cfg.URL = value
		case "key":
			cfg.Key = value
		case "verify":
			cfg.Verify = value != "0" && !strings.EqualFold(value, "false")
		}
	}
	if err := scanner.Err(); err != nil {
		return config{}, err
	}
	return cfg, nil
}
