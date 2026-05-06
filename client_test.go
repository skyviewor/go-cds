package cds

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestResolveConfigFromRC(t *testing.T) {
	dir := t.TempDir()
	rc := filepath.Join(dir, ".cdsapirc")
	err := os.WriteFile(rc, []byte("url: https://example.com/api\nkey: uid:secret\nverify: 0\n"), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(envRC, rc)
	t.Setenv(envURL, "")
	t.Setenv(envKey, "")

	cfg, err := resolveConfig("", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "https://example.com/api" {
		t.Fatalf("unexpected url: %s", cfg.URL)
	}
	if cfg.Key != "uid:secret" {
		t.Fatalf("unexpected key: %s", cfg.Key)
	}
	if cfg.Verify {
		t.Fatal("expected verify=false")
	}

	client, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if client.verifyTLS {
		t.Fatal("expected client verifyTLS=false from rc file")
	}
}

func TestRetrievePollsUntilCompleteAndDownloads(t *testing.T) {
	var taskReads atomic.Int32
	payload := []byte("hello climate")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth == "" {
			t.Fatal("missing authorization header")
		} else if want := "Basic " + base64.StdEncoding.EncodeToString([]byte("uid:secret")); auth != want {
			t.Fatalf("unexpected authorization header: %s", auth)
		}

		switch {
		case r.URL.Path == "/api/status.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"info":["welcome"]}`))
		case r.URL.Path == "/api/resources/reanalysis-era5-single-levels" && r.Method == http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"request_id":"abc","state":"queued"}`))
		case r.URL.Path == "/api/tasks/abc":
			n := taskReads.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				_, _ = w.Write([]byte(`{"request_id":"abc","state":"running"}`))
				return
			}
			_, _ = w.Write([]byte(`{"request_id":"abc","state":"completed","location":"/download/file.grib","content_length":"13","content_type":"application/octet-stream"}`))
		case r.URL.Path == "/download/file.grib":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", "13")
			_, _ = w.Write(payload)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewClient(
		WithBaseURL(server.URL+"/api"),
		WithAPIKey("uid:secret"),
		WithSleepMax(time.Millisecond),
		WithTimeout(5*time.Second),
	)
	if err != nil {
		t.Fatal(err)
	}

	result, err := client.Retrieve(context.Background(), "reanalysis-era5-single-levels", map[string]any{"variable": "2t"})
	if err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "test.grib")
	if _, err := result.Download(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("unexpected download payload: %q", string(got))
	}
}

func TestRetrieveWithModernTokenAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("PRIVATE-TOKEN"); auth != "token-123" {
			t.Fatalf("unexpected private-token header: %q", auth)
		}

		switch {
		case r.URL.Path == "/api/status.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/api/retrieve/v1/processes/dataset/execution" && r.Method == http.MethodPost:
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			inputs := payload["inputs"].(map[string]any)
			if _, ok := inputs["date"]; ok {
				t.Fatal("legacy date field should have been converted")
			}
			if got := inputs["data_format"]; got != "grib" {
				t.Fatalf("unexpected data_format: %#v", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"accepted","links":[{"rel":"monitor","href":"/api/retrieve/v1/jobs/abc"}]}`))
		case r.URL.Path == "/api/retrieve/v1/jobs/abc" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"successful","links":[{"rel":"results","href":"/api/retrieve/v1/jobs/abc/results"}]}`))
		case r.URL.Path == "/api/retrieve/v1/jobs/abc/results" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"asset":{"value":{"href":"/download/file.grib","type":"application/octet-stream","file:size":5}}}`))
		case r.URL.Path == "/download/file.grib":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", "5")
			_, _ = w.Write([]byte("hello"))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewClient(
		WithBaseURL(server.URL+"/api"),
		WithAPIKey("token-123"),
		WithSleepMax(time.Millisecond),
		WithTimeout(5*time.Second),
	)
	if err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "token.grib")
	_, err = client.Retrieve(context.Background(), "dataset", map[string]any{
		"variable": "2t",
		"date":     "2017-12-01/2017-12-03",
		"format":   "grib",
	}, target)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("unexpected download payload: %q", string(got))
	}
}

