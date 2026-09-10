#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
example=$root/example/coremlservice
build=$example/build
generated=$example/generated

export GOWORK=off CGO_ENABLED=0
rm -rf "$build" "$generated"
mkdir -p "$build" "$generated"

echo "==> Compiling CoreMLLinearService Swift library..."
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

echo "==> Compiling CoreML linear model asset..."
xcrun coremlcompiler compile "$root/swiftgen/testdata/f0/f0-linear.mlmodel" "$build"

echo "==> Generating Go bindings with swiftgo gen..."
go run "$root/cmd/swiftgo" gen \
	-macos 26.0 \
	-swiftflags "-I,$build,-L,$build,-lcoremlservice" \
	"$build/coremlservice.swiftinterface" \
	coremlservice \
	"$build/libcoremlservice.dylib" \
	-o "$generated/coremlservice"

echo "==> Running tests..."
go test -v -tags coremlservice "$example/..."

echo "==> Running CLI consumer..."
go run -tags coremlservice "$example/cmd/coremlservice" "$build/f0-linear.mlmodelc"

echo "==> Done."
