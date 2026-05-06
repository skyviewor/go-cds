# go-cds

Unofficial Go client for the Copernicus Climate Data Store API, modeled after the Python `cdsapi` client.

## Features

- Reads config from `CDSAPI_URL`, `CDSAPI_KEY`, or `~/.cdsapirc`
- Uses the same basic request flow as `cdsapi.retrieve(...)`
- Polls queued and running tasks until completion
- Supports resumable downloads for interrupted transfers
- Exposes task update, delete, status, remote, service, and workflow helpers
- Supports TOML or JSON driven download jobs and a ready-to-run CLI

## Install

```bash
go get go-cds
```

## Configure

Create `~/.cdsapirc`:

```text
url: https://cds.climate.copernicus.eu/api
key: <PERSONAL-ACCESS-TOKEN>
```

Or set:

```bash
export CDSAPI_URL=https://cds.climate.copernicus.eu/api
export CDSAPI_KEY=<PERSONAL-ACCESS-TOKEN>
```

The client also accepts the older `UID:APIKEY` format and will automatically choose the right authentication mode.

## Usage

```go
package main

import (
	"context"
	"log"

	cds "go-cds"
)

func main() {
	client, err := cds.NewClient()
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.Retrieve(context.Background(), "reanalysis-era5-pressure-levels", map[string]any{
		"variable":       "temperature",
		"pressure_level": "1000",
		"product_type":   "reanalysis",
		"date":           "2017-12-01/2017-12-31",
		"time":           "12:00",
		"format":         "grib",
	})
	if err != nil {
		log.Fatal(err)
	}

	if _, err := result.Download(context.Background(), "download.grib"); err != nil {
		log.Fatal(err)
	}
}
```

## Config File + CLI

You can also run downloads without writing Go code.

Example config: [example.download.toml](/Users/clarmylee/github/cdsapis/go-cds/example.download.toml)
JSON example: [example.download.json](/Users/clarmylee/github/cdsapis/go-cds/example.download.json)

```toml
dataset = "reanalysis-era5-pressure-levels"
target = "download.grib"

[client]
timeout_seconds = 60
retry_max = 10
sleep_max_seconds = 30

[request]
variable = "temperature"
pressure_level = "1000"
product_type = "reanalysis"
date = "2017-12-01/2017-12-31"
time = "12:00"
format = "grib"
```

Run it with:

```bash
go run ./cmd/go-cds -config ./example.download.toml
```

Or with JSON:

```bash
go run ./cmd/go-cds -config ./example.download.json
```

You can also build a binary:

```bash
go build -o go-cds ./cmd/go-cds
./go-cds -config ./example.download.toml
```

Or use `make`:

```bash
make build
./bin/go-cds -config ./example.download.toml
```

Common targets:

```bash
make test
make fmt
make run CONFIG=./example.download.json
make install
```

## Resume Demo

To see resumable download behavior locally without hitting CDS, run:

```bash
make demo-resume
```

This starts a local mock HTTP server that:
- sends only the first 10 bytes on the first download attempt
- closes the connection intentionally
- expects the client to retry with `Range: bytes=10-`

If resume is working, the logs will include a line like `resuming download at byte 10`.

Library-side, you can load and execute the same config directly:

```go
job, err := cds.LoadJobConfig("example.download.toml")
if err != nil {
	log.Fatal(err)
}

_, err = cds.RunJob(context.Background(), job)
if err != nil {
	log.Fatal(err)
}
```

## Notes

- This version supports both CDS Personal Access Tokens and the older `UID:APIKEY` format.
- The module path is initialized as `go-cds` for local development and can be updated before publishing.
