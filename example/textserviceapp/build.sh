#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
example=$root/example/textserviceapp
build=$example/build
generated=$example/generated

export GOWORK=off CGO_ENABLED=0
rm -rf "$build" "$generated"
mkdir -p "$build" "$generated"

swiftc -emit-library -emit-module -emit-module-interface-path "$build/textserviceui.swiftinterface" \
  -target arm64-apple-macos26.0 -enable-library-evolution -module-name textserviceui -swift-version 5 -Onone \
  -o "$build/libtextserviceui.dylib" "$example/TextServiceApp.swift"

swiftc -emit-library -emit-module -emit-module-interface-path "$build/localtextservice.swiftinterface" \
  -target arm64-apple-macos26.0 -enable-library-evolution -module-name localtextservice -swift-version 5 -Onone \
  -o "$build/liblocaltextservice.dylib" "$root/example/localtextservice/service.swift"

go run "$root/cmd/swiftgo" gen -macos 26.0 \
  -swiftflags "-I,$build,-L,$build,-ltextserviceui" \
  -swiftenv "DYLD_LIBRARY_PATH=$build" \
  -voidfuncs installInput,installMode,installResult,installRequest,installClose,installNull,clearInput,clearMode,clearResult,clearRequest,clearClose,writeInput,writeMode,showServiceApp,runServiceApp,closeServiceApp,triggerServiceApp,triggerServiceAppAlternate,scheduleServiceAppRefresh,scheduleCloseServiceApp,setCallbackRetirementEnabled,repairRetiredServiceCallbacks,dropRetiredServiceApp \
  "$build/textserviceui.swiftinterface" textserviceui "$build/libtextserviceui.dylib" \
  -o "$generated/textserviceui"

go run "$root/cmd/swiftgo" gen -macos 26.0 \
  -swiftflags "-I,$build,-L,$build,-llocaltextservice" \
  -swiftenv "DYLD_LIBRARY_PATH=$build" \
  -async serviceBegin,serviceReady,serviceResume \
  -nonfinal-throws 'localtextservice.LocalTextService.configure:=Swift.Int#false->Swift.Int' \
  "$build/localtextservice.swiftinterface" localtextservice "$build/liblocaltextservice.dylib" \
  -o "$generated/localtextservice"
