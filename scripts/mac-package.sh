#!/bin/sh
# Packages the Mac app for a release (macOS only):
#
#   dist/Linker_<version>_macos.dmg            universal (Apple silicon + Intel), drag to Applications
#   dist/Linker_<version>_macos_universal.zip  the same app, zipped
#   dist/Linker_<version>_macos_arm64.zip      Apple silicon only
#   dist/Linker_<version>_macos_amd64.zip      Intel only
#
#   scripts/mac-package.sh v0.2.0
#
# Signing: with LINKER_SIGN_IDENTITY set to a "Developer ID Application"
# identity in the keychain, the apps and the DMG are signed with it (hardened
# runtime); with LINKER_NOTARY_PROFILE also set (a notarytool keychain
# profile, see `xcrun notarytool store-credentials`), Apple notarizes the
# universal app and the DMG and the tickets are stapled, so they open
# without a warning. LINKER_NOTARY_KEYCHAIN names the keychain holding that
# profile (default: the login keychain). Without an identity everything is
# signed ad hoc: the first open needs right-click > Open.
set -eu
VERSION=${1:?usage: scripts/mac-package.sh <version>}
ID=${LINKER_SIGN_IDENTITY:-}
PROFILE=${LINKER_NOTARY_PROFILE:-}
KC=${LINKER_NOTARY_KEYCHAIN:+--keychain $LINKER_NOTARY_KEYCHAIN}
cd "$(dirname "$0")/.."
rm -rf dist && mkdir -p dist
base="Linker_${VERSION}_macos"

sign() { # sign <path> [extra codesign flags]
  p=$1; shift
  if [ -n "$ID" ]; then
    codesign --force --options runtime --timestamp "$@" --sign "$ID" "$p"
  else
    codesign --force "$@" --sign - "$p"
  fi
}

# notarize <file>: submit, then poll until Apple decides. Each request is
# retried, so a dropped connection does not lose a submission.
notarize() {
  id=""
  for try in 1 2 3 4 5; do
    id=$(xcrun notarytool submit "$1" --keychain-profile "$PROFILE" $KC --output-format json 2>dist/notary.err |
      sed -n 's/.*"id" *: *"\([^"]*\)".*/\1/p') && [ -n "$id" ] && break
    echo "submitting $1 failed (try $try): $(tail -n 2 dist/notary.err 2>/dev/null | tr '\n' ' '); retrying" >&2
    sleep 15
  done
  [ -n "$id" ] || { echo "could not submit $1 for notarization" >&2; exit 1; }
  echo "submitted $1: $id"
  for i in $(seq 1 240); do
    st=$(xcrun notarytool info "$id" --keychain-profile "$PROFILE" $KC --output-format json 2>/dev/null |
      sed -n 's/.*"status" *: *"\([^"]*\)".*/\1/p')
    case "$st" in
      Accepted) echo "notarized $1"; rm -f dist/notary.err; return 0 ;;
      Invalid | Rejected)
        xcrun notarytool log "$id" --keychain-profile "$PROFILE" $KC >&2 || true
        echo "notarization of $1: $st" >&2
        exit 1
        ;;
    esac
    sleep 15
  done
  echo "notarization of $1 still not done after an hour: $id" >&2
  exit 1
}

# One app per architecture (make app signs each), zipped as they are.
for arch in arm64 amd64; do
  GOARCH=$arch make app VERSION="$VERSION" >/dev/null
  test "$(lipo -archs bin/Linker.app/Contents/MacOS/linker-app)" = "$(echo $arch | sed s/amd64/x86_64/)"
  rm -rf "dist/$arch.app" && ditto bin/Linker.app "dist/$arch.app"
  ditto -c -k --keepParent bin/Linker.app "dist/${base}_$arch.zip"
done

# The universal app: the arm64 bundle with both executables lipo'd together.
ditto dist/arm64.app dist/Linker.app
for f in Contents/MacOS/linker-app Contents/Resources/linker; do
  lipo -create "dist/arm64.app/$f" "dist/amd64.app/$f" -output "dist/Linker.app/$f"
done
rm -rf dist/arm64.app dist/amd64.app
lipo -archs dist/Linker.app/Contents/MacOS/linker-app
sign dist/Linker.app/Contents/Resources/linker
sign dist/Linker.app
codesign --verify --strict --deep dist/Linker.app

if [ -n "$ID" ] && [ -n "$PROFILE" ]; then
  echo "==> notarizing the app"
  ditto -c -k --keepParent dist/Linker.app dist/notarize.zip
  notarize dist/notarize.zip
  xcrun stapler staple dist/Linker.app
  rm dist/notarize.zip
fi
ditto -c -k --keepParent dist/Linker.app "dist/${base}_universal.zip"

echo "==> making the DMG"
# A window with the app on the left and Applications on the right (dmgbuild
# writes the layout without a Finder, so it works on CI); without dmgbuild
# (no network for pip) a plain DMG with the same two items.
dmg="dist/${base}.dmg"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if python3 -m venv "$work/venv" >/dev/null 2>&1 &&
  "$work/venv/bin/pip" install --quiet --disable-pip-version-check "dmgbuild>=1.6,<2" >/dev/null 2>&1 &&
  "$work/venv/bin/python" -m dmgbuild -s scripts/mac-dmg-settings.py -D app=dist/Linker.app Linker "$dmg"; then
  :
else
  echo "==> plain DMG (no dmgbuild)"
  mkdir -p "$work/stage"
  ditto dist/Linker.app "$work/stage/Linker.app"
  ln -s /Applications "$work/stage/Applications"
  hdiutil create -quiet -volname Linker -srcfolder "$work/stage" -ov -format UDZO "$dmg"
fi
if [ -n "$ID" ]; then
  codesign --force --timestamp --sign "$ID" "$dmg"
  if [ -n "$PROFILE" ]; then
    notarize "$dmg"
    xcrun stapler staple "$dmg"
  fi
fi
hdiutil verify -quiet "$dmg"
# The app as it lands from the DMG must still verify (Finder metadata on the
# bundle, for one, breaks the signature: the "damaged app" message).
mnt="$work/mnt"
hdiutil attach -nobrowse -readonly -mountpoint "$mnt" "$dmg" >/dev/null
codesign --verify --strict --deep "$mnt/Linker.app" || { hdiutil detach "$mnt" >/dev/null; exit 1; }
hdiutil detach "$mnt" >/dev/null
rm -rf dist/Linker.app

if [ -n "$ID" ] && [ -n "$PROFILE" ]; then
  # Gatekeeper's verdict, without the origin line (the identity's name).
  out=$(spctl --assess -vv --type open --context context:primary-signature "$dmg" 2>&1) ||
    { echo "$out" | grep -v '^origin=' >&2; exit 1; }
  echo "$out" | grep -v '^origin='
fi
ls -l dist
