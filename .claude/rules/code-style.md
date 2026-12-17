---
description: Formatting, lint, comments language
paths:
  - "**/*.go"
---

# Code style (Go)

1. **`gofmt`** / **`go fmt`** - format before committing when you touch files.
2. **`make lint`** runs **`golangci-lint`** on the untagged, non-UI and full builds.
   Include new optional tags in the relevant tag sets in **`Makefile`**.
   - **`make lint-ui`** runs just the full pass (needs Node to build the embedded SPA).
   - **`make lint-windows`** repeats every pass for **`GOOS=windows`** and is the only one that
     sees **`internal/desktop`**.
3. **`make lint`** includes **`make fmt-check`** (`gofmt -s -l` over tracked Go files).
   Go files use LF on every platform. For existing Windows clones with CRLF files,
   follow the migration instructions in **CONTRIBUTING.md** under Code style.
4. Comments in code - **English only**.
5. Follow existing patterns in neighboring files (imports grouping, naming, error handling).

## References

@Makefile
