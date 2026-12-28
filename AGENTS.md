# Project Rules — Portfolio Rebalancer (Go)

- Use Go (version in `go.mod`) and `github.com/shopspring/decimal` only (no other external dependencies).
- Write all code, doc comments, commits, and docs in English.
- Financial math: NEVER use `float32` or `float64` in production or test code. Use `decimal.Decimal` exclusively (parse inputs from strings or ints).
- Keep it minimal and idiomatic: one cohesive `portfolio.go`, short flat structs, no config objects, no redundant wrapper types, no excessive sentinel errors, no unused fields or dead code.
- `Portfolio.Rebalance()` and `Stock.CurrentPrice(price)` must be pure (no mutation of slices, structs, or prices).
- Verify every change with `go vet ./...`, zero `\bfloat(32|64)\b` matches in `*.go`, and `go test -v -race ./...` (if cgo/C compiler is unavailable, fall back to `go test -v ./...` and report the exact `-race` output).