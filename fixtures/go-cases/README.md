# Go-only cases

Cases that pin Go's behaviour where it differs from Rust v0.9.1 by decision
(spec R5). They have the same format as `fixtures/cases/` and use the shared
`fixtures/workspaces`.

- Only the Go daiku runs them (the `go` CI job). They fail on the Rust daiku.
- Captured with the Go binary. Read every expectation before keeping it.
- Not in `fixtures/go-passing.txt` or `fixtures/ERROR-PATHS.md`.
- S-0044 moves them into `fixtures/cases` at the switchover.

```sh
go run ./apps/daiku-fixtures check --bin <go daiku> --cases fixtures/go-cases
```
