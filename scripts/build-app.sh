#!/bin/bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

APP_DIR="dist/TailSSH.app"
CONTENTS_DIR="$APP_DIR/Contents"
MACOS_DIR="$CONTENTS_DIR/MacOS"
RESOURCES_DIR="$CONTENTS_DIR/Resources"
mkdir -p "$MACOS_DIR" "$RESOURCES_DIR"

ICONSET_PARENT="$(mktemp -d "${TMPDIR:-/tmp}/tailssh-iconset.XXXXXX")"
ICONSET="$ICONSET_PARENT/AppIcon.iconset"
mkdir -p "$ICONSET"
trap 'rm -rf "$ICONSET_PARENT"' EXIT

sips -z 16 16 macos/AppIcon.png --out "$ICONSET/icon_16x16.png"
sips -z 32 32 macos/AppIcon.png --out "$ICONSET/icon_16x16@2x.png"
sips -z 32 32 macos/AppIcon.png --out "$ICONSET/icon_32x32.png"
sips -z 64 64 macos/AppIcon.png --out "$ICONSET/icon_32x32@2x.png"
sips -z 128 128 macos/AppIcon.png --out "$ICONSET/icon_128x128.png"
sips -z 256 256 macos/AppIcon.png --out "$ICONSET/icon_128x128@2x.png"
sips -z 256 256 macos/AppIcon.png --out "$ICONSET/icon_256x256.png"
sips -z 512 512 macos/AppIcon.png --out "$ICONSET/icon_256x256@2x.png"
sips -z 512 512 macos/AppIcon.png --out "$ICONSET/icon_512x512.png"
sips -z 1024 1024 macos/AppIcon.png --out "$ICONSET/icon_512x512@2x.png"

iconutil -c icns "$ICONSET" -o "$RESOURCES_DIR/AppIcon.icns"

PATH="/opt/homebrew/bin:$PATH" go build -o "$MACOS_DIR/tailssh-helper" .
/usr/bin/swiftc -parse-as-library -O -o "$MACOS_DIR/TailSSH" macos/TailSSHApp.swift
cp macos/Info.plist "$CONTENTS_DIR/Info.plist"
codesign --force --deep --sign - "$APP_DIR"

printf '%s\n' "$APP_DIR"
