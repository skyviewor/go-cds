---
name: "go-cds"
description: "Use this skill when a user wants to download Copernicus Climate Data Store datasets with the `go-cds` project, create or edit TOML/JSON download configs, run the `go-cds` CLI, use the Go SDK, debug CDS API request issues, or validate resumable download behavior."
---

# go-cds

Use this skill when working inside the `go-cds` repository or when the user wants to use `go-cds` as either:

- a Go SDK: `github.com/skyviewor/go-cds`
- a CLI: `go-cds -config ./example.download.toml`

## How to load this skill

- Read [references/quickstart.md](references/quickstart.md) first for the main workflows.
- Read [references/config-schema.md](references/config-schema.md) when creating or editing TOML or JSON configs.
- Read [references/sdk-and-cli.md](references/sdk-and-cli.md) when the user needs concrete Go SDK or CLI usage patterns.
- Read [references/request-strategies.md](references/request-strategies.md) when the user wants chunking advice, large-request mitigation, or queue-friendly submission strategies.
- Read [references/reliability-and-resume.md](references/reliability-and-resume.md) when the user asks about retries, resume semantics, or long-running download behavior.
- Read [references/debugging.md](references/debugging.md) when the user reports CDS request, auth, field-validation, cache, or format-conversion failures.

## Rules

- Prefer the CLI plus TOML/JSON config when the user does not need custom Go code.
- Prefer modern CDS request fields in new examples: `year`, `month`, `day`, `data_format`, `download_format`.
- Legacy `date` / `format` fields are still accepted by this project and converted internally when possible, but should not be the default in new examples.
- For token auth, do not assume the old `/resources/...` endpoint is correct; token mode uses the modern CDS retrieve flow.
- When discussing resume behavior, distinguish:
  - automatic retry within one running process
  - cross-process recovery of a previous job
- When suggesting large production downloads, prefer smaller request chunks over one huge request.
- When the user wants netCDF for large selections, consider recommending GRIB download plus local conversion.
- If the user is unsure about allowed parameters, tell them to build the request in the CDS web form and compare with “Show API request”.

## Commands

```bash
make check
make build
make test
make demo-resume
./bin/go-cds -config ./example.download.toml
./bin/go-cds -config ./example.download.json
go-cds install-skill codex --mode global
go-cds install-skill claudecode --mode global
```

## What this package can do

- Submit CDS downloads from Go code
- Submit CDS downloads from TOML or JSON config files
- Handle modern token-based CDS retrieve requests
- Translate some legacy `cdsapi` request shapes into modern CDS-native fields
- Resume interrupted file transfers within a running process
- Install bundled AI guidance for Codex and Claude Code

## What this package does not yet do

- It does not automatically restore a previously submitted CDS job after the process exits.
- It does not guarantee that a repeated CLI invocation will continue the same remote CDS job.
- It does not remove the need to split oversized requests; CDS-side limits still apply.
