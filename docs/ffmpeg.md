# exe's ffmpeg

Darkroom (`sysapps/darkroom`, `internal/darkroom`) runs an ffmpeg of exe's own: FFmpeg 9.0.2
built from its release tarball with every library linked in, for each system exe runs on.
The daemon fetches the build for its system the first time Darkroom needs it, checks its size
and SHA-256 against the values pinned in `internal/darkroom/ffmpeg.go`, and unpacks it into
`~/.exe/ffmpeg/VERSION/`. A system with no pinned build uses the ffmpeg on its PATH, if there is
one; Darkroom shows pictures without one, and says why it cannot make thumbnails of videos or
compress them. `EXE_FFMPEG_URL` points the daemon at a mirror (ending in `/`), and an empty
value turns the download off.

What is in it:

- **Encoders:** x264, x265, SVT-AV1, libwebp (WebP and animated WebP), and FFmpeg's own AAC,
  JPEG, PNG and GIF.
- **GPU encoders:** NVENC (Linux, Windows; nv-codec-headers 12.1, so NVIDIA's driver 530 or
  later), VA-API with a static libva that loads the system's driver, and Vulkan Video (Linux),
  AMF, Quick Sync (libvpl) and Media Foundation (Windows), VideoToolbox (macOS). All of them
  open the driver at run time, so the programs start on a computer with no GPU.
- **Decoders:** FFmpeg's own, dav1d for AV1, HEIF and AVIF stills, z.lib for tone mapping.
- **No network:** `--disable-network`; Darkroom also names each input's demuxer
  (`-f mov`, `-f image2 -pattern_type none`…) and allows only the file protocol, so a playlist
  or a concat script dressed as a video cannot make it read other files.
