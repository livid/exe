#!/bin/sh
# Builds exe's ffmpeg for one system: sh build.sh PLAT, PLAT one of
#   linux-amd64 linux-arm64   in the exe-ffmpeg-linux image (linux.Dockerfile)
#   windows-amd64             in the exe-ffmpeg-windows image (windows.Dockerfile)
#   darwin-arm64 darwin-amd64 on a Mac with Xcode's tools and Homebrew's cmake, nasm,
#                             pkg-config, autoconf, automake and libtool (meson comes in a venv)
# W is the work tree (sources/ from fetch.sh; build/, prefix/ and stage/ are made here).
# The libraries are built from source, statically, into prefix/PLAT; then ffmpeg and ffprobe
# are linked against them and staged in stage/PLAT with EXE-FFMPEG.json, the licence and the
# README. The programs load nothing but the system's C library and, where a GPU is, its
# driver (NVENC, VAAPI, Vulkan, AMF, Quick Sync open it at run time).
set -eu
PLAT=$1
HERE=$(cd "$(dirname "$0")" && pwd)
W=${W:-$HOME/exe-ffmpeg}
VERSION=$(cat "$HERE/VERSION")
FFV=${VERSION%-exe.*}
S=$W/sources
B=$W/build/$PLAT
P=$W/prefix/$PLAT
OUT=$W/stage/$PLAT
JOBS=${JOBS:-$(getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu)}
mkdir -p "$B" "$P/lib/pkgconfig" "$P/include"

OS=${PLAT%-*}
CROSS=
CFLAGS="-O2"
LDFLAGS=
case $PLAT in
linux-amd64) HOST=x86_64-linux-gnu; CPU=x86_64 ;;
linux-arm64) HOST=aarch64-linux-gnu; CPU=aarch64; CROSS=aarch64-linux-gnu- ;;
windows-amd64) HOST=x86_64-w64-mingw32; CPU=x86_64; CROSS=x86_64-w64-mingw32- ;;
darwin-arm64) HOST=aarch64-apple-darwin; CPU=aarch64; MARCH=arm64 ;;
darwin-amd64) HOST=x86_64-apple-darwin; CPU=x86_64; MARCH=x86_64 ;;
*) echo "PLAT: linux-amd64 linux-arm64 windows-amd64 darwin-arm64 darwin-amd64"; exit 1 ;;
esac
if [ "$OS" = darwin ]; then
    BREW=${BREW:-/opt/homebrew/bin}
    CC="clang -arch $MARCH -mmacosx-version-min=11.0"
    CXX="clang++ -arch $MARCH -mmacosx-version-min=11.0"
    AR=ar RANLIB=ranlib STRIP=strip NM=nm
    PATH=$BREW:$PATH
    if [ ! -x "$W/venv/bin/meson" ]; then
        python3 -m venv "$W/venv"
        "$W/venv/bin/pip" install -q meson==1.6.1 ninja
    fi
    PATH=$W/venv/bin:$PATH
    # nasm (x86-64 assembly) and automake (zimg's autogen) are built for the Mac itself, once
    T=$W/tools
    PATH=$T/bin:$PATH
    for tool in nasm automake; do
        [ -x "$T/bin/$tool" ] && continue
        f=$(ls "$S" | grep "^$tool-" | head -1)
        rm -rf "$W/tools-src/$tool" && mkdir -p "$W/tools-src/$tool"
        tar xf "$S/$f" -C "$W/tools-src/$tool" --strip-components=1
        (cd "$W/tools-src/$tool" && CC=clang CFLAGS=-O2 ./configure --prefix="$T" && make -j"$JOBS" && make install)
    done
    export LIBTOOLIZE=$BREW/glibtoolize LIBTOOL=$BREW/glibtool ACLOCAL_PATH=$(dirname "$BREW")/share/aclocal
else
    CC=${CROSS}gcc CXX=${CROSS}g++ AR=${CROSS}ar RANLIB=${CROSS}ranlib STRIP=${CROSS}strip NM=${CROSS}nm
    [ "$OS" = linux ] && CFLAGS="$CFLAGS -fPIC"
fi
export PATH CC CXX AR RANLIB NM CFLAGS CXXFLAGS="$CFLAGS" LDFLAGS
# only this tree's libraries, never the build machine's
export PKG_CONFIG_LIBDIR=$P/lib/pkgconfig PKG_CONFIG_PATH=
[ "$OS" = windows ] && PKG_CONFIG_LIBDIR=$P/lib/pkgconfig:/usr/x86_64-w64-mingw32/sys-root/mingw/lib/pkgconfig

