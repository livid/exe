# exe's ffmpeg

FFmpeg and FFprobe as exe builds them for Darkroom, its app for pictures and video: one
program each, every library linked in.

- Encoders: x264 (H.264), x265 (HEVC), SVT-AV1 (AV1), libwebp (WebP, animated too), and the
  computer's own hardware where it has one: NVIDIA NVENC (Linux, Windows), VAAPI and Vulkan
  (Linux), AMD AMF, Intel Quick Sync and Media Foundation (Windows), VideoToolbox (macOS).
- Decoders: FFmpeg's own, with dav1d for AV1 and HEIF/AVIF stills; z.lib for tone mapping.
- No network protocols: these programs read and write files only.

FFmpeg is licensed under the GNU General Public License version 2 or later (LICENSE.txt), as
this build includes x264 and x265. The complete source, with the build scripts, is published
beside this archive as `ffmpeg-VERSION-source.tar.xz` on https://exe-assets.v2core.com/ffmpeg/.
The scripts are also in exe's repository, `deploy/ffmpeg/`.
