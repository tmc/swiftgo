# S3 operation execution gate

[PROVED] The opt-in `TestGeneratedSupportedExecution` gate runs the 46 named
tests from the checked-in operation manifest as one tagged child command,
parses `go test -json` pass events, and writes a machine-readable report. It
is opt-in so ordinary untagged package tests do not rerun the full AppKit
inventory.

Command used:

```sh
SWIFTUI_EXECUTION_MANIFEST=1 \
SWIFTUI_EXECUTION_MANIFEST_OUT="$HOME/tmp/swiftgo-s3-execution-20260813.json" \
go test -count=1 ./swiftui -run '^TestGeneratedSupportedExecution$' -v
```

Decisive readback from
`~/tmp/swiftgo-s3-execution-20260813.json`: [PROVED]

```text
operations: 23
oracle_pass: 23
mutation_pass: 23
go: go1.25.0
os/arch: darwin/arm64
```

[PROVED] Every operation record contains its name, oracle test, mutation test,
and both true pass flags. The report preserves the manifest order and can be
checked with:

```sh
jq '{count:(.operations|length),
     oracle_pass:(.operations|map(select(.oracle_pass))|length),
     mutation_pass:(.operations|map(select(.mutation_pass))|length)}' \
  "$HOME/tmp/swiftgo-s3-execution-20260813.json"
```

[INFERRED] S3 is complete for the current 23-operation inventory. This gate
does not select a broader macOS compatibility set; that remains S5.
