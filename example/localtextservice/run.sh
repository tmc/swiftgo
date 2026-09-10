#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
export GOWORK=off CGO_ENABLED=0

build=example/localtextservice/.build
generated=example/localtextservice/generated
rm -rf "$build" "$generated"
mkdir -p "$build"

swiftc \
	-emit-library \
	-emit-module \
	-enable-library-evolution \
	-language-mode 5 \
	-target arm64-apple-macosx26.0 \
	-module-name localtextservice \
	-emit-module-path "$build/localtextservice.swiftmodule" \
	-emit-module-interface \
	-emit-module-interface-path "$build/localtextservice.swiftinterface" \
	-o "$build/liblocaltextservice.dylib" \
	example/localtextservice/service.swift

go run ./cmd/swiftgo gen \
	-macos 26.0 \
	-swiftflags "-I,$root/$build,-L,$root/$build,-llocaltextservice" \
	-swiftenv "DYLD_LIBRARY_PATH=$root/$build" \
	-async serviceBegin,serviceReady,serviceResume \
	-nonfinal-throws 'localtextservice.LocalTextService.configure:=Swift.Int#false->Swift.Int' \
	"$build/localtextservice.swiftinterface" localtextservice "$build/liblocaltextservice.dylib" \
	-o "$generated"

go run -tags servicegenerated ./example/localtextservice/cmd/localtextservice
