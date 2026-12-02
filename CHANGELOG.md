# Changelog

All notable changes to the Video player are recorded here. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions
follow [Semantic Versioning](https://semver.org/). The version in
`filex-app.json` is the one a tag must match, and a version's section is its
GitHub release's notes - what filex shows an administrator when it offers the
update (`go run ./tools/notes <version>`).

## [Unreleased]

## [0.1.0] - 2026-12-02

The first version: a video player for filex (filex 0.63.0 or later) that
plays the videos the browser cannot play by converting them on the server
while you watch, on the graphics card when one works. In English and
Turkish.

### Added

- **A viewer for 23 kinds of video:** `.mp4`, `.m4v`, `.mov`, `.qt`, `.3gp`,
  `.3g2`, `.f4v`, `.webm`, `.mkv`, `.ogv`, `.mxf`, `.mts`, `.m2ts`, `.m2t`,
  `.avi`, `.wmv`, `.asf`, `.flv`, `.mpg`, `.mpeg`, `.m2v`, `.vob`, `.dv`.
- **The file as it is first:** a file in a container browsers play is
  streamed with byte ranges and tried muted; the player watches whether
  pictures arrive. When the browser fails (a camera's 4:2:2 10-bit HEVC in
  Chrome, [filex #145](https://github.com/BRF-Tech/filex/issues/145)) or
  nothing arrives in 15 seconds, it switches to a conversion by itself and
  says why.
- **Conversions on the server** by filex's ffmpeg: H.264 (8-bit 4:2:0) and
  AAC stereo at 1080p, 720p or 480p, never larger than the video, on Intel
  Quick Sync, VA-API (Intel, AMD), NVIDIA NVENC or the processor (libx264).
  10-bit and 4:2:2 pictures, interlaced video (deinterlaced) and turned phone
  videos are handled; a conversion the graphics card fails is tried once more
  on the processor.
- **HDR tone-mapped to SDR:** a PQ (HDR10) or HLG picture, a camera's HDR
  among them, keeps its colors in the conversion: `tonemap_vaapi` for HDR10
  on VA-API, `zscale` and `tonemap` on the processor otherwise, after the
  graphics scaled it. On a server too slow to tone-map, the player switches
  to the untouched stream and says so; where a server cannot tone-map, it
  converts without. Either way the HDR color tags are kept, and the player
  says the colors may look pale.
- **Its own controls:** play and pause, a timeline that shows what the
  browser holds (seeking in a conversion starts it again at that point),
  volume, a quality switch (Original, 1080p, 720p, 480p), the file's details
  and full screen. Keys: Space, ← / → (5 seconds), F, M. It starts with
  sound; where the browser refuses that, muted, with a button that turns the
  sound on.
- **What the server says, in the reader's words:** the server busy with as
  many conversions as it allows, a conversion replaced by another video the
  person started, a paused conversion that ended (reopened where it was), no
  ffmpeg on the server (filex's slim image), conversions switched off, Safari
  (which plays the file as it is but not a conversion), HDR that could not
  be tone-mapped, a server converting slower than the video plays, a
  conversion that ran out of memory (said at once: a lower quality decodes
  the same) or that the server stopped (tried once a quality lower).
- **On share links**, where the administrator lets the app run there: the
  same player for a visitor nobody signed in. A link with a download limit
  does not stream, and the player points to the page's Download button; it
  says when the link is converting for someone else or gets no conversion
  on this server (and offers the file as it is), and when the link stops
  serving the video.
- **Within filex's stream rules:** a conversion restarts at most as often
  as filex allows (8 at once, then one every 4 seconds; the player waits
  its turn); a file rewritten while it plays is read again and plays on, a
  deleted one is said to be gone; a paused video that ended is opened again
  only when the person plays, and a broken connection reads the same
  session's address again.
- **Two permissions:** `files:read` and `media:stream`, with the interface's
  `ui.media_stream`. No network, no settings, no state.
