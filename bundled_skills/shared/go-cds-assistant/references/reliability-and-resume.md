# go-cds reliability and resume

## What resume means here

`go-cds` currently supports resumable file transfer during download.

This means:

- a result URL has already been obtained
- part of the output file has already been written locally
- the download is interrupted
- the client retries the same file URL with a `Range` header

## What it does not mean

This is not the same as restoring an earlier remote CDS job after the process exits.

If the CLI is rerun normally, it usually submits a new request unless a future explicit restore mode is added.

## When resume is triggered

Inside `Result.Download(...)`, resume is used when:

- the local file exists with partial contents
- the same download is retried
- the server supports ranged retrieval

Typical log sequence:

- `download incomplete`
- `resuming download at byte ...`

## Testing resume locally

Use:

```bash
make demo-resume
```

The local demo:

- starts a mock HTTP server
- intentionally breaks the first GET response
- expects the second request to include `Range`
- verifies final file content

Success indicators:

- `download incomplete`
- `resuming download at byte 10`
- `content_match=true`

## Production reliability advice

- Keep target filenames deterministic for chunked jobs
- Save one file per chunk
- Prefer smaller requests to reduce rework after failures
- Use GRIB for very large jobs when netCDF conversion is fragile
- Do not assume rerunning the same CLI command resumes the same remote CDS job

## AI guidance

If the user says “断点续传”, clarify whether they mean:

1. continue an interrupted file transfer
2. restart the process and continue the previous remote job

The first is supported now.
The second is not a guaranteed feature in the current implementation.
