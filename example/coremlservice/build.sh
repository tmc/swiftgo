#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
example=$root/example/coremlservice
build=$example/build
generated=$example/generated

export GOWORK=off CGO_ENABLED=0
rm -rf "$build" "$generated"
mkdir -p "$build" "$generated"

echo "==> 1. Compiling CoreMLLinearService Swift library..."
swiftc \
	-emit-library \
	-emit-module \
	-enable-library-evolution \
	-language-mode 5 \
	-target arm64-apple-macosx26.0 \
	-module-name coremlservice \
	-emit-module-path "$build/coremlservice.swiftmodule" \
	-emit-module-interface \
	-emit-module-interface-path "$build/coremlservice.swiftinterface" \
	-o "$build/libcoremlservice.dylib" \
	"$example/service.swift"

echo "==> 2. Compiling CoreML linear model asset..."
xcrun coremlcompiler compile "$root/swiftgen/testdata/f0/f0-linear.mlmodel" "$build"

echo "==> 3. Running independent Swift development oracle..."
swift "$root/internal/fixture/f0_coremml_oracle.swift" "$build/f0-linear.mlmodelc"

echo "==> 4. Generating Go bindings with swiftgo gen..."
go run "$root/cmd/swiftgo" gen \
	-macos 26.0 \
	-swiftflags "-I,$build,-L,$build,-lcoremlservice" \
	"$build/coremlservice.swiftinterface" \
	coremlservice \
	"$build/libcoremlservice.dylib" \
	-o "$generated/coremlservice"

echo "==> 5. Running Go test suite..."
go test -v -tags coremlservice "$example/..."

echo "==> 6. Running CLI consumer (green arm)..."
go run -tags coremlservice "$example/cmd/coremlservice" "$build/f0-linear.mlmodelc"

echo "==> 7. Running CLI consumer (full-work no-op arm)..."
COREML_ARM=noop go run -tags coremlservice "$example/cmd/coremlservice" "$build/f0-linear.mlmodelc"

echo "==> All builds, verifications, and tests completed successfully."
