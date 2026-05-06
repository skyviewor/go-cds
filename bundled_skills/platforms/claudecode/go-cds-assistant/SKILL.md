---
name: go-cds-assistant
description: Use when the user wants to use or modify the go-cds project, install or run the go-cds CLI, create TOML or JSON download configs for Copernicus Climate Data Store requests, debug CDS request failures, or validate resumable download behavior.
---

# go-cds Skill Overview

Use this guidance when helping with `go-cds`, especially for:

- the `go-cds` CLI
- the `github.com/skyviewor/go-cds` Go package
- TOML and JSON config files
- CDS request debugging
- resumable download validation

## What Claude Should Do

- Prefer config-driven CLI usage when the user does not need custom Go code.
- Prefer the module path `github.com/skyviewor/go-cds` in Go examples.
- Prefer modern CDS-native request fields in new examples.
- Use the local references before guessing CDS request details.
- When the user reports resume issues, clarify whether they mean same-process retry or restart-and-resume behavior.

## Supporting Files

- `references/quickstart.md`
- `references/config-schema.md`
- `references/sdk-and-cli.md`
- `references/request-strategies.md`
- `references/reliability-and-resume.md`
- `references/debugging.md`
- `examples/example.download.toml`
- `examples/example.download.json`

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

## Expectations

- Prefer smaller, queue-friendly requests over oversized single submissions.
- Prefer modern CDS-native request fields in new examples.
- Distinguish same-process file-transfer resume from restart-and-resume of an earlier CDS job.
- When users ask for production advice, include chunking strategy and output-format tradeoffs instead of only code snippets.
