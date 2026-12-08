# Files to add by hand

This file could not be written into the folder remotely (protected paths). Create it as-is, review, then delete this note.

## .github/workflows/ci.yml

```yaml
name: ci
on: [push, pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: go vet ./...
      - run: test -z "$(gofmt -l .)"
      - run: go test ./...
      - run: go build ./...
```