# cmake and meson are told the target the same way everywhere
CMAKE="cmake -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=$P -DCMAKE_INSTALL_LIBDIR=lib
 -DCMAKE_POLICY_VERSION_MINIMUM=3.5 -DCMAKE_POSITION_INDEPENDENT_CODE=ON -DBUILD_SHARED_LIBS=OFF"
case $OS in
linux) [ -n "$CROSS" ] && CMAKE="$CMAKE -DCMAKE_SYSTEM_NAME=Linux -DCMAKE_SYSTEM_PROCESSOR=$CPU
 -DCMAKE_C_COMPILER=${CROSS}gcc -DCMAKE_CXX_COMPILER=${CROSS}g++ -DCMAKE_FIND_ROOT_PATH=$P" ;;
windows) CMAKE="$CMAKE -DCMAKE_SYSTEM_NAME=Windows -DCMAKE_SYSTEM_PROCESSOR=$CPU
 -DCMAKE_C_COMPILER=${CROSS}gcc -DCMAKE_CXX_COMPILER=${CROSS}g++ -DCMAKE_RC_COMPILER=${CROSS}windres
 -DCMAKE_FIND_ROOT_PATH=$P" ;;
darwin) CMAKE="$CMAKE -DCMAKE_OSX_ARCHITECTURES=$MARCH -DCMAKE_OSX_DEPLOYMENT_TARGET=11.0
 -DCMAKE_SYSTEM_NAME=Darwin -DCMAKE_SYSTEM_PROCESSOR=$CPU" ;;
esac
cross=$B/meson-cross.txt
q() { printf "'%s'," "$@" | sed 's/,$//'; }
case $OS in
darwin) cat > "$cross" <<EOF
[binaries]
c = [$(q clang -arch $MARCH -mmacosx-version-min=11.0)]
cpp = [$(q clang++ -arch $MARCH -mmacosx-version-min=11.0)]
objc = [$(q clang -arch $MARCH -mmacosx-version-min=11.0)]
ar = 'ar'
strip = 'strip'
pkg-config = '$BREW/pkg-config'
nasm = '$W/tools/bin/nasm'
[host_machine]
system = 'darwin'
cpu_family = '$CPU'
cpu = '$CPU'
endian = 'little'
EOF
;;
*) cat > "$cross" <<EOF
[binaries]
c = '${CROSS}gcc'
cpp = '${CROSS}g++'
ar = '${CROSS}ar'
strip = '${CROSS}strip'
windres = '${CROSS}windres'
pkg-config = 'pkg-config'
[host_machine]
system = '$OS'
cpu_family = '$CPU'
cpu = '$CPU'
endian = 'little'
EOF
;;
esac
MESON="meson setup --prefix=$P --libdir=lib --buildtype=release --default-library=static --cross-file=$cross"

# unpack NAME: the source tarball whose name starts with NAME, into build/, once
unpack() {
    f=$(ls "$S" | grep "^$1" | head -1)
    d=$B/src/$1
    if [ ! -d "$d" ]; then
        mkdir -p "$d.part"
        tar xf "$S/$f" -C "$d.part" --strip-components=1
        mv "$d.part" "$d"
    fi
    echo "$d"
}
# done NAME: has NAME been built into the prefix already?
built() { [ -f "$B/.done-$1" ]; }
mark() { touch "$B/.done-$1"; }
autoconf_host() { [ -n "$CROSS" ] || [ "$OS" = darwin ] && echo "--host=$HOST" || true; }

if [ "$OS" = linux ] && ! built zlib; then
    d=$(unpack zlib-)
    (cd "$d" && CHOST=$HOST ./configure --static --prefix="$P" && make -j"$JOBS" && make install)
    mark zlib
fi

if ! built x264; then
    d=$(unpack x264-)
    (cd "$d" && ./configure --prefix="$P" $(autoconf_host) ${CROSS:+--cross-prefix=$CROSS} \
        --enable-static --enable-pic --disable-cli --disable-opencl \
        --extra-cflags="$CFLAGS" --extra-ldflags="$LDFLAGS" && make -j"$JOBS" && make install)
    mark x264
fi

if ! built x265; then
    d=$(unpack x265_)
    # SVE2 asks for -march=armv9-a, which Ubuntu 22.04's GCC 11 does not know
    extra=
    [ "$PLAT" = linux-arm64 ] && extra="-DENABLE_SVE2=OFF -DENABLE_SVE2_BITPERM=OFF"
    $CMAKE -S "$d/source" -B "$B/x265" -DENABLE_SHARED=OFF -DENABLE_CLI=OFF -DENABLE_LIBNUMA=OFF $extra
    ninja -C "$B/x265" -j"$JOBS" install
    mark x265
