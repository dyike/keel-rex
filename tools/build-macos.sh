#!/bin/sh
# Keel 0.6.5 hardcodes CGO_ENABLED=1 in its macOS packager.
set -eu
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOOS=darwin
config() { plutil -extract "$1" raw keel.json; }
name=$(config name)
app="dist/$name.app"
contents="$app/Contents"
exe="$contents/MacOS/$name"
mkdir -p "$contents/MacOS" "$contents/Resources"
go build -trimpath -ldflags="-s -w" -o "$exe" "$(config main)"
go version -m "$exe" | grep -F 'CGO_ENABLED=0'

plist="$contents/Info.plist"
plutil -create xml1 "$plist"
field() { plutil -insert "$1" -string "$2" "$plist"; }
field CFBundleDevelopmentRegion zh_CN
field CFBundleDisplayName "$name"
field CFBundleExecutable "$name"
field CFBundleIconFile icon.icns
field CFBundleIdentifier "$(config appid)"
field CFBundleInfoDictionaryVersion 6.0
field CFBundleName "$name"
field CFBundlePackageType APPL
field CFBundleShortVersionString "$(config version)"
field CFBundleVersion "$(config build 2>/dev/null || echo 1)"
field LSApplicationCategoryType public.app-category.productivity
field LSMinimumSystemVersion 14.0
plutil -insert NSHighResolutionCapable -bool true "$plist"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
icons="$tmp/Rex.iconset"
mkdir "$icons"
icon=$(config icon)
for size in 16 32 128 256 512; do
    stem="$icons/icon_${size}x${size}"
    sips -Z "$size" "$icon" --out "$stem.png" >/dev/null
    sips -Z "$((size*2))" "$icon" --out "$stem@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$contents/Resources/icon.icns"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
echo "Built $app"
