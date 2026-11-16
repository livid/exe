#!/bin/sh
# Downloads the sources named in sources.txt into $W/sources (W defaults to ~/exe-ffmpeg) and
# checks each against its SHA-256. With PIN=1 a source pinned as "-" is downloaded and its
# checksum printed, for writing into sources.txt.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
W=${W:-$HOME/exe-ffmpeg}
mkdir -p "$W/sources"
fail=0
grep -v '^#' "$HERE/sources.txt" | while read -r name url sum; do
    [ -n "$name" ] || continue
    f="$W/sources/$name"
    if [ ! -f "$f" ]; then
        echo "fetch $name"
        curl -fsSL --retry 3 -o "$f.part" "$url"
        mv "$f.part" "$f"
    fi
    got=$(sha256sum "$f" | cut -d' ' -f1)
    if [ "$sum" = "-" ]; then
        [ "${PIN:-}" = 1 ] || { echo "$name is not pinned (PIN=1 prints its checksum)"; exit 1; }
        echo "$name $got"
    elif [ "$got" != "$sum" ]; then
        echo "$name: checksum $got, want $sum"
        exit 1
    fi
done