fi

if ! built svtav1; then
    d=$(unpack SVT-AV1-)
    $CMAKE -S "$d" -B "$B/svtav1" -DBUILD_APPS=OFF -DBUILD_TESTING=OFF
    ninja -C "$B/svtav1" -j"$JOBS" install
    mark svtav1
fi

if ! built dav1d; then
    d=$(unpack dav1d-)
    $MESON "$B/dav1d" "$d" -Denable_tools=false -Denable_tests=false
    ninja -C "$B/dav1d" -j"$JOBS" install
    mark dav1d
fi

if ! built webp; then
    d=$(unpack libwebp-)
    (cd "$d" && ./configure --prefix="$P" $(autoconf_host) --disable-shared --enable-static --with-pic \
        --disable-gl --disable-sdl --disable-png --disable-jpeg --disable-tiff --disable-gif --disable-wic \
        --enable-libwebpmux --enable-libwebpdemux && make -j"$JOBS" && make install)
    mark webp
fi

if ! built zimg; then
    d=$(unpack zimg-)
    (cd "$d" && ./autogen.sh && ./configure --prefix="$P" $(autoconf_host) --disable-shared --enable-static \
        --with-pic && make -j"$JOBS" && make install)
    mark zimg
fi

if [ "$OS" != darwin ] && ! built nvcodec; then
    d=$(unpack nv-codec-headers-)
    make -C "$d" PREFIX="$P" install
    mark nvcodec
fi

if [ "$OS" != darwin ] && ! built vulkan; then
    d=$(unpack Vulkan-Headers-)
    cp -R "$d/include/vulkan" "$d/include/vk_video" "$P/include/"
    mark vulkan
fi

if [ "$OS" = linux ] && ! built libdrm; then
    d=$(unpack libdrm-)
    $MESON "$B/libdrm" "$d" -Dintel=disabled -Dradeon=disabled -Damdgpu=disabled -Dnouveau=disabled \
        -Dvmwgfx=disabled -Domap=disabled -Dexynos=disabled -Dfreedreno=disabled -Dtegra=disabled \
        -Dvc4=disabled -Detnaviv=disabled -Dcairo-tests=disabled -Dman-pages=disabled \
        -Dvalgrind=disabled -Dinstall-test-programs=false -Dudev=false -Dtests=false
    ninja -C "$B/libdrm" -j"$JOBS" install
    mark libdrm
fi

if [ "$OS" = linux ] && ! built libva; then
    d=$(unpack libva-)
    # libva says shared_library outright; built as a plain library it links in like the rest,
    # and the system's own libva (often older, without vaMapBuffer2) is never asked for
    sed -i 's/shared_library(/library(/g' "$d/va/meson.build"
    # the drivers are the system's, wherever its distribution keeps them
    dirs=/usr/lib/$HOST/dri:/usr/lib64/dri:/usr/lib/dri:/usr/local/lib/dri:/usr/local/lib/$HOST/dri
    $MESON "$B/libva" "$d" -Ddisable_drm=false -Dwith_x11=no -Dwith_glx=no -Dwith_wayland=no \
        -Denable_docs=false -Ddriverdir="$dirs"
    ninja -C "$B/libva" -j"$JOBS" install
    mark libva
fi

if [ "$OS" = windows ] && ! built amf; then
    d=$(unpack AMF-headers-)
    cp -R "$d/AMF" "$P/include/"
    mark amf
fi

if [ "$OS" = windows ] && ! built vpl; then
    d=$(unpack libvpl-)
    $CMAKE -S "$d" -B "$B/vpl" -DBUILD_TESTS=OFF -DBUILD_EXAMPLES=OFF -DBUILD_TOOLS=OFF \
        -DINSTALL_EXAMPLES=OFF -DBUILD_EXPERIMENTAL=OFF
    ninja -C "$B/vpl" -j"$JOBS" install
    mark vpl
fi

