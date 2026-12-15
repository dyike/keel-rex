#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
CGO_ENABLED=0 go tool keel build -target darwin -o dist

app="dist/$(plutil -extract name raw keel.json).app"
exe=$(plutil -extract CFBundleExecutable raw "$app/Contents/Info.plist")
go version -m "$app/Contents/MacOS/$exe" | grep -F 'CGO_ENABLED=0'
codesign --verify --deep --strict "$app"
