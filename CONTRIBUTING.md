# Contributing to noah

Thanks for helping. noah is maintained by one person, so small, focused changes get reviewed fastest.

## Before you start

- For anything beyond a small fix, open an issue first so we can agree on the approach.
- Security problems: do not open a public issue. See [SECURITY.md](SECURITY.md).

## Making a change

1. Fork the repository and create a branch.
2. Make the change and add or update tests next to the code.
3. Run the full check: `gofmt -l .`, `go vet ./...` and `go test ./...`. Windows build check: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/noah`.
4. Open a pull request that says what changes and why. CI must be green before it is merged.

## What a change must respect

The rules that must not break are in [CLAUDE.md](CLAUDE.md). Read them first: they cover size limits, the public tool surface, and the no-network, no-telemetry, no-cgo policy.

## Style

Standard `gofmt`, small packages, errors wrapped with `%w`, tests next to the code. Comments explain why, not what. User-facing text is plain English; Spanish lives in `README.es.md`.

## Licence

By contributing you agree your work is released under the Apache-2.0 licence of this repository.