- **Linking:** Linux builds need glibc 2.35 or later (Ubuntu 22.04's) and nothing else of the
  system; Windows builds are static; macOS builds load only the system's frameworks, libz and
  libc++ (macOS 11 or later).

Which GPU encoder runs on a computer is found by trying each one the build has on three small
frames when the daemon first needs them (`encoders.go`), never from ffmpeg's list: a build for
Linux lists NVENC and VA-API on a computer with neither. A trial whose GPU encoder fails (the
GB10's memory full, say) is made again on the CPU.

## 9.0.2-exe.1

Published on https://exe-assets.v2core.com/ffmpeg/9.0.2-exe.1/ with its README, `SHA256SUMS` and
the source (`ffmpeg-9.0.2-exe.1-source.tar`, 53.2 MB: every upstream tarball, unchanged, and
these build scripts). The macOS programs are signed with the Developer ID. They are not
notarized yet: Apple refused the submission because the team's developer agreement had
lapsed (HTTP 403). A program downloaded by the daemon carries no quarantine flag and runs
without notarization, and a bare program's notarization lives at Apple, so it can be done
later without changing the published files (`sign-macos.sh`'s last step).

| System | Archive | SHA-256 | IPFS |
|---|---|---|---|
| Linux ARM64 | [`ffmpeg-9.0.2-exe.1-linux-arm64.tar.gz`](https://exe-assets.v2core.com/ffmpeg/9.0.2-exe.1/ffmpeg-9.0.2-exe.1-linux-arm64.tar.gz) | `be0f6f0b189de0ea4ac9309d537f30d292f8af613a3bca4a5e3f395819c7a2ef` | `bafybeigo7gscadulctmniermskn5vv3vwerhosgkok7yx7ov5tvxagm5vu` |
| Linux x86-64 | [`ffmpeg-9.0.2-exe.1-linux-amd64.tar.gz`](https://exe-assets.v2core.com/ffmpeg/9.0.2-exe.1/ffmpeg-9.0.2-exe.1-linux-amd64.tar.gz) | `3ec1d03884a07615426fde07176cbfaf4b1809b4946facbf9f03e0ad4d188b41` | `bafybeicligxpt64pog3rlbfs3q5ybmmoxd2derke6555u6ygq4z343xuve` |
| macOS, Apple silicon | [`ffmpeg-9.0.2-exe.1-darwin-arm64.tar.gz`](https://exe-assets.v2core.com/ffmpeg/9.0.2-exe.1/ffmpeg-9.0.2-exe.1-darwin-arm64.tar.gz) | `67868c577d08bd70d51f714d859513ac04d3bd77364e9e53d9e2b4a32c025f35` | `bafybeidtmiqx7qocvgughu324edbdf6dm432gkn3qp4uq3dtnkr7xl36vq` |
| macOS, Intel | [`ffmpeg-9.0.2-exe.1-darwin-amd64.tar.gz`](https://exe-assets.v2core.com/ffmpeg/9.0.2-exe.1/ffmpeg-9.0.2-exe.1-darwin-amd64.tar.gz) | `50f07b5973678f45cecb2f9268d32e825f612508cbc67e6fd14282eb8283c2ff` | `bafybeih5fromxwlibhglv7e3qjkmkeowx32xgye5cbf3g4lge6awro5mje` |
| Windows x86-64 | [`ffmpeg-9.0.2-exe.1-windows-amd64.tar.gz`](https://exe-assets.v2core.com/ffmpeg/9.0.2-exe.1/ffmpeg-9.0.2-exe.1-windows-amd64.tar.gz) | `4166fb20a168aea1ea9ad45531ae20f7a7fa949be770a5d02fd5bb0158b75b65` | `bafybeifjuxulkmlewlrd5b73pbj7geako5zwagirpmuzqk23h6fsn44yvy` |
| Source | [`ffmpeg-9.0.2-exe.1-source.tar`](https://exe-assets.v2core.com/ffmpeg/9.0.2-exe.1/ffmpeg-9.0.2-exe.1-source.tar) | `af5047b2f1f9f45d8ce47ae8f0a85781e5fa78389c136b448f08c8b25cd3c878` | `bafybeihl7dtfcbd5ve3swepjgznalduey6sjqqe4bk7goqvtpy7c5k6he4` |

Tested before publishing, with test encodes of 720p and 1080p frames:

- **Linux ARM64**, spark (GB10): NVENC H.264, HEVC and AV1, Vulkan Video, x264, x265, SVT-AV1
  and WebP; every Darkroom preset end to end (`DARKROOM_FFMPEG=… go test ./internal/darkroom
  ./internal/server -run 'Presets|Darkroom'`), and a scratch daemon fetching the build.
- **Linux x86-64**, precision (RTX 6000 Ada): NVENC H.264, HEVC and AV1, x264, x265,
  SVT-AV1, WebP.
- **macOS, Apple silicon**, planet: VideoToolbox H.264 and HEVC, x264, x265, SVT-AV1.
- **macOS, Intel**, birdie under Rosetta: VideoToolbox H.264 (Rosetta offers no HEVC
  hardware encoder, so Darkroom takes x265 there), x264, x265, SVT-AV1, WebP.
- **Windows**, world (RTX 4070 SUPER): NVENC H.264, HEVC and AV1, x264, x265, SVT-AV1, WebP;
  AMF and Quick Sync refuse to open there, as they should with no AMD or Intel GPU.

## A new version

The scripts are in `deploy/ffmpeg/` (and in every source tarball's `scripts/`):

1. Change `VERSION` and the versions in `sources.txt` (each pinned by SHA-256: `PIN=1 sh
   fetch.sh` downloads one marked `-` and prints its checksum).
2. On precision (`W=~/exe-ffmpeg`, the scripts in `$W/scripts`): `sh scripts/fetch.sh`, the
   images `docker build -t exe-ffmpeg-linux -f linux.Dockerfile .` and `exe-ffmpeg-windows`
   from `windows.Dockerfile`, then each build as you, under a memory cap:
   `docker run --rm --memory=32g --user $(id -u):$(id -g) -e HOME=/w -e W=/w -v ~/exe-ffmpeg:/w
   exe-ffmpeg-linux sh /w/scripts/build.sh linux-amd64` (and `linux-arm64`; `windows-amd64` in
   `exe-ffmpeg-windows`). About ten minutes each, most of it x265 and FFmpeg.
3. On the Mac that signs exe's releases (`EXE_MAC_BUILDER` in `deploy/release.env`): copy the
   sources to `~/exe-ffmpeg/sources` and the scripts to `~/exe-ffmpeg/scripts`, run
   `build.sh darwin-arm64` and `build.sh darwin-amd64` (it builds nasm and automake for itself
   once), then `sign-macos.sh`.
4. Bring the two signed `stage/darwin-*` folders to precision beside the others and run
   `package.sh`: the five archives, the source tarball and `SHA256SUMS` in `dist/VERSION/`. Run
   it twice and compare the checksums; it is reproducible.
5. Copy `dist/VERSION/` to `/www/exe-assets/public/ffmpeg/VERSION/` with a README, pin the
   files in IPFS, check a download from outside, add the version's table here, and set
   `ffmpegVersion` and `ffmpegBuilds`. A published version never changes: Cloudflare and
   browsers keep its files for a year.

Traps met building 9.0.2-exe.1:

- libva's meson says `shared_library` outright, so `--default-library=static` built a
  `libva.so` that ffmpeg then needed from the system (one older than ours lacked
  `vaMapBuffer2`); `build.sh` makes it a plain `library`.
- x265 4.2's SVE2 code asks for `-march=armv9-a`, which Ubuntu 22.04's GCC 11 does not know:
  the ARM64 Linux build turns SVE2 off (NEON, dot product, i8mm and SVE stay).
- FFmpeg 9 lists its components in `config_components.h`, not `config.h`.
- SVT-AV1 prints its settings to stderr whatever ffmpeg's log level: the daemon runs ffmpeg
  with `SVT_LOG=1`.
- An animated WebP is read by the `webp_anim` demuxer only, a still one by `webp_pipe` only:
  Darkroom reads the file's VP8X flag to choose.
