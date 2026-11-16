# Builds exe's ffmpeg for Windows x86-64 with Fedora's MinGW cross toolchain
# (build.sh windows-amd64): one .exe each for ffmpeg and ffprobe, linked statically.
FROM fedora:42
RUN dnf install -y --setopt=install_weak_deps=False \
        mingw64-gcc mingw64-gcc-c++ mingw64-winpthreads-static mingw64-zlib-static \
        mingw64-pkg-config cmake ninja-build meson nasm make autoconf automake libtool \
        git diffutils findutils bzip2 xz file which python3 && dnf clean all
