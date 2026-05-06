# go-cds quickstart

## Library

```bash
go get github.com/skyviewor/go-cds
```

Import:

```go
import cds "github.com/skyviewor/go-cds"
```

## CLI

Install:

```bash
go install github.com/skyviewor/go-cds/cmd/go-cds@latest
```

Run with config:

```bash
go-cds -config ./example.download.toml
go-cds -config ./example.download.json
```

## Recommended request fields

Prefer:

- `variable = ["temperature"]`
- `pressure_level = ["1000"]`
- `product_type = ["reanalysis"]`
- `year = ["2017"]`
- `month = ["12"]`
- `day = ["01", ...]`
- `time = ["12:00"]`
- `data_format = "grib"`
- `download_format = "unarchived"`

## Quick decision guide

- Need a reproducible batch download without code: use CLI plus TOML or JSON
- Need dynamic request generation inside an app: use the Go SDK
- Need the safest path for a large request: prefer GRIB plus smaller time chunks
- Need to test resume behavior locally: run `make demo-resume`
