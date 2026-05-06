# go-cds SDK and CLI usage

## CLI pattern

Install:

```bash
go install github.com/skyviewor/go-cds/cmd/go-cds@latest
```

Run:

```bash
go-cds -config ./example.download.toml
go-cds -config ./example.download.json
```

Install bundled skill:

```bash
go-cds install-skill codex --mode global
go-cds install-skill claudecode --mode global
```

## SDK pattern

Install:

```bash
go get github.com/skyviewor/go-cds
```

Import:

```go
import cds "github.com/skyviewor/go-cds"
```

Create a client:

```go
client, err := cds.NewClient()
```

Submit a request:

```go
result, err := client.Retrieve(ctx, "reanalysis-era5-pressure-levels", map[string]any{
    "variable":        []string{"temperature"},
    "pressure_level":  []string{"1000"},
    "product_type":    []string{"reanalysis"},
    "year":            []string{"2017"},
    "month":           []string{"12"},
    "day":             []string{"01", "02"},
    "time":            []string{"12:00"},
    "data_format":     "grib",
    "download_format": "unarchived",
})
```

Download:

```go
_, err = result.Download(ctx, "download.grib")
```

## Config-driven execution from code

```go
job, err := cds.LoadJobConfig("example.download.toml")
if err != nil {
    return err
}

_, err = cds.RunJob(ctx, job)
```

## Choose the right interface

Prefer CLI plus config when:

- the user wants a reproducible batch job
- the user does not need to embed downloads inside another Go service
- the user wants easy JSON handoff from another system

Prefer SDK when:

- request generation is dynamic
- the caller needs in-process control of timeouts, retries, and post-processing
- the user wants to integrate CDS downloads into a larger Go workflow
