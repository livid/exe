#!/bin/sh
# After the five builds are staged in $W/stage (the macOS ones signed, from the Mac):
#   sh package.sh
# Makes dist/VERSION/: an archive a system (ffmpeg-VERSION-PLAT.tar.gz), the source
# (ffmpeg-VERSION-source.tar: every upstream tarball fetch.sh pinned, and these scripts),
# SHA256SUMS and the README. The archives are reproducible: names sorted, times, owners and
# modes fixed, gzip without a name or a time.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
W=${W:-$HOME/exe-ffmpeg}
VERSION=$(cat "$HERE/VERSION")
D=$W/dist/$VERSION
rm -rf "$D"
mkdir -p "$D"
TAR="tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --format=gnu"
for plat in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64; do
    s=$W/stage/$plat
    [ -f "$s/EXE-FFMPEG.json" ] || { echo "no stage for $plat"; exit 1; }
    chmod 0755 "$s/bin" "$s"/bin/*
    chmod 0644 "$s/EXE-FFMPEG.json" "$s/LICENSE.txt" "$s/README.md"
    $TAR -C "$s" -cf - bin EXE-FFMPEG.json LICENSE.txt README.md | gzip -9n > "$D/ffmpeg-$VERSION-$plat.tar.gz"
done
# the source: what the GPL asks to go with the programs
src=$W/source-$VERSION
rm -rf "$src"
mkdir -p "$src/sources" "$src/scripts"
grep -v '^#' "$HERE/sources.txt" | while read -r name url sum; do
    [ -n "$name" ] && cp "$W/sources/$name" "$src/sources/"
done
cp "$HERE"/*.sh "$HERE"/*.Dockerfile "$HERE"/sources.txt "$HERE"/VERSION "$HERE"/README.dist.md "$src/scripts/"
$TAR -C "$W" -cf "$D/ffmpeg-$VERSION-source.tar" "source-$VERSION"
rm -rf "$src"
(cd "$D" && sha256sum ffmpeg-* > SHA256SUMS)
cat "$D/SHA256SUMS"
ls -l "$D"
