#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
export GOWORK=off CGO_ENABLED=0

example=example/textserviceapp
"$example/build.sh"

# Run the Go semantic parent control with -count=1
go test -tags=textserviceapp -count=1 -v "./$example" -run '^TestTextServiceAppSemanticControl$'
