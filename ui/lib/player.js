/**
 * The player's decisions that need no page: the stream address with its
 * start, the clock, the names of codecs, containers and hardware, which way
 * a file is tried first, what a session that ended means, whether playing
 * the file as it is worked, and when the server is falling behind. main.js
 * draws them; test/player.test.js holds them.
 */

/** Seconds the arrow keys move. */
export const SEEK_STEP = 5;

/** The latest start a conversion may be asked for (filex: a week). */
export const MAX_START = 7 * 24 * 3600;

/** How long the page waits for the first picture of the file as it is. */
export const MEASURE_TIMEOUT_MS = 15000;

/** Stalls longer than this, in the last STALL_WINDOW_S, mean the server is behind. */
export const STALL_LIMIT_S = 6;
export const STALL_WINDOW_S = 60;

/**
 * A share link takes two calls at once (every visitor together) and answers
 * one more `busy, try again`: the page asks again this often, this long
 * apart, before it says so.
 */
export const LINK_BUSY_RETRIES = 3;
export const LINK_BUSY_WAIT_MS = 2000;

/**
 * A conversion's address starts ffmpeg 8 times in a row and once every 4
 * seconds after that; asked more often it answers 429, which the element
 * calls an error. The page keeps to it (StartLimiter).
 */
export const START_BURST = 8;
export const START_EVERY_MS = 4000;

/**
 * `start` as filex's address takes it: seconds, at most six decimals, never
 * negative, at most a week.
 */
export function formatStart(seconds) {
  let s = Number(seconds);
  if (!Number.isFinite(s) || s < 0) s = 0;
  if (s > MAX_START) s = MAX_START;
  // Rounded to a millionth, the smallest step is 0.000001, which JavaScript
  // writes without an exponent.
  return String(Math.round(s * 1e6) / 1e6);
}

/**
 * The address a conversion plays from `start` seconds: every request of it
 * starts a new ffmpeg there, and the stream's own clock starts at 0. A
 * direct session ignores `start` (the browser seeks with ranges), so it is
 * left out.
 */
export function streamUrl(url, start) {
  const s = formatStart(start);
  if (s === '0') return url;
  return `${url}${url.includes('?') ? '&' : '?'}start=${s}`;
}

