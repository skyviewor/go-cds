# go-cds request strategies

This file describes how to shape CDS requests so they are more likely to succeed and less likely to create queue delays or size-limit failures.

## Core strategy

Default to smaller, composable requests instead of one very large request.

Good first split dimensions are:

- time: year, month, day
- variable
- pressure level
- area
- format

## Practical chunking advice

For hourly ERA5-like data, a good default is:

- one month per request for moderate selections
- one day per request when requests are still too large or queue delays are severe
- one variable per request when requesting netCDF and hitting size or conversion issues

For ERA5-Land specifically, tighter selection limits have been reported by ECMWF forum users, and month-by-month chunking is often the safest practical starting point.

## Prefer modern CDS-native shapes

Use:

- `year`
- `month`
- `day`
- `data_format`
- `download_format`

Avoid using legacy `date` in new examples.

## Avoid over-requesting

Before submitting, ask whether every dimension is necessary:

- Do you need all variables?
- Do you need all hours?
- Do you need all pressure levels?
- Do you need global extent, or can you reduce `area`?
- Do you need netCDF immediately, or can you download GRIB first?

Reducing any of these often matters more than optimizing client-side retry settings.

## Format strategy

For large jobs, GRIB is often safer than netCDF.

Why:

- ECMWF guidance notes that large netCDF requests can fail during server-side GRIB-to-netCDF conversion.
- Forum reports in 2025 showed stricter netCDF request limits for some ERA5 workflows.

Recommended approach for large selections:

1. Request GRIB
2. Download successfully
3. Convert locally if netCDF is still needed

## Queue-friendly behavior

Avoid:

- huge multi-year requests
- combining many variables, all days, and all hours in one submission
- retrying the exact same oversized request repeatedly without reducing it

Prefer:

- chunking by month or day
- chunking by variable
- saving each chunk to its own target path
- merging outputs later in your own workflow

## If CDS says the request is too large

Reduce in this order:

1. switch to `data_format = "grib"` if you were using netCDF
2. split by month
3. split by day
4. split by variable
5. reduce area
6. reduce pressure levels or hours

## If identical retries seem to return the same broken result

ECMWF documentation notes that CDS may cache identical requests for a short period.

If an earlier identical request returned incomplete data, options include:

- wait for cache expiry
- submit a slightly modified request
- split the request into smaller parts instead of retrying the exact same one

## General recommendation for AI agents

When a user asks for a large production download, do not give only a single giant request example.

Also explain:

- what to split on
- why the split is safer
- what output format is more reliable
- how to name chunk files
- how to recombine results afterward