func TestRetrieveReturnsFailedTaskError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case "/api/resources/dataset":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"request_id":"abc","state":"failed","error":{"message":"bad request","reason":"invalid parameter","context":{"traceback":"line1\n\nline2"}}}`))
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewClient(
		WithBaseURL(server.URL+"/api"),
		WithAPIKey("uid:secret"),
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Retrieve(context.Background(), "dataset", map[string]any{"x": 1})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "bad request") || !strings.Contains(err.Error(), "invalid parameter") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDownloadSupportsResume(t *testing.T) {
	payload := []byte("abcdefghij")
	var rangeSeen atomic.Bool
	var first atomic.Bool
	first.Store(true)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file":
			w.Header().Set("Content-Type", "application/octet-stream")
			if first.Load() {
				first.Store(false)
				w.Header().Set("Content-Length", "10")
				_, _ = w.Write(payload[:4])
				return
			}
			if r.Header.Get("Range") != "bytes=4-" {
				t.Fatalf("expected resume range header, got %q", r.Header.Get("Range"))
			}
			rangeSeen.Store(true)
			w.Header().Set("Content-Length", "6")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[4:])
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewClient(
		WithBaseURL(server.URL+"/api"),
		WithAPIKey("uid:secret"),
		WithRetryMax(3),
		WithSleepMax(time.Millisecond),
	)
	if err != nil {
		t.Fatal(err)
	}

	result := &Result{
		client: client,
		reply: taskReply{
			Location:      server.URL + "/file",
			ContentType:   "application/octet-stream",
			ContentLength: json.Number("10"),
		},
	}

	target := filepath.Join(t.TempDir(), "resume.bin")
	if _, err := result.Download(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	if !rangeSeen.Load() {
		t.Fatal("expected resumed request")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("unexpected file content: %q", string(got))
	}
}

func TestLoadJobConfigAndRunJob(t *testing.T) {
	payload := []byte("hello climate")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/status.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/api/resources/dataset" && r.Method == http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"request_id":"abc","state":"completed","location":"/download/file.grib","content_length":"13","content_type":"application/octet-stream"}`))
		case r.URL.Path == "/download/file.grib":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", "13")
			_, _ = w.Write(payload)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	target := filepath.Join(t.TempDir(), "job.grib")
	configPath := filepath.Join(t.TempDir(), "job.toml")
	err := os.WriteFile(configPath, []byte(`
dataset = "dataset"
target = "`+target+`"

[client]
url = "`+server.URL+`/api"
key = "uid:secret"
retry_max = 2
sleep_max_seconds = 1

[request]
variable = "2t"
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	job, err := LoadJobConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if job.Dataset != "dataset" {
		t.Fatalf("unexpected dataset: %s", job.Dataset)
	}

	result, err := RunJob(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if result.Location() != server.URL+"/download/file.grib" {
		t.Fatalf("unexpected location: %s", result.Location())
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("unexpected file content: %q", string(got))
	}
}

func TestLoadJSONJobConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "job.json")
	err := os.WriteFile(configPath, []byte(`{
  "dataset": "dataset",
  "target": "out.grib",
  "client": {
    "url": "https://example.com/api",
    "key": "uid:secret",
    "retry_max": 3,
    "wait_until_complete": true
  },
  "request": {
    "variable": "2t",
    "year": [2020, 2021],
    "format": "grib"
  }
}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	job, err := LoadJobConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if job.Dataset != "dataset" {
		t.Fatalf("unexpected dataset: %s", job.Dataset)
	}
	if job.Target != "out.grib" {
		t.Fatalf("unexpected target: %s", job.Target)
	}
	if job.Client.URL != "https://example.com/api" {
		t.Fatalf("unexpected client url: %s", job.Client.URL)
	}
	years, ok := job.Request["year"].([]any)
	if !ok || len(years) != 2 {
		t.Fatalf("unexpected year request payload: %#v", job.Request["year"])
	}
}
