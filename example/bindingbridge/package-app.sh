#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
example=$root/example/bindingbridge
build=$example/build
app=$build/BindingBridge.app

GOWORK=off CGO_ENABLED=0 "$example/build.sh"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
GOWORK=off CGO_ENABLED=0 go build -tags=bindingbridgeexample -o "$app/Contents/MacOS/bindingbridge" "$example"
cp "$build/libbindingbridge.dylib" "$app/Contents/Resources/libbindingbridge.dylib"
cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>bindingbridge</string>
<key>CFBundleIdentifier</key><string>org.swiftgo.bindingbridge</string>
<key>CFBundleName</key><string>SwiftGo Binding Bridge</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>
PLIST
printf '%s\n' "$app"
