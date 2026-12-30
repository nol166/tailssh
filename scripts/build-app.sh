#!/bin/bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

APP_DIR="dist/TSNetSSH.app"
CONTENTS_DIR="$APP_DIR/Contents"
MACOS_DIR="$CONTENTS_DIR/MacOS"
mkdir -p "$MACOS_DIR"

PATH="/opt/homebrew/bin:$PATH" go build -o "$MACOS_DIR/tsnet-ssh-forward" .
/usr/bin/swiftc -parse-as-library -O -o "$MACOS_DIR/TSNetSSH" macos/TSNetSSHApp.swift
cp macos/Info.plist "$CONTENTS_DIR/Info.plist"
codesign --force --deep --sign - "$APP_DIR"

printf '%s\n' "$APP_DIR"
