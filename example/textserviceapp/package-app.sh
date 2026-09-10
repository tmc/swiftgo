#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
example=$root/example/textserviceapp
app=$example/build/TextServiceApp.app

GOWORK=off CGO_ENABLED=0 "$example/build.sh"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
GOWORK=off CGO_ENABLED=0 go build -tags=textserviceapp -o "$app/Contents/MacOS/textserviceapp" "$example"
cp "$example/build/libtextserviceui.dylib" "$app/Contents/Resources/"
cp "$example/build/liblocaltextservice.dylib" "$app/Contents/Resources/"
cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>textserviceapp</string>
<key>CFBundleIdentifier</key><string>org.swiftgo.textserviceapp</string>
<key>CFBundleName</key><string>SwiftGo Text Service</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>
PLIST
printf '%s\n' "$app"
