# Video player

A [filex](https://github.com/BRF-Tech/filex) app that plays videos in the
browser, **including the ones the browser cannot play**: a camera's 4:2:2
10-bit HEVC or H.264 (Sony XAVC, Canon, Panasonic), ProRes, MXF, AVCHD
(`.mts`, `.m2ts`), AVI, WMV, MPEG-2 and more.

- A file the browser plays is streamed **as it is**, with byte ranges: no
  conversion, no load on the server, seeking anywhere at once.
- Anything else is **converted on the server while you watch**, by filex's
  own ffmpeg, to H.264 (8-bit 4:2:0, the one every browser plays) and AAC
  stereo, at 1080p, 720p or 480p (never larger than the video); HDR footage
  is tone-mapped to SDR. The
  conversion runs on the **graphics card** when filex finds one that works
  (Intel Quick Sync, VA-API on Intel or AMD, NVIDIA NVENC) and on the
  processor otherwise.
- Nothing is stored: no copy of the file, no converted file, no cache.

Whether a browser can play a file is not something it says reliably: Chrome
answers "probably" for HEVC and then fails on a 4:2:2 picture ([filex
#145](https://github.com/BRF-Tech/filex/issues/145)). So the player **tries
the file as it is**, muted, and watches whether pictures arrive. If the
browser fails, or nothing comes within 15 seconds, it switches to a
conversion by itself and says so under the picture, for example
*"Your browser could not play this file as it is, so it is converted on the
server: 1080p, Intel Quick Sync"*. A container no browser plays (MXF,
MPEG-TS, AVI, WMV) is converted at once.

The player has its own controls: play and pause, a timeline that shows what
the browser holds, volume, a **quality** switch (*Original*, 1080p, 720p,
480p), the file's details (container, codecs, size, chroma and bit depth,
frame rate, sound) and full screen. Keys:
**Space** plays and pauses, **←** / **→** move 5 seconds, **F** full screen,
**M** mutes. It speaks English and Turkish, in the reader's filex language.

## Requirements

- **filex 0.63.0 or later** (streaming media for apps came with 0.63.0), with
  apps switched on (`FILEX_APP_PLUGINS_DISABLED` unset).
- **To convert:** ffmpeg and ffprobe on the server. filex's **full image**
  has both. On the **slim image** the player still plays what the browser
  plays as it is, and says why it cannot convert the rest.
- **To convert on a graphics card:** the GPU's driver in the image and the
  render node mapped into the container (`--device /dev/dri`). filex's
  [INSTALLATION.md → GPU installation (for videos)](https://github.com/BRF-Tech/filex/blob/main/docs/INSTALLATION.md#gpu-installation-for-videos)
  shows how for each way to run filex. Without one, conversions run on the
  processor.
- **Memory for a conversion:** most of it goes to decoding, and it grows
  with the decoder's threads. filex gives ffmpeg one thread for each
  processor filex may use, up to 16 (up to 4 when a graphics card
  converts), so a container limited to 4 processors (`--cpus=4`) decodes
  with 4. A 4K 50 fps 4:2:2 10-bit HDR camera file, converted for playing,
  took about 0.8 GB with 4 threads, on the processor and with VA-API alike,
  and 1.3 to 1.5 GB with 16; filex itself takes about 150 MB more. A
  conversion that runs out of memory stops, and the player says so.
- **A browser:** Chrome, Edge or Firefox for conversions. Safari (and every
  browser on an iPhone or an iPad, which all run Safari's engine) plays the
  file as it is but not a conversion: it needs the size of a stream before
  playing it, and a stream being made has none yet. There the player says so.

## Install

- **From the store:** [apps.filex.sh/apps/video](https://apps.filex.sh/apps/video)
  → **Install**, and give your filex's address. filex opens the same
  permission review as below, marked *From store apps.filex.sh*.
- **From GitHub:** Admin → Plugins → Apps → **Install an app** → GitHub
  repository: `BRF-Tech/filex-video`, **Ref:** the release's tag (`v0.1.0`).
  filex reads `filex-app.json` at that tag, downloads `plugin.wasm` and
  `ui.zip` from the release and refuses either unless it hashes to what the
  manifest pins.
- **From files:** Admin → Plugins → Apps → Install an app → **Upload
  files**: `plugin.wasm`, `filex-app.json` and the **Interface bundle**
  `ui.zip`, all three from the same release (or from your own build,
  `dist/`).

### What the review asks

| Permission | Why |
|---|---|
| `files:read` | ffprobe reads what the video you open holds (its length, picture and sound) and the stream reads the file. No other file is read, nothing is written |
| `media:stream` | the stream itself: the file as it is, or a conversion that **uses the server's processor, or its graphics card**, for as long as you watch |
| `ui` | the player is the app's own page, in filex's sandboxed frame, with no network |
| `ui:media-stream` | the page's video element may play the streams filex opens for this app, from filex's own address; the page still cannot request anything |
| `ui-viewer:.3g2` … `ui-viewer:.wmv` (23) | it opens those files in place of filex's preview |

No network (`http:`), no settings, no state, no engine, no action in the
file menu.

The review's **File types** group asks, per kind, whether the player goes
**first**, **after** the handlers already there, or **off**. filex's own
preview plays `.mp4` and `.webm` as well as the browser does; putting the
player first for them gives the same files the quality switch and the
fallback to a conversion. Both can be changed later in Admin → Plugins →
**Default apps**. `.ts` is not claimed (TypeScript sources share it); open an
MPEG-TS file with **Open with** → Video player, or name it `.mts` or
`.m2ts`.

## On share links

filex 0.63 can open a shared video in the player right on its share link
(`/s/<token>`), for someone nobody signed in: an administrator turns the
app's **Run on share links** on (Admin → Plugins → Apps → Video player; off
by default, an app cannot turn it on itself). The link's own rules come
first: its PIN, its expiry, its download limit and its revocation.

The visitor gets the same player: the file as it is first, a conversion
when the browser cannot play it, the quality switch, the controls. What is
different there:

- **A link with a download limit does not play the video:** a stream would
  hand the file out for hours, any number of times over. The player says
  so and points to the page's **Download** button; nothing is spent. On a
  link without a limit, each stream the player opens is counted in the
  link's downloads, the way the page's own preview is.
- **One conversion per link** at a time, every visitor together, and
  links together get at most half of the server's conversions (rounded
  down: a server that runs one at a time converts nothing for links).
  When there is none to have, the player says so and offers the file as
  it is where the browser plays it.
- **The link is asked again** every 30 seconds while the video plays: past
  its expiry, with its PIN changed, a download limit set on it, or
  revoked, the video stops and the player says the link no longer serves
  it.
- Nothing is kept: the player stores nothing on a link, as it stores
  nothing anywhere.

## How a conversion is made

The module asks filex what the server can do (`media_capabilities`: ffmpeg,
which hardware passed filex's trial encode, the limits) and reads the file
with ffprobe (`media_probe`). The conversion's options are written by the
module and checked by filex against its lists of allowed output options
and filters; filex adds the hardware flags, the input, the start time and
the fragmented MP4 around them.

| Runs on | Picture | Encoder |
|---|---|---|
| Intel Quick Sync | `format=nv12\|qsv,hwupload,scale_qsv` | `h264_qsv`, preset veryfast |
| VA-API (Intel, AMD) | `format=nv12\|vaapi,hwupload,scale_vaapi` | `h264_vaapi` |
| NVIDIA | `format=nv12\|cuda,hwupload,scale_cuda` | `h264_nvenc`, preset p4 |
| the processor | `yadif` (interlaced frames only), `scale`, `format=yuv420p` | `libx264`, preset veryfast, CRF 23 |

- The graph works whether the graphics decoded the picture or the processor
  did: a picture the graphics cannot decode (ProRes everywhere; 4:2:2
  10-bit H.264 on Intel graphics; 4:2:2 HEVC on older graphics and drivers)
  is decoded by the processor, then scaled and encoded on the graphics.
- **HDR footage is tone-mapped to SDR** (a picture whose transfer is PQ or
  HLG; an SDR picture is converted as before): HDR10 on VA-API with
  `tonemap_vaapi` on the graphics, everything else with `zscale` and
  `tonemap` on the processor, after the graphics scaled it, at the
  processor's pace (at most 30 frames a second). On a server too slow to
  tone-map, the player switches to the untouched stream and says so: the
  same quality, at the full frame rate where graphics hardware converts,
  for the rest of the file. Where a server cannot tone-map (an ffmpeg
  without zimg, an HDR10 file without mastering-display metadata on a
  server with no processor fallback), the player converts it once more
  without, keeping the video's HDR color tags, and says the colors may look
  pale. That is why the server tone-maps: Chrome, Chromium and Firefox,
  tested on a machine without a graphics card, showed an HDR stream's
  values as they are, as if it were SDR.
- 10-bit and 4:2:2 become 8-bit 4:2:0. The bit rate is about 8 Mbit/s at
  1080p, 4.4 at 720p and 2.4 at 480p (half as much again above 30 frames a
  second), with a key frame every two seconds.
- On the processor the frame rate is halved until it is at most 30 (a 50 fps
  camera file plays at 25), and the first quality is 720p; on a graphics card
  up to 60 fps and the highest quality.
- Interlaced video (ffprobe's field order, or AVCHD's 1080i) is
  deinterlaced: `deinterlace_vaapi`, `vpp_qsv`, `yadif_cuda` or `yadif`.
- A turned phone video is converted on the processor, which turns it.
- When the graphics card fails on a file, the player converts it once more
  on the processor and says so.

## Limits

- **The processor can be too slow.** Decoding 4K HEVC at 50 frames a second
  is heavy: on a small NAS processor whose graphics cannot decode the file,
  a conversion may play slower than real time even at 480p. The player
  notices the waiting and suggests a lower quality. A graphics card that
  decodes the file as well as encoding it keeps up at 1080p; whether it
  decodes 4:2:2 HEVC depends on the chip and its driver. Heavier still are
  4K 50 fps intra-frame camera formats: a 500 Mbit/s 4:2:2 10-bit H.264 (as
  XAVC-I records) and ProRes 422 HQ converted at about half real time on 4
  processor cores, with the graphics scaling and encoding. A lower quality
  does not help there: the time goes to decoding, the same at every
  quality.
- **How many at once** is filex's: by default 2 conversions on the server
  and 1 per person (Admin → Settings → Plugins → Apps). A second video in
  the player replaces your first conversion; when the server's limit is
  held by others, the player says so and offers to try again.
- **Seeking in a conversion** starts a new conversion at that point, which
  takes a moment; seeking inside what the browser already holds is
  immediate. The file as it is seeks anywhere at once. filex lets a
  conversion restart 8 times in a row and once every 4 seconds after that:
  past it, the player waits its turn.
- **A file that changes while it plays** (rewritten, replaced) is read
  again and plays on from where it was; a file deleted or moved meanwhile
  stops, and the player says so.
- **A paused conversion** ends after filex's idle time (5 minutes by
  default); pressing play opens a new one where you were.
- **Subtitles** are not carried and **one sound track** is played (the
  file's default); the details list how many subtitle tracks the file has.
- **Sound at the start:** filex lets the player's frame go full screen and
  start a video by itself. A browser that still refuses to start one with
  sound (its own autoplay rules) gets it muted, with a button that turns
  the sound on; a browser that refuses full screen gets no full screen
  button.
- **Not covered:** an app's own public pages, and files in end-to-end
  encrypted folders (the server holds only their encrypted bytes).

## Privacy

The player sends nothing anywhere. The page has no network of its own: it
plays only the streams filex opens for this app, from filex's own address,
and cannot request anything else. The conversion runs on your server, reads
the file from filex itself and writes nothing; the converted picture goes
only to the browser that asked for it. A stream's address is a credential
that ends with the session (when the player closes, after the idle time, or
at most after filex's session life, 4 hours by default).

## Build

You need **Go** (the toolchain `go.mod` pins, `go1.27.3`, is downloaded by Go
itself) and **Node.js 20 or later** for the page's tests (no packages are
installed).

```bash
bash scripts/build.sh            # tests, then dist/ui.zip and dist/plugin.wasm
bash scripts/build.sh --stamp    # also writes both hashes into filex-app.json
```

The order matters and the script keeps it: the interface bundle is built
first and its hash goes into `filex-app.json` (`ui.bundle.sha256`), because
the module **describes** the interface and filex refuses a module that
describes another one; `manifest.embed.json` is written from it (`go
generate`), then the module is built (`GOOS=wasip1 GOARCH=wasm`,
`-buildmode=c-shared`), then its hash goes in (`wasm.sha256`). The module
embeds the manifest without its `wasm` block: it cannot carry its own hash.

Both builds are reproducible: the pinned toolchain, `-trimpath`,
`-buildvcs=false`, and a bundle written by `tools/bundle` (sorted, stored, one
date, LF line ends). The release workflow builds both again at the tag and
refuses to publish unless they hash to what the manifest pins
(`go run ./tools/manifest check dist/ui.zip dist/plugin.wasm`).

### Releasing

1. Bump `version` in `filex-app.json` and write its section in
   `CHANGELOG.md` (the release's notes, which filex shows an administrator
   when it offers the update: `go run ./tools/notes <version>`).
2. `bash scripts/build.sh --stamp`.
3. Commit `filex-app.json` and `manifest.embed.json`, tag `vX.Y.Z`, push the
   tag. `.github/workflows/release.yml` attaches `plugin.wasm`, `ui.zip` and
   `filex-app.json` to the release.

## Test

```bash
bash scripts/test.sh             # gofmt, go vet, go test, the page's tests
go test ./internal/plan -run Build
npm test                         # the page's tests alone (node --test)
```

The Go tests run without the module. `internal/plan` holds every decision
(which streams, which qualities, which hardware, the filter graph and the
encoder's options), and its tests hold every conversion it can write to
filex's own rule for a conversion's options (`pluginkit/mediacmd`). The app
is tested against the fake filex of the SDK (`pluginkit/plugintest`), which
judges a stream request the way filex does: the permission, the hardware,
the options, the limits. The page's tests cover its decisions (the stream
address, the clock, which way a file is tried, what an ended session means,
whether the file as it is played) and its words in both languages.

The manifest is held to filex's install checks by `manifest_test.go`
(`plugintest.InspectManifest`, the viewer's and the streaming media's
included). filex itself is the final word: its installer's dry run reads the
three files and answers the review it would show, or the refusal:

```bash
curl -sS -X POST "$FILEX/api/admin/app-plugins?dry_run=1" \
  -H "Authorization: Bearer $ADMIN_API_KEY" \
  -F wasm=@dist/plugin.wasm -F manifest=@dist/filex-app.json -F ui=@dist/ui.zip
```

## License

MIT, BRF Tech - see [LICENSE](LICENSE). What the app is built from, and
under which terms, is in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md):
the filex SDK (MIT) and the Extism Go PDK (BSD-3-Clause). ffmpeg is not part
of this app: it is the one on your filex server.