/** Seconds as a clock: 4:05, 1:04:05. */
export function clock(seconds) {
  let s = Number(seconds);
  if (!Number.isFinite(s) || s < 0) s = 0;
  s = Math.floor(s);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`;
}

/** Where the video is: a conversion's clock starts at its start. */
export function position(mode, start, currentTime) {
  const t = Number(currentTime) || 0;
  return mode === 'transcode' ? (Number(start) || 0) + t : t;
}

/** A seek by delta seconds, kept inside the video. */
export function seekTarget(pos, delta, duration) {
  let target = (Number(pos) || 0) + delta;
  if (Number.isFinite(duration) && duration > 0) target = Math.min(target, Math.max(0, duration - 0.5));
  return Math.max(0, target);
}

/**
 * Whether a conversion already holds `target`: its buffered ranges (on the
 * stream's own clock, which starts at `start`) cover it. Seeking there moves
 * within what the browser has; anywhere else is a new address.
 */
export function inBuffer(target, start, ranges) {
  const rel = target - start;
  if (!(rel >= 0)) return false;
  return (ranges || []).some(([from, to]) => rel >= from && rel <= to - 0.25);
}

/** A quality's name. */
export function qualityLabel(q) {
  return `${q}p`;
}

/** The catalogue key of a hardware kind's name. */
export function hwKey(kind) {
  switch (kind) {
    case 'vaapi':
    case 'qsv':
    case 'nvenc':
      return `hw.${kind}`;
    default:
      return 'hw.none';
  }
}

/**
 * Safari's engine plays a file as it is (ProRes and 4:2:2 HEVC too, on a Mac
 * that decodes them) but not a conversion: it asks for byte ranges of a
 * stream that has no size yet. Every browser on an iPhone or an iPad runs
 * that engine, whatever its name; Chrome, Edge and Opera elsewhere say
 * Chrome, Firefox elsewhere is not WebKit at all.
 */
export function isSafari(ua) {
  const s = String(ua || '');
  return /AppleWebKit\//.test(s) && !/(Chrome|Chromium|Edg|OPR|Android)\//.test(s);
}

/**
 * The first way to play the file, from the module's probe: as it is, unless
 * no browser plays its container or (outside Safari) its picture, and a
 * conversion can be had; `none` when neither can work.
 */
export function firstStep(probe, safari) {
  const direct = Boolean(probe && probe.content_type);
  const tr = Boolean(probe && probe.transcode && probe.transcode.available);
  if (!direct) {
    if (safari) return { mode: 'none', why: 'safari' };
    return tr ? { mode: 'transcode', why: 'container' } : { mode: 'none', why: noTranscodeWhy(probe) };
  }
  if (probe.direct === 'no' && !safari && tr) return { mode: 'transcode', why: probe.direct_reason || 'video_codec' };
  return { mode: 'direct', why: '' };
}

/** What follows when the file as it is did not play (why: decode or slow). */
export function afterDirect(probe, safari, why) {
  if (safari) return { mode: 'none', why: 'safari' };
  if (probe && probe.transcode && probe.transcode.available) return { mode: 'transcode', why };
  return { mode: 'none', why: noTranscodeWhy(probe) };
}

function noTranscodeWhy(probe) {
  const r = probe && probe.transcode && probe.transcode.reason;
  switch (r) {
    case 'off':
    case 'no_encoder':
    case 'capabilities':
      return `no_transcode_${r}`;
    default:
      return 'no_transcode_ffmpeg';
  }
}

/**
 * What a session that ended means for the page: reopen it where it was
 * (idle, expired, filex restarted or forgot it), read the file again (it
 * was rewritten, replaced or removed), stop and offer to play here again
 * (the person started another video in this app), or stop (access to the
 * file or the app went away). `closed` is the page's own doing.
 */
export function endedAction(ended) {
  switch (ended) {
    case 'changed':
      return 'changed';
    case 'idle':
    case 'expired':
    case 'stopped':
    case 'not_found':
      return 'reopen';
    case 'replaced':
      return 'replaced';
    case 'access':
      return 'access';
    default:
      return 'ignore';
  }
}

/**
 * The catalogue key of a problem the module answered. On a share link a
 * busy conversion may be the link's own one (a link converts one video at a
 * time), and a link with a download limit does not stream at all.
 */
export function problemKey(problem, link = false) {
  if (link && problem === 'busy') return 'problem.link_busy';
  switch (problem) {
    case 'link_capped':
      return 'problem.link_capped';
    case 'busy':
    case 'invalid':
    case 'timeout':
    case 'unavailable':
    case 'not_found':
    case 'denied':
    case 'quality':
    case 'hw_unavailable':
    case 'not_direct':
      return `problem.${problem}`;
    case 'no_transcode':
      return 'problem.no_transcode_ffmpeg';
    case 'no_encoder':
      return 'problem.no_transcode_no_encoder';
    default:
      return 'problem.failed';
  }
}

/**
 * How often a conversion's address may start ffmpeg: START_BURST starts,
 * then one every START_EVERY_MS. `wait(now)` says how long to wait before
 * the next start (0: now), `take(now)` spends one. One per session: filex
 * counts each address on its own.
 */
export class StartLimiter {
  constructor(burst = START_BURST, everyMs = START_EVERY_MS) {
    this.burst = burst;
    this.everyMs = everyMs;
    this.reset();
  }

  reset() {
    this.tokens = this.burst;
    this.at = null;
  }

  refill(now) {
    if (this.at === null) {
      this.at = now;
      return;
    }
    const n = Math.floor((now - this.at) / this.everyMs);
    if (n > 0) {
      this.tokens = Math.min(this.burst, this.tokens + n);
      this.at += n * this.everyMs;
    }
  }

  wait(now) {
    this.refill(now);
    return this.tokens >= 1 ? 0 : Math.max(1, this.at + this.everyMs - now);
  }

  take(now) {
    this.refill(now);
    if (this.tokens < 1) return false;
    this.tokens -= 1;
    return true;
  }
}

/**
 * What a refused bridge call means on a share link, where filex says only
 * its kind and never the server's detail: `gone` (the link ended, or asks
 * for its PIN again: `unavailable`; the file is no longer the link's:
 * `not_found`), `busy` (the link has as many calls in flight as it takes:
 * ask again shortly), else `text` (the app's own sentence, which keeps its
 * words).
 */
export function linkRefusal(code, message) {
  if (code === 'unavailable' || code === 'not_found') return 'gone';
  if (code === 'failed' && /^busy\b/i.test(String(message || ''))) return 'busy';
  return 'text';
}

/**
 * Whether playing the file as it is worked, from what the element says:
 * `ok` once a picture was drawn (or, for sound alone, once it plays),
 * `fail` on an error or when the sound plays and no picture comes, `slow`
 * when nothing arrived in time, `wait` meanwhile. A browser that would not
 * start even muted (it cannot be measured) is taken at its word once it has
 * the first picture's size.
 */
export function measureVerdict(m) {
  if (m.error) return 'fail';
  if (m.hasVideo) {
    if (m.frames > 0) return 'ok';
    if (m.currentTime > 1.5) return 'fail';
  } else if (m.currentTime > 0.2) {
    return 'ok';
  }
  if (m.elapsedMs >= MEASURE_TIMEOUT_MS) {
    if (m.readyState >= 2 && (!m.hasVideo || m.width > 0)) return 'ok';
    return 'slow';
  }
  return 'wait';
}

/**
 * The time a conversion spent waiting for the server, in a sliding window:
 * more than STALL_LIMIT_S of it in STALL_WINDOW_S means the server converts
 * slower than the video plays.
 */
export class StallWatch {
  constructor(limitS = STALL_LIMIT_S, windowS = STALL_WINDOW_S) {
    this.limit = limitS * 1000;
    this.window = windowS * 1000;
    this.reset();
  }

  reset() {
    this.spans = [];
    this.since = null;
  }

  begin(now) {
    if (this.since === null) this.since = now;
  }

  end(now) {
    if (this.since === null) return;
    this.spans.push([this.since, now]);
    this.since = null;
  }

  behind(now) {
    const from = now - this.window;
    let total = 0;
    const spans = this.since === null ? this.spans : [...this.spans, [this.since, now]];
    for (const [a, b] of spans) {
      if (b <= from) continue;
      total += b - Math.max(a, from);
    }
    this.spans = this.spans.filter(([, b]) => b > from);
    return total > this.limit;
  }
}

/**
 * What the page does when StallWatch says the server is behind. A conversion
 * that tone-maps HDR on the processor drops the tone mapping ('flat': the
 * same quality, the colors untouched, every frame the graphics can give),
 * once - flat is the processor's cheapest work, and it stays so for the
 * file. Any other conversion says so and points at a lower quality
 * ('hint').
 */
export function behindAction(session, flat) {
  if (session && session.tone_map === 'processor' && !flat) return 'flat';
  return 'hint';
}

/**
 * What the page does when filex says ffmpeg was killed (`killed`) or ran out
 * of memory (`out_of_memory`). The same conversion opened again would die the
 * same way, so it is not. Out of memory, the page says so at once ({key}): a
 * lower quality is decoded the same, and decoding is what the memory goes to
 * (a 4K source is decoded in 4K for 480p too). Killed, the next lower
 * quality is tried once, when the conversion offers one ({quality}); else
 * the page says why ({key}). Any other ending is not this function's (null):
 * a broken connection is opened again from where it stopped.
 */
export function killedAction(reason, qualities, current, lowered) {
  if (reason !== 'killed' && reason !== 'out_of_memory') return null;
  if (reason === 'out_of_memory') return { key: 'problem.out_of_memory' };
  const key = 'problem.killed';
  if (lowered || !current) return { key };
  const lower = (qualities || []).filter((q) => q > 0 && q < current);
  if (!lower.length) return { key };
  return { quality: Math.max(...lower) };
}

const CONTAINERS = [
  [/mp4|^mov/, 'MP4 / QuickTime'],
  [/matroska|webm/, 'Matroska / WebM'],
  [/^mxf/, 'MXF'],
  [/^mpegts/, 'MPEG-TS'],
  [/^mpeg$|^mpegps|^vob/, 'MPEG-PS'],
  [/^avi/, 'AVI'],
  [/^asf/, 'ASF / WMV'],
  [/^flv/, 'FLV'],
  [/^ogg/, 'Ogg'],
  [/^dv/, 'DV'],
];

/** ffprobe's container name ("mov,mp4,m4a,3gp,3g2,mj2") as people say it. */
export function containerName(c) {
  const s = String(c || '').toLowerCase();
  if (!s) return '';
  for (const [re, name] of CONTAINERS) if (re.test(s)) return name;
  return s.split(',')[0].toUpperCase();
}

const CODECS = {
  h264: 'H.264',
  hevc: 'HEVC (H.265)',
  av1: 'AV1',
  vp9: 'VP9',
  vp8: 'VP8',
  prores: 'Apple ProRes',
  mpeg2video: 'MPEG-2',
  mpeg1video: 'MPEG-1',
  mpeg4: 'MPEG-4 Part 2',
  dvvideo: 'DV',
  mjpeg: 'Motion JPEG',
  dnxhd: 'Avid DNxHD / DNxHR',
  vc1: 'VC-1',
  wmv3: 'Windows Media Video 9',
  wmv2: 'Windows Media Video 8',
  theora: 'Theora',
  cfhd: 'GoPro CineForm',
  aac: 'AAC',
  mp3: 'MP3',
  mp2: 'MPEG Audio Layer II',
  ac3: 'Dolby Digital (AC-3)',
  eac3: 'Dolby Digital Plus (E-AC-3)',
  truehd: 'Dolby TrueHD',
  dts: 'DTS',
  opus: 'Opus',
  vorbis: 'Vorbis',
  flac: 'FLAC',
  alac: 'Apple Lossless',
  wmav2: 'Windows Media Audio',
  wmapro: 'Windows Media Audio Pro',
};

/** A codec's name as people say it; PCM in every depth is PCM. */
export function codecName(codec) {
  const c = String(codec || '').toLowerCase();
  if (!c) return '';
  if (c.startsWith('pcm_')) return 'PCM';
  return CODECS[c] || c.toUpperCase();
}

/** A bit rate: 12 Mbit/s, 800 kbit/s (the unit's words are the catalogue's). */
export function rateParts(kbps) {
  const k = Number(kbps) || 0;
  if (k >= 1000) return { key: 'unit.mbps', n: String(Math.round(k / 100) / 10) };
  return { key: 'unit.kbps', n: String(Math.round(k)) };
}

/** A size in bytes: 46.9 GB, 830 MB (decimal units, as storage is sold). */
export function sizeParts(bytes) {
  const b = Number(bytes) || 0;
  if (b >= 1e9) return { key: 'unit.gb', n: String(Math.round(b / 1e8) / 10) };
  if (b >= 1e6) return { key: 'unit.mb', n: String(Math.round(b / 1e6)) };
  return { key: 'unit.kb', n: String(Math.max(1, Math.round(b / 1e3))) };
}

/** A decimal number in the reader's language (46,9 in Turkish). */
export function localNumber(n, lang) {
  return lang === 'tr' ? String(n).replace('.', ',') : String(n);
}

/** A frame rate: 50, 29.97, 23.976. */
export function fpsLabel(fps) {
  const f = Number(fps) || 0;
  return String(Math.round(f * 1000) / 1000);
}
