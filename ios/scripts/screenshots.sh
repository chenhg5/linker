#!/bin/bash
# Renders every screen of the iOS app from fixture data and writes PNGs
# (ios/Screenshots, light and dark, 393 x 852 pt): `make ios-screenshots`.
# Needs a Mac with Xcode, XcodeGen and ios/Frameworks/Linkerkit.xcframework
# (`make ios-framework`). No UI automation: a hosted unit test draws each
# screen. OUT sets the folder (default ios/build/screenshots).
set -euo pipefail
cd "$(dirname "$0")/.."
OUT="${OUT:-$PWD/build/screenshots}"
rm -rf "$OUT"
mkdir -p "$OUT"
[ -d Linker.xcodeproj ] || xcodegen generate
# An iPhone 16 simulator if there is one, else the first available iPhone.
DEVICE=$(xcrun simctl list devices available -j | python3 -c '
import json, sys
devs = [d for r, ds in json.load(sys.stdin)["devices"].items() if "iOS" in r for d in ds if d["name"].startswith("iPhone")]
pick = next((d for d in devs if d["name"] == "iPhone 16"), None) or next((d for d in devs if "Pro" not in d["name"] and "Plus" not in d["name"]), None) or devs[0]
print(pick["udid"])')
echo "simulator: $DEVICE"
xcodebuild -project Linker.xcodeproj -scheme Linker -configuration Debug \
	-destination "id=$DEVICE" -derivedDataPath build CODE_SIGNING_ALLOWED=NO \
	TEST_RUNNER_SCREENSHOTS_DIR="$OUT" test
ls "$OUT"
