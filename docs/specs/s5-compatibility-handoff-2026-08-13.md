# S5 compatibility handoff

## Current selection

[PROVED] The only runtime measured in this checkout is macOS 26.6.1 arm64:

```text
sw_vers: macOS 26.6.1, build 25G76
runtime.GOOS/GOARCH: darwin/arm64
```

[INFERRED] The v1 support set is explicitly limited to `{macOS 26.6.1,
arm64}` for this completion checkpoint. No compatibility promise is made for
other macOS versions, arm64e, Intel, or Linux.

[PROVED] No second macOS runtime or configured external runner is available in
the current workspace, and no physical operator session was available to
perform the visible Add/Reset/Quit checklist. Automated tests are not physical
session evidence.

## Exact runner gate

An external operator or runner must execute the following from a clean checkout
on the selected macOS 26.6.1 arm64 machine:

```sh
sw_vers
uname -m
go build ./...
CGO_ENABLED=0 go build ./...
go test -count=1 ./...
go test -count=1 -tags swiftuioracle ./swiftui/
go test -count=1 -tags swiftuioracle ./example/swiftuicounter
go vet ./swiftui/
```

[INFERRED] The result schema is one record containing host identity, command
exit status/output, and the S3 execution artifact with exactly 23 operation
records. Every operation must have `oracle_pass=true` and
`mutation_pass=true`. The counter record must separately identify physical
Add, Reset, Add-after-Reset, Quit, and final teardown observations; do not
replace those fields with automated test names.

## External action and status

[INFERRED] The single external action needed to unblock S5 is: provide a
macOS 26.6.1 arm64 runner or physical operator, execute the commands and
visible checklist above, and return the result record. A second selected
macOS version may be added only when its runner is supplied; no local code can
manufacture that matrix.

[PROVED] S5 is therefore `BLOCKED` on external runner/physical-session
evidence, not on a code failure. No focus or activation behavior was changed
to work around the missing evidence.
