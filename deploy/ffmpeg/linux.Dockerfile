# Builds exe's ffmpeg for Linux on Ubuntu 22.04, x86-64 natively and ARM64 with a cross
# compiler (build.sh linux-amd64 | linux-arm64), so the programs need glibc 2.35 or later
# and nothing else of the system: every library is linked in.
FROM ubuntu:22.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && \
    apt-get install -y --no-install-recommends build-essential pkg-config nasm cmake ninja-build \
        python3 python3-pip autoconf automake libtool git ca-certificates file xz-utils bzip2 \
        gcc-aarch64-linux-gnu g++-aarch64-linux-gnu binutils-aarch64-linux-gnu && \
    pip3 install --no-cache-dir meson==1.6.1 && \
    rm -rf /var/lib/apt/lists/*