# What a static link needs, said once: C++ comes from libstdc++.a on Linux (the system may
# have none) and from the static runtime on Windows; libgcc_s is never asked for.
for pc in "$P"/lib/pkgconfig/*.pc; do
    sed -i.bak -e 's/ -lgcc_s//g' -e 's/ -lgcc / /g' -e 's/ -lgcc$//' "$pc"
    [ "$OS" = linux ] && sed -i -e 's/-lstdc++/-l:libstdc++.a/g' "$pc"
    [ "$OS" = darwin ] && sed -i '' -e 's/-lstdc++/-lc++/g' "$pc"
    rm -f "$pc.bak"
done

FLAGS="--prefix=$P --pkg-config=pkg-config --pkg-config-flags=--static --extra-version=exe.${VERSION#*-exe.}
 --enable-gpl --disable-autodetect --disable-network --disable-doc --disable-ffplay --disable-debug
 --enable-static --disable-shared --enable-zlib
 --enable-libx264 --enable-libx265 --enable-libsvtav1 --enable-libdav1d --enable-libwebp --enable-libzimg"
case $PLAT in
linux-*) FLAGS="$FLAGS --enable-pthreads --enable-ffnvcodec --enable-nvenc --enable-nvdec --enable-cuvid
 --enable-vaapi --enable-libdrm --enable-vulkan --enable-v4l2-m2m"
    EXTRA_LIBS="-l:libstdc++.a -lm -lpthread -ldl"
    EXTRA_LDFLAGS="-static-libgcc" ;;
windows-*) FLAGS="$FLAGS --enable-w32threads --enable-ffnvcodec --enable-nvenc --enable-nvdec --enable-cuvid
 --enable-amf --enable-libvpl --enable-mediafoundation --enable-d3d11va --enable-dxva2 --enable-d3d12va
 --enable-vulkan"
    EXTRA_LIBS="-lstdc++"
    EXTRA_LDFLAGS="-static -static-libgcc -static-libstdc++" ;;
darwin-*) FLAGS="$FLAGS --enable-pthreads --enable-videotoolbox --enable-audiotoolbox --cc=clang --cxx=clang++"
    EXTRA_LIBS="-lc++"
    EXTRA_LDFLAGS="-arch $MARCH -mmacosx-version-min=11.0" ;;
esac
case $PLAT in
linux-arm64) FLAGS="$FLAGS --enable-cross-compile --target-os=linux --arch=aarch64 --cross-prefix=$CROSS" ;;
windows-*) FLAGS="$FLAGS --enable-cross-compile --target-os=mingw32 --arch=x86_64 --cross-prefix=$CROSS" ;;
darwin-*) FLAGS="$FLAGS --enable-cross-compile --target-os=darwin --arch=$CPU" ;;
esac
d=$(unpack ffmpeg-)
mkdir -p "$B/ffmpeg"
cd "$B/ffmpeg"
if [ ! -f ffbuild/config.mak ]; then
    # shellcheck disable=SC2086
    xc=
    [ "$OS" = darwin ] && xc="-arch $MARCH -mmacosx-version-min=11.0"
    "$d/configure" $FLAGS --extra-cflags="-I$P/include $xc" --extra-ldflags="-L$P/lib $EXTRA_LDFLAGS" \
        --extra-libs="$EXTRA_LIBS" || { tail -40 ffbuild/config.log; exit 1; }
fi
make -j"$JOBS"

EXE=
[ "$OS" = windows ] && EXE=.exe
rm -rf "$OUT"
mkdir -p "$OUT/bin"
cp "ffmpeg$EXE" "ffprobe$EXE" "$OUT/bin/"
$STRIP "$OUT/bin/ffmpeg$EXE" "$OUT/bin/ffprobe$EXE"
cp "$d/COPYING.GPLv2" "$OUT/LICENSE.txt"
cp "$HERE/README.dist.md" "$OUT/README.md"
# what this build can do, for the daemon: its version, and the encoders it was built with
# (whether a GPU's encoder runs on a given computer is found out there, by trying it)
enc=$(grep -o 'CONFIG_[A-Z0-9_]*_ENCODER 1' config_components.h | sed 's/CONFIG_//; s/_ENCODER 1//' | tr 'A-Z' 'a-z' |
    grep -E '^(libx264|libx265|libsvtav1|libwebp|libwebp_anim|aac|mjpeg|png|gif|h264_nvenc|hevc_nvenc|av1_nvenc|h264_vaapi|hevc_vaapi|av1_vaapi|h264_vulkan|hevc_vulkan|av1_vulkan|h264_qsv|hevc_qsv|av1_qsv|h264_amf|hevc_amf|av1_amf|h264_mf|hevc_mf|h264_videotoolbox|hevc_videotoolbox|h264_v4l2m2m|hevc_v4l2m2m)$' |
    sed 's/.*/"&"/' | paste -sd, -)
printf '{"version":"%s","ffmpeg":"%s","platform":"%s","encoders":[%s]}\n' "$VERSION" "$FFV" "$PLAT" "$enc" > "$OUT/EXE-FFMPEG.json"
cat "$OUT/EXE-FFMPEG.json"
file "$OUT/bin/ffmpeg$EXE"
