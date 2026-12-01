Fixture modules for the proofs of `soft` (docs/IMPLEMENTATION.md, step 2.4): `scripts/isolated.sh --proxy cmd/soft/testdata/proxy/v1` makes a module proxy on disk from `v1`; `mkproxy cmd/soft/testdata/proxy/v2 "$SOFT_PROXY_DIR"` adds the version of `v2` to it. The folders that are named like versions are module versions; nothing here is built by `go build ./...`, because `testdata` folders are left out.

`requires` is the module `example.com/duo`, whose application `gduo` requires its other program, `duo` (step 20.1): the proof of what a program requires.

`ios` is the module `example.com/hello`, a Glutter application whose `soft.toml` lists `ios`, for the proof on a real iOS Simulator (step 18.7, `scripts/ios-sim-proof.sh`); Glutter and its dependencies come from the Go proxy, checked against the checksum database.
