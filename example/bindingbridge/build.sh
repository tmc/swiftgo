#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
example=$root/example/bindingbridge
build=$example/build

rm -rf "$build" "$example/bindingbridge"
mkdir -p "$build"

swiftc -emit-library -emit-module -emit-module-interface-path "$build/bindingbridge.swiftinterface" \
  -target arm64-apple-macos26.0 -enable-library-evolution -module-name bindingbridge -swift-version 5 -Onone \
  -o "$build/libbindingbridge.dylib" "$example/BindingBridge.swift"

GOWORK=off CGO_ENABLED=0 go run "$root/cmd/swiftgo" gen -macos 26.0 \
  -swiftflags "-I,$build,-L,$build,-lbindingbridge" \
  -swiftenv "DYLD_LIBRARY_PATH=$build" \
  -voidfuncs installA,installB,installNull,writeA,writeB,clearA,clearB,showTextField,runTextField,closeTextField,scheduleA,scheduleCloseTextField,holdNextTextFieldActions,releaseHeldTextFieldActions,writeRetiredTextField,dropRetiredTextField,setCallbackRetirementEnabled,repairRetiredTextFieldCallbacks \
  "$build/bindingbridge.swiftinterface" bindingbridge "$build/libbindingbridge.dylib" \
  -o "$example/bindingbridge"
