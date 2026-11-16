#!/bin/sh
# On the Mac that signs exe's releases, after build.sh darwin-arm64 and darwin-amd64:
#   sh sign-macos.sh
# Signs ffmpeg and ffprobe of both with the Developer ID (hardened runtime, timestamped) and
# has Apple notarize them, one submission for the four programs. The keychain is unlocked
# in the same command: from SSH it stays locked otherwise (docs/release.md).
set -eu
W=${W:-$HOME/exe-ffmpeg}
IDENTITY=${IDENTITY:-}
security unlock-keychain -p "$(cat "$HOME/.exe-signing/pass")" "$HOME/Library/Keychains/login.keychain-db"
if [ -z "$IDENTITY" ]; then
    IDENTITY=$(security find-identity -v -p codesigning | grep -o '"Developer ID Application: [^"]*"' | head -1 | tr -d '"')
fi
[ -n "$IDENTITY" ] || { echo "no Developer ID Application identity"; exit 1; }
for plat in darwin-arm64 darwin-amd64; do
    for p in ffmpeg ffprobe; do
        codesign --force --timestamp --options runtime -s "$IDENTITY" "$W/stage/$plat/bin/$p"
        codesign --verify --strict --verbose=1 "$W/stage/$plat/bin/$p"
    done
done
rm -rf "$W/notarize" "$W/notarize.zip"
mkdir -p "$W/notarize"
for plat in darwin-arm64 darwin-amd64; do
    mkdir -p "$W/notarize/$plat"
    cp "$W/stage/$plat/bin/ffmpeg" "$W/stage/$plat/bin/ffprobe" "$W/notarize/$plat/"
done
(cd "$W" && ditto -c -k --keepParent notarize notarize.zip)
xcrun notarytool submit "$W/notarize.zip" --keychain-profile exe-notary --wait
