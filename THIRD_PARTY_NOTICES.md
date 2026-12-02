# Third-party notices

The Video player is MIT-licensed (LICENSE, BRF Tech). What it is built from,
and under which terms:

## In the module (plugin.wasm)

| Component | Version | License | Used for |
|---|---|---|---|
| [filex guest SDK](https://github.com/BRF-Tech/filex) (`github.com/brf-tech/filex/backend/pkg/pluginkit`) | v0.63.0 | MIT, BRF Tech | the exports filex calls, the streaming media host functions |
| [Extism Go PDK](https://github.com/extism/go-pdk) (`github.com/extism/go-pdk`) | v1.1.3 | BSD-3-Clause, Dylibso, Inc. | the wasm ABI under the SDK |

The Go standard library (BSD-3-Clause, The Go Authors) is linked into the
module too.

## In the interface bundle (ui.zip)

| Component | Version | License | Used for |
|---|---|---|---|
| [@brftech/filex-app-ui](https://www.npmjs.com/package/@brftech/filex-app-ui) (`ui/vendor/filex-app-ui.js`, the npm package's `dist/filex-app-ui.js` as published) | 0.52.0 | MIT, BRF Tech (`ui/vendor/LICENSE`) | the bridge to filex |

The bundle carries no other code: the page is this repository's own
(`ui/`), and the browser plays the video itself.

## Not part of this app

**ffmpeg and ffprobe** read and convert the videos, but they are the ones
installed on your filex server (filex's full image carries them), run by
filex itself; this app ships no copy of either and links neither. Their
license is the one of the build on your server (LGPL-2.1-or-later, or
GPL-2.0-or-later for a build with libx264, such as Alpine's, which filex's
full image uses).
