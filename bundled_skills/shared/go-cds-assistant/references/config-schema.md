# go-cds config schema

`go-cds` accepts both TOML and JSON job configs.

## Top-level fields

- `dataset`: CDS dataset or process identifier, for example `reanalysis-era5-pressure-levels`
- `target`: output file path
- `client`: optional client behavior settings
- `request`: CDS request payload

## Client fields

- `url`: override API base URL
- `key`: override API key or token
- `verify_tls`: boolean
- `timeout_seconds`: integer
- `retry_max`: integer
- `sleep_max_seconds`: integer
- `wait_until_complete`: boolean
- `delete_on_finalize`: boolean
- `progress`: boolean
- `full_stack`: boolean

## Request fields

Prefer modern CDS-native fields:

- `variable`
- `pressure_level`
- `product_type`
- `year`
- `month`
- `day`
- `time`
- `area`
- `data_format`
- `download_format`

Selection fields are often best expressed as arrays even when they contain one value.

Examples:

```toml
variable = ["temperature"]
pressure_level = ["1000"]
time = ["00:00", "06:00", "12:00", "18:00"]
data_format = "grib"
download_format = "unarchived"
```

## Legacy compatibility

This project still accepts some old `cdsapi`-style fields:

- `date`
- `format`

They are converted internally when possible:

- `format` -> `data_format`
- `date` -> `year` / `month` / `day`

However, new configs should not use legacy fields by default.

## Date conversion caveat

Automatic `date` conversion is safe for common ranges such as one contiguous month.

If a legacy date selection expands to a shape that cannot be represented exactly as the modern `year` / `month` / `day` cartesian form, `go-cds` should fail clearly rather than silently broadening the request.

For complex calendars, write `year`, `month`, and `day` explicitly.
