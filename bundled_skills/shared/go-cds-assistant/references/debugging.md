# go-cds debugging

## CDS request failures

- Check whether auth is token-based or old `UID:APIKEY`.
- For token auth, assume the modern CDS retrieve API path is required.
- If a field is rejected, check whether it should be rewritten from legacy `date` to `year` / `month` / `day`.
- Prefer modern fields in new examples even though this project still converts some legacy fields.

## Common failure classes

### 1. Authentication and licensing

- wrong token or wrong key format
- terms or licence not yet accepted for the dataset

Check:

- `~/.cdsapirc`
- `CDSAPI_KEY`
- whether the dataset terms have been accepted in the CDS web UI

### 2. Invalid request fields

If CDS says a parameter is invalid:

- compare against the dataset web form
- use modern CDS-native field names
- avoid guessing field names from older `cdsapi` examples

### 3. Oversized request

If CDS says the request is too large:

- switch from netCDF to GRIB
- split by month or day
- split by variable
- reduce area, hours, or pressure levels

### 4. netCDF conversion failures

ECMWF guidance notes that large requests or certain variable combinations can fail during GRIB-to-netCDF conversion.

Safer workaround:

1. request GRIB
2. download smaller pieces
3. convert locally if needed

### 5. Cache surprises

ECMWF documentation notes that identical requests may be served from cache for a short time.

If a broken or incomplete identical request seems to repeat:

- wait for cache expiry
- slightly change the request
- split the request instead of retrying the exact same payload

### 6. Dataset-specific limits

Do not assume all CDS datasets allow the same granularity.

Some datasets have stricter selection limits than others, especially for large hourly products.

## Resume behavior

`go-cds` currently supports resumable downloads during the file-transfer phase.

This is not the same as restoring a previously submitted CDS job after the process exits.

When validating resumable download behavior, run:

```bash
make demo-resume
```

Success indicators include:

- `download incomplete`
- `resuming download at byte ...`
- `content_match=true`

## When to tell the user to inspect the CDS web form

Recommend using the CDS web form and its “Show API request” output when:

- a field name is unclear
- request validation fails
- dataset-specific limits are uncertain
- the user needs to see the currently accepted modern request shape
