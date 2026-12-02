/**
 * The Video player's page. filex opens it for a video (the `player` view),
 * in a sandboxed frame with no network: the page asks its module through the
 * bridge (@brftech/filex-app-ui, vendored) and plays what filex streams to
 * its <video> element, from an address only this app's streams answer.
 *
 *  1. `probe`: the module reads the file (ffprobe) and the server (what a
 *     conversion can do here), and says whether the browser is likely to
 *     play the file as it is.
 *  2. The file as it is first, measured by playing it muted: a picture
 *     arrives, or the browser fails (a camera's 4:2:2 HEVC in Chrome says
 *     it can and cannot), or nothing comes in time.
 *  3. Else a conversion: the module opens a stream that filex's ffmpeg
 *     makes while the person watches, on the graphics card when one works.
 *     The page says so, in the reader's words.
 *
 * A conversion has no byte ranges: seeking outside what the browser holds
 * is a new address (`?start=`), whose clock starts at 0 there, so the page
 * draws its own controls and shows `start + currentTime`. Every text is
 * built with textContent.
 */
import { connect } from './vendor/filex-app-ui.js';
import { pickLanguage, translator } from './lib/i18n.js';
import {
  LINK_BUSY_RETRIES,
  LINK_BUSY_WAIT_MS,
  SEEK_STEP,
  StallWatch,
  StartLimiter,
  afterDirect,
  behindAction,
  clock,
  codecName,
  containerName,
  endedAction,
  firstStep,
  fpsLabel,
  hwKey,
  inBuffer,
  isSafari,
  killedAction,
  linkRefusal,
  localNumber,
  measureVerdict,
  position,
  problemKey,
  qualityLabel,
  rateParts,
  seekTarget,
  sizeParts,
  streamUrl,
} from './lib/player.js';

const root = document.getElementById('app');
const safari = isSafari(navigator.userAgent);
// filex's frame allows full screen to an app granted ui:media-stream (0.63);
// the button is drawn only where the browser says it can, so an older frame
// or a browser that refuses it gets none.
const canFullscreen = Boolean(document.fullscreenEnabled);

let t = translator('en');
let lang = 'en';
let fx = null;
// On a share link (filex 0.63) the page plays for a visitor nobody signed
// in: each stream it opens spends one of a capped link's downloads, and the
// link converts one video at a time.
let onLink = false;

/** What the page knows and shows. */
const state = {
  phase: 'loading', // loading | outside | probing | player
  file: null,
  probe: null, // the module's probe answer
  message: null, // {key?, text?, vars?, actions: []}
  mode: '', // direct | transcode
  session: null, // the open session (the module's open answer)
  start: 0, // where a conversion's stream starts
  quality: 0, // the conversion's quality (short side)
  hwaccel: 'auto', // what a conversion asks for
  why: '', // why the page converts: '', container, video_codec, video_format, audio_codec, decode, slow
  directFailed: false,
  fellBack: false, // the graphics failed, the processor converts
  flat: false, // tone mapping failed here: HDR is converted without it
  slowFlat: false, // flat because the server could not tone-map in time
  lowered: false, // the conversion was killed and went one quality down (once)
  measuring: false,
  opening: '', // the mode of the session being opened
  parked: null, // a paused player's new place: the address is set when it plays
  dead: false, // the session ended while paused: play opens a new one at `parked`
  starting: false, // a conversion's first picture is on its way
  waiting: false,
  soundBlocked: false,
  infoOpen: false,
  stallHint: false,
  scrub: null, // the timeline's fraction while it is dragged
};

const stall = new StallWatch();
// filex lets a conversion's address start ffmpeg 8 times, then once every
// 4 seconds (429 past it): the page waits its turn instead of failing.
const starts = new StartLimiter();
let startTimer = 0;
let openSeq = 0;
let reopens = 0;
let lastAttempt = null; // {mode, at}
let pendingSeek = null; // a key seek being gathered: the target
let seekTimer = 0;
let directTime = 0; // where a direct session starts once its length is known
let hwRetried = false;
// The element still holds the stream of a session that ended while it was
// paused: what it buffered is gone with it, and its errors are its own.
let staleBuffer = false;

/** A small element builder: el('p', {class: 'x'}, 'text', child). */
function el(tag, attrs, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') node.className = v;
    else if (k === 'text') node.textContent = v;
    else node.setAttribute(k, v === true ? '' : String(v));
  }
  for (const c of children) {
    if (c === undefined || c === null || c === false) continue;
    node.append(typeof c === 'string' ? document.createTextNode(c) : c);
  }
  return node;
}

const ICONS = {
  play: 'M8 5v14l11-7z',
  pause: 'M6 5h4v14H6zM14 5h4v14h-4z',
  sound: 'M4 9v6h4l5 4V5L8 9H4zm12.5 3a4.5 4.5 0 0 0-2.5-4v8a4.5 4.5 0 0 0 2.5-4z',
  muted: 'M4 9v6h4l5 4V5L8 9H4zm12.6 3 2.7-2.7-1.4-1.4-2.7 2.7-2.7-2.7-1.4 1.4 2.7 2.7-2.7 2.7 1.4 1.4 2.7-2.7 2.7 2.7 1.4-1.4z',
  full: 'M5 5h5v2H7v3H5zm9 0h5v5h-2V7h-3zM5 14h2v3h3v2H5zm12 0h2v5h-5v-2h3z',
  unfull: 'M8 5h2v5H5V8h3zm6 0h2v3h3v2h-5zM5 14h5v5H8v-3H5zm9 0h5v2h-3v3h-2z',
  info: 'M11 10h2v7h-2zm0-3h2v2h-2zm1-5a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm0 18a8 8 0 1 1 0-16 8 8 0 0 1 0 16z',
};

function icon(name) {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  const path = document.createElementNS(ns, 'path');
  path.setAttribute('d', ICONS[name]);
  svg.append(path);
  return svg;
}

function setLanguage(locale) {
  lang = pickLanguage(locale);
  t = translator(locale);
}

// ── the page's elements, built once ────────────────────────────────────

const ui = {};

function build() {
  ui.video = el('video', { playsinline: true, preload: 'auto' });
  ui.overlay = el('div', { class: 'overlay' });
  ui.pill = el('button', { class: 'pill', type: 'button', hidden: true });
  ui.info = el('aside', { class: 'info', hidden: true });
  ui.stage = el('div', { class: 'stage' }, ui.video, ui.overlay, ui.pill, ui.info);

  ui.play = el('button', { class: 'ctl', type: 'button' });
  ui.time = el('span', { class: 'time' });
  ui.buffered = el('div', { class: 'bar-buffered' });
  ui.played = el('div', { class: 'bar-played' });
  ui.thumb = el('div', { class: 'bar-thumb' });
  ui.timeline = el('div', { class: 'timeline', role: 'slider', tabindex: '0', 'aria-valuemin': '0' },
    el('div', { class: 'bar' }, ui.buffered, ui.played), ui.thumb);
  ui.mute = el('button', { class: 'ctl', type: 'button' });
  ui.volume = el('input', { class: 'volume', type: 'range', min: '0', max: '1', step: '0.05', value: '1' });
  ui.quality = el('div', { class: 'segmented', role: 'group' });
  ui.infoButton = el('button', { class: 'ctl', type: 'button', 'aria-pressed': 'false' }, icon('info'));
  ui.full = el('button', { class: 'ctl', type: 'button', hidden: !canFullscreen });
  ui.controls = el('div', { class: 'controls' },
    ui.play, ui.time, ui.timeline, ui.mute, ui.volume, ui.quality, ui.infoButton, ui.full);
  ui.notice = el('div', { class: 'notice', 'aria-live': 'polite' });
  ui.player = el('div', { class: 'player' }, ui.stage, ui.controls, ui.notice);
  root.replaceChildren(ui.player);

  const v = ui.video;
  v.addEventListener('loadedmetadata', () => {
    if (state.mode === 'direct' && directTime > 0) {
      v.currentTime = directTime;
      directTime = 0;
    }
  });
  v.addEventListener('playing', () => {
    reopens = 0;
    state.starting = false;
    state.waiting = false;
    stall.end(Date.now());
    paint();
  });
  v.addEventListener('waiting', () => {
    state.waiting = true;
    if (state.mode === 'transcode' && !state.starting) stall.begin(Date.now());
    paintOverlay();
  });
  v.addEventListener('play', paintControls);
  v.addEventListener('pause', () => {
    stall.end(Date.now());
    paint();
  });
  v.addEventListener('volumechange', paintControls);
  v.addEventListener('timeupdate', () => {
    if (state.mode === 'transcode' && !state.stallHint && stall.behind(Date.now())) {
      if (behindAction(state.session, state.flat) === 'flat') {
        // Too slow to tone-map: the same quality, untouched, from here.
        state.flat = true;
        state.slowFlat = true;
        stall.reset();
        void openSession('transcode', here());
        return;
      }
      state.stallHint = true;
      paintNotice();
    }
    paintTime();
  });
  v.addEventListener('progress', paintTime);
  v.addEventListener('durationchange', paintTime);
  v.addEventListener('error', () => {
    onVideoError();
  });
  // A conversion whose ffmpeg stopped early ends its stream early: the
  // browser calls that the end. Its state says why.
  v.addEventListener('ended', () => {
    const dur = duration();
    if (state.mode === 'transcode' && dur > 0 && position(state.mode, state.start, v.currentTime) < dur - 3) onVideoError(true);
  });

  ui.stage.addEventListener('click', (e) => {
    if (e.target === ui.video || e.target === ui.overlay) togglePlay();
  });
  ui.stage.addEventListener('dblclick', (e) => {
    if (e.target === ui.video) toggleFullscreen();
  });
  ui.play.addEventListener('click', togglePlay);
  ui.mute.addEventListener('click', toggleMute);
  ui.volume.addEventListener('input', () => {
    v.volume = Number(ui.volume.value);
    v.muted = v.volume === 0;
    if (!v.muted) state.soundBlocked = false;
    paintControls();
  });
  ui.pill.addEventListener('click', () => {
    v.muted = false;
    state.soundBlocked = false;
    if (v.paused) playNow();
    paint();
  });
  ui.infoButton.addEventListener('click', () => {
    state.infoOpen = !state.infoOpen;
    paintInfo();
    paintControls();
  });
  ui.full.addEventListener('click', toggleFullscreen);
  document.addEventListener('fullscreenchange', paintControls);

  ui.timeline.addEventListener('pointerdown', (e) => {
    if (!(duration() > 0) || !state.session) return;
    ui.timeline.setPointerCapture(e.pointerId);
    state.scrub = fractionAt(e);
    paintTime();
  });
  ui.timeline.addEventListener('pointermove', (e) => {
    if (state.scrub === null) return;
    state.scrub = fractionAt(e);
    paintTime();
  });
  const release = (e) => {
    if (state.scrub === null) return;
    const f = fractionAt(e);
    state.scrub = null;
    seekTo(f * duration());
  };
  ui.timeline.addEventListener('pointerup', release);
  ui.timeline.addEventListener('pointercancel', () => {
    state.scrub = null;
    paintTime();
  });

  document.addEventListener('keydown', onKey);
}

function fractionAt(e) {
  const r = ui.timeline.getBoundingClientRect();
  return r.width > 0 ? Math.min(1, Math.max(0, (e.clientX - r.left) / r.width)) : 0;
}

function onKey(e) {
  if (e.ctrlKey || e.metaKey || e.altKey || state.phase !== 'player' || state.message) return;
  const target = e.target;
  const tag = target && target.tagName;
  switch (e.key) {
    case ' ':
      // A focused button answers Space itself.
      if (tag === 'BUTTON' || tag === 'INPUT') return;
      e.preventDefault();
      togglePlay();
      break;
    case 'ArrowLeft':
    case 'ArrowRight':
      if (target === ui.volume) return;
      e.preventDefault();
      stepSeek(e.key === 'ArrowLeft' ? -SEEK_STEP : SEEK_STEP);
      break;
    case 'f':
    case 'F':
      toggleFullscreen();
      break;
    case 'm':
    case 'M':
      toggleMute();
      break;
    default:
  }
}

// ── painting ───────────────────────────────────────────────────────────

function paint() {
  paintOverlay();
  paintControls();
  paintTime();
  paintNotice();
  paintInfo();
}

function msgText(m) {
  return m.text || t(m.key, m.vars);
}

function paintOverlay() {
  const o = ui.overlay;
  o.replaceChildren();
  o.className = 'overlay';
  const v = ui.video;
  if (state.message) {
    o.classList.add('has-card');
    const card = el('div', { class: 'card', role: 'alert' }, el('p', { text: msgText(state.message) }));
    const actions = state.message.actions || [];
    if (actions.length) {
      const row = el('div', { class: 'card-actions' });
      for (const a of actions) {
        const b = el('button', { type: 'button', class: a === actions[0] ? 'primary' : '', text: t(`action.${a}`) });
        b.addEventListener('click', (e) => {
          e.stopPropagation();
          runAction(a);
        });
        row.append(b);
      }
      card.append(row);
    }
    o.append(card);
    return;
  }
  let label = '';
  if (state.phase === 'loading' || state.phase === 'probing') label = t('state.loading');
  else if (state.measuring) label = t('state.checking');
  else if (state.opening === 'transcode' || state.starting) label = t('state.starting');
  else if (state.opening) label = t('state.loading');
  if (label || (state.waiting && !v.paused)) {
    o.classList.add('busy');
    o.append(el('div', { class: 'spinner', 'aria-hidden': 'true' }));
    if (label) o.append(el('p', { class: 'busy-label', text: label }));
    return;
  }
  if (state.session && v.paused && !v.ended) {
    const big = el('button', { type: 'button', class: 'big-play', 'aria-label': t('control.play') }, icon('play'));
    big.addEventListener('click', (e) => {
      e.stopPropagation();
      togglePlay();
    });
    o.append(big);
  }
}

function paintControls() {
  const v = ui.video;
  const live = state.phase === 'player' && Boolean(state.session) && !state.message;
  ui.controls.hidden = state.phase !== 'player';
  for (const b of [ui.play, ui.mute, ui.volume]) b.toggleAttribute('disabled', !live);
  ui.timeline.setAttribute('aria-disabled', String(!live));
  const paused = v.paused || v.ended;
  ui.play.replaceChildren(icon(paused ? 'play' : 'pause'));
  ui.play.setAttribute('aria-label', t(paused ? 'control.play' : 'control.pause'));
  ui.play.title = ui.play.getAttribute('aria-label');
  const silent = v.muted || v.volume === 0;
  ui.mute.replaceChildren(icon(silent ? 'muted' : 'sound'));
  ui.mute.setAttribute('aria-label', t(silent ? 'control.unmute' : 'control.mute'));
  ui.mute.title = ui.mute.getAttribute('aria-label');
  ui.volume.value = String(v.muted ? 0 : v.volume);
  ui.volume.setAttribute('aria-label', t('control.volume'));
  ui.timeline.setAttribute('aria-label', t('control.position'));
  ui.infoButton.setAttribute('aria-label', t('control.info'));
  ui.infoButton.title = t('control.info');
  ui.infoButton.setAttribute('aria-pressed', String(state.infoOpen));
  const isFull = Boolean(document.fullscreenElement);
  ui.full.replaceChildren(icon(isFull ? 'unfull' : 'full'));
  ui.full.setAttribute('aria-label', t(isFull ? 'control.exit_fullscreen' : 'control.fullscreen'));
  ui.full.title = ui.full.getAttribute('aria-label');
  ui.pill.hidden = !state.soundBlocked || Boolean(state.message);
  ui.pill.textContent = t('notice.sound_off');
  paintQuality();
}

/**
 * The quality switch: Original, then the qualities a conversion offers. It
 * is built again only when what it shows changes, so a focused button keeps
 * its focus while the video plays.
 */
let qualityShown = '';

function paintQuality() {
  const g = ui.quality;
  const p = state.probe;
  const shown = JSON.stringify([lang, state.phase, Boolean(p), state.mode, state.quality, state.directFailed, state.opening, Boolean(state.session)]);
  if (shown === qualityShown) return;
  qualityShown = shown;
  g.replaceChildren();
  g.setAttribute('aria-label', t('control.quality'));
  if (state.phase !== 'player' || !p) return;
  const tr = p.transcode || {};
  const options = [];
  if (p.content_type) {
    options.push({ id: 'original', label: t('quality.original'), disabled: state.directFailed, title: state.directFailed ? t('quality.original_failed') : '' });
  }
  if (tr.available && !safari) {
    const qs = tr.qualities && tr.qualities.length ? tr.qualities : [0];
    for (const q of qs) options.push({ id: String(q), label: q ? qualityLabel(q) : t('quality.converted'), disabled: false, title: '' });
  }
  if (options.length < 2) return;
  const current = state.mode === 'direct' ? 'original' : String(state.quality || 0);
  for (const o of options) {
    const b = el('button', {
      type: 'button',
      class: 'seg',
      'aria-pressed': String(o.id === current && Boolean(state.session)),
      disabled: Boolean(o.disabled || state.opening),
      title: o.title || null,
      text: o.label,
    });
    b.addEventListener('click', () => chooseQuality(o.id));
    g.append(b);
  }
}

function duration() {
  const src = state.probe && state.probe.source;
  if (src && src.duration_s > 0) return src.duration_s;
  const d = ui.video.duration;
  return state.mode === 'direct' && Number.isFinite(d) ? d : NaN;
}

function ranges(tr) {
  const out = [];
  for (let i = 0; i < tr.length; i++) out.push([tr.start(i), tr.end(i)]);
  return out;
}

function paintTime() {
  const v = ui.video;
  const dur = duration();
  const known = Number.isFinite(dur) && dur > 0;
  let pos = position(state.mode, state.start, v.currentTime);
  if (state.parked !== null) pos = state.parked;
  if (pendingSeek !== null) pos = pendingSeek;
  if (state.scrub !== null && known) pos = state.scrub * dur;
  ui.time.textContent = known ? `${clock(pos)} / ${clock(dur)}` : clock(pos);
  const frac = known ? Math.min(1, pos / dur) : 0;
  ui.played.style.width = `${frac * 100}%`;
  ui.thumb.style.left = `${frac * 100}%`;
  let ahead = 0;
  const offset = state.mode === 'transcode' ? state.start : 0;
  for (const [from, to] of staleBuffer ? [] : ranges(v.buffered)) {
    if (v.currentTime >= from - 0.5 && v.currentTime <= to) ahead = offset + to;
  }
  ui.buffered.style.width = known ? `${Math.min(1, ahead / dur) * 100}%` : '0%';
  ui.timeline.setAttribute('aria-valuemax', known ? String(Math.round(dur)) : '0');
  ui.timeline.setAttribute('aria-valuenow', String(Math.round(pos)));
  ui.timeline.setAttribute('aria-valuetext', ui.time.textContent);
}

function hwName(kind) {
  return t(hwKey(kind));
}

function paintNotice() {
  const n = ui.notice;
  n.replaceChildren();
  if (state.phase !== 'player' || state.message || !state.session) return;
  const lines = [];
  const s = state.session;
  if (state.mode === 'direct') {
    lines.push(t('notice.direct'));
  } else {
    const vars = { quality: s.quality ? qualityLabel(s.quality) : t('quality.converted'), hw: hwName(s.hwaccel) };
    const key = {
      decode: 'notice.switched',
      slow: 'notice.switched_slow',
      container: 'notice.container',
      video_codec: 'notice.codec',
      video_format: 'notice.codec',
      audio_codec: 'notice.codec',
    }[state.why] || 'notice.transcode';
    lines.push(t(key, vars));
    if (state.fellBack) lines.push(t('notice.fallback'));
    else if (s.forced === 'rotation') lines.push(t('notice.rotation'));
    if (state.stallHint) {
      const tr = state.probe.transcode;
      const lower = (tr.qualities || []).some((q) => q < (s.quality || 0));
      lines.push(t(lower ? 'notice.stall' : 'notice.stall_lowest'));
    }
    if (state.lowered) lines.push(t('notice.lower_killed', vars));
  }
  // HDR is tone-mapped to SDR; converted flat (the last try), it is pale.
  if (state.probe.hdr && state.mode === 'transcode' && !s.tone_map) lines.push(t(state.slowFlat ? 'notice.hdr_slow' : 'notice.hdr'));
  for (const l of lines) n.append(el('p', { text: l }));
}

function paintInfo() {
  const box = ui.info;
  box.hidden = !state.infoOpen || state.phase !== 'player';
  if (box.hidden) return;
  box.replaceChildren(el('h2', { text: t('info.title') }));
  const dl = el('dl');
  const row = (label, value) => {
    if (value === '' || value === undefined || value === null) return;
    dl.append(el('dt', { text: label }), el('dd', { text: String(value) }));
  };
  const f = state.file || {};
  const p = state.probe || {};
  const src = p.source || null;
  row(t('fact.file'), f.name);
  if (f.size > 0) {
    const sz = sizeParts(f.size);
    row(t('fact.size'), t(sz.key, { n: localNumber(sz.n, lang) }));
  }
  const dur = duration();
  if (dur > 0) row(t('fact.length'), clock(dur));
  if (src) {
    row(t('fact.container'), containerName(src.container));
    const vid = src.video;
    if (vid) {
      const name = [codecName(vid.codec), vid.profile].filter(Boolean).join(' ');
      const parts = [name];
      if (vid.width && vid.height) parts.push(`${vid.width} × ${vid.height}`);
      if (vid.fps) parts.push(t('unit.fps', { n: localNumber(fpsLabel(vid.fps), lang) }));
      row(t('fact.picture'), parts.join(', '));
      const fmt = [];
      if (vid.chroma) fmt.push(vid.chroma);
      if (vid.bit_depth) fmt.push(t('unit.bits', { n: vid.bit_depth }));
      if (vid.field_order && vid.field_order !== 'progressive') fmt.push(t('fact.interlaced'));
      if (p.hdr) fmt.push('HDR');
      row(t('fact.format'), fmt.join(', '));
      if (vid.rotation) row(t('fact.rotation'), t('unit.degrees', { n: vid.rotation }));
    }
    const aud = src.audio;
    if (aud) {
      const parts = [codecName(aud.codec)];
      if (aud.channels) parts.push(t('unit.channels', { n: aud.channels }));
      if (aud.sample_rate) parts.push(t('unit.khz', { n: localNumber(Math.round(aud.sample_rate / 100) / 10, lang) }));
      row(t('fact.sound'), parts.join(', '));
    } else {
      row(t('fact.sound'), t('fact.no_sound'));
    }
    if (src.subtitles > 0) row(t('fact.subtitles'), t('fact.subtitles_value', { n: src.subtitles }));
  } else if (p.problem) {
    row(t('fact.probe'), t(p.problem === 'probe_unavailable' ? 'fact.probe_unavailable' : 'fact.probe_failed'));
  }
  const s = state.session;
  if (s && state.mode === 'direct') {
    row(t('fact.playing'), t('playback.direct'));
  } else if (s) {
    const rate = rateParts(s.kbps);
    // A file with no picture is converted to its sound alone.
    const parts = s.quality ? [s.width && s.height ? `${s.width} × ${s.height}` : qualityLabel(s.quality), 'H.264'] : ['AAC'];
    if (s.kbps) parts.push(t(rate.key, { n: localNumber(rate.n, lang) }));
    if (s.tone_map) parts.push(t('fact.tone_mapped'));
    row(t('fact.playing'), t('playback.transcode', { what: parts.join(', '), hw: hwName(s.hwaccel) }));
  }
  const tr = p.transcode;
  if (tr && tr.available && tr.limits && tr.limits.max_transcodes > 0) {
    row(t('fact.server'), t('fact.server_value', { n: tr.limits.max_transcodes, kinds: (tr.kinds || []).map(hwName).join(', ') }));
  }
  box.append(dl);
}

// ── sessions ───────────────────────────────────────────────────────────

/**
 * The module's answer, or what to say about its refusal (`msg`). On a share
 * link a crowded link is asked again, and a link that ended is `gone`.
 */
async function callModule(method, params) {
  for (let attempt = 0; ; attempt++) {
    try {
      return { ok: true, value: await fx.call(method, params) };
    } catch (e) {
      const text = e && e.message ? String(e.message) : String(e);
      const kind = onLink ? linkRefusal(e && e.code, text) : 'text';
      if (kind === 'busy' && attempt < LINK_BUSY_RETRIES) {
        await new Promise((resolve) => setTimeout(resolve, LINK_BUSY_WAIT_MS));
        continue;
      }
      if (kind === 'busy') return { ok: false, msg: { key: 'problem.link_crowded' } };
      if (kind === 'gone') return { ok: false, gone: true, msg: { key: 'problem.link_gone' } };
      return { ok: false, msg: { text } };
    }
  }
}

/** A refused call's message, with a retry unless the link is gone. */
function refusal(r) {
  return { ...r.msg, actions: r.gone ? [] : ['retry'] };
}

function showMessage(m) {
  clearTimeout(startTimer);
  state.message = { actions: [], ...m };
  state.opening = '';
  state.starting = false;
  state.measuring = false;
  ui.video.pause();
  paint();
}

function clearMessage() {
  state.message = null;
}

/**
 * Opens a session of mode and plays it from `at` seconds. A newer open makes
 * an older one's answer moot; the session it replaces is closed once the new
 * one is open, so a conversion does not hold its place until it is idle.
 */
async function openSession(mode, at) {
  const seq = ++openSeq;
  lastAttempt = { mode, at };
  clearMessage();
  state.opening = mode;
  paint();
  // On a link the old session is closed first, as filex asks there; the
  // element lets go of its stream before, so its end is no error.
  if (onLink && state.session) {
    const gone = state.session;
    state.session = null;
    detach();
    await callModule('close', { session: gone.session });
    if (seq !== openSeq) return false;
  }
  const params = { mode };
  if (mode === 'transcode') {
    if (state.quality) params.quality = state.quality;
    params.hwaccel = state.hwaccel;
    if (state.flat) params.flat = true;
  }
  if (state.probe && state.probe.source) params.source = state.probe.source;
  const r = await callModule('open', params);
  if (seq !== openSeq) return false;
  state.opening = '';
  if (!r.ok) {
    showMessage(refusal(r));
    return false;
  }
  const a = r.value || {};
  if (a.problem) {
    await openProblem(mode, a, at);
    return false;
  }
  const old = state.session;
  state.session = a;
  state.mode = mode;
  if (mode === 'transcode' && a.quality) state.quality = a.quality;
  load(at);
  if (old && old.session !== a.session) callModule('close', { session: old.session });
  paint();
  return true;
}

async function openProblem(mode, a, at) {
  const tr = (state.probe && state.probe.transcode) || {};
  switch (a.problem) {
    case 'busy': {
      const actions = ['retry'];
      if (mode === 'transcode' && state.probe.content_type && !state.directFailed) actions.push('original');
      // On a link a conversion is the link's one at a time; a session of
      // the file as it is is held by the link's many visitors.
      const key = onLink && mode !== 'transcode' ? 'problem.link_crowded' : problemKey('busy', onLink);
      showMessage({ key, vars: { n: (tr.limits && tr.limits.max_transcodes) || 1 }, actions });
      return;
    }
    case 'link_capped':
      // A link with a download limit does not stream: the page's own
      // Download button is the way, and nothing was spent.
      showMessage({ key: 'problem.link_capped' });
      return;
    case 'unavailable':
      // Links get half of the server's conversions; on a server that runs
      // one at a time they get none. The file as it is may still play.
      if (onLink && mode === 'transcode') {
        const actions = state.probe.content_type && !state.directFailed ? ['original', 'retry'] : ['retry'];
        showMessage({ key: 'problem.link_no_transcode', actions });
        return;
      }
      break;
    case 'quality':
      // The probe's qualities and the module's disagree: take its default.
      if (state.quality && state.quality !== tr.default_quality) {
        state.quality = 0;
        await openSession(mode, at);
        return;
      }
      break;
    case 'not_direct':
      if (tr.available && !safari) {
        state.directFailed = true;
        state.measuring = false;
        state.why = 'container';
        await openSession('transcode', at);
        return;
      }
      break;
    case 'hw_unavailable':
      // The graphics stopped working since the probe: auto chooses again.
      if (!hwRetried) {
        hwRetried = true;
        state.hwaccel = 'auto';
        await openSession(mode, at);
        return;
      }
      break;
    default:
  }
  if (a.detail) console.warn('[video] open:', a.problem, a.detail);
  showMessage({ key: problemKey(a.problem, onLink), actions: ['retry'] });
}

/** Points the element at the session, from `at` seconds, and plays. */
function load(at) {
  const v = ui.video;
  clearTimeout(startTimer);
  starts.reset();
  stall.reset();
  state.stallHint = false;
  state.waiting = false;
  state.parked = null;
  state.dead = false;
  staleBuffer = false;
  const from = at > 0 ? at : 0;
  if (state.mode === 'direct') {
    state.start = 0;
    state.starting = false;
    directTime = from;
    v.src = state.session.url;
  } else {
    state.start = from;
    state.starting = true;
    setStart(from);
    return;
  }
  if (!state.measuring) playNow();
}

/**
 * Points the element at the conversion from `to` seconds and plays, when
 * filex's restart limit allows it; meanwhile the spinner says it starts.
 */
function setStart(to) {
  clearTimeout(startTimer);
  const wait = starts.wait(Date.now());
  if (wait > 0) {
    const session = state.session;
    startTimer = setTimeout(() => {
      if (state.session === session && !state.message) setStart(to);
    }, wait);
    return;
  }
  starts.take(Date.now());
  ui.video.src = streamUrl(state.session.url, to);
  playNow();
}

/** Lets the element go of its stream without an error. */
function detach() {
  const v = ui.video;
  clearTimeout(startTimer);
  v.pause();
  v.removeAttribute('src');
  v.load();
}

/**
 * Where the player is: a key seek being gathered, a place waiting for
 * play, or the element's clock.
 */
function here() {
  if (pendingSeek !== null) return pendingSeek;
  if (state.parked !== null) return state.parked;
  return position(state.mode, state.start, ui.video.currentTime);
}

/**
 * The session ended while the player was paused: nothing is opened until
 * the person plays (on a link each open spends a download), and the place
 * is kept.
 */
function reopenLater(at) {
  state.parked = at;
  state.dead = true;
  staleBuffer = true;
  state.starting = false;
  state.waiting = false;
  stall.reset();
  paint();
}

/**
 * Plays, with sound when the browser lets a frame start sound by itself;
 * else muted, with a button that turns the sound on.
 */
async function playNow() {
  const v = ui.video;
  try {
    await v.play();
  } catch (e) {
    // AbortError: a newer address replaced this one, which plays instead.
    if (e && e.name === 'NotAllowedError') {
      let started = false;
      if (!v.muted) {
        v.muted = true;
        state.soundBlocked = true;
        try {
          await v.play();
          started = true;
        } catch {
          /* not even muted */
        }
      }
      // Not playing: the big play button takes over from the spinner.
      if (!started) state.starting = false;
    }
  }
  paint();
}

/**
 * Plays the file as it is, muted, until a picture comes or the browser
 * gives up (measureVerdict), then starts over with sound - or converts.
 */
async function tryDirect() {
  state.measuring = true;
  paint();
  const ok = await openSession('direct', 0);
  if (!ok) {
    state.measuring = false;
    paint();
    return;
  }
  const verdict = await measure();
  state.measuring = false;
  const v = ui.video;
  if (verdict === 'ok') {
    v.pause();
    if (v.currentTime > 0) v.currentTime = 0;
    v.muted = false;
    await playNow();
    return;
  }
  state.directFailed = true;
  const next = afterDirect(state.probe, safari, verdict === 'slow' ? 'slow' : 'decode');
  if (next.mode === 'transcode') {
    state.why = next.why;
    await openSession('transcode', 0);
  } else {
    showMessage({ key: `problem.${next.why}` });
  }
}

function measure() {
  const v = ui.video;
  const src = state.probe && state.probe.source;
  const hasVideo = !src || Boolean(src.video);
  return new Promise((resolve) => {
    const begun = performance.now();
    let frames = 0;
    let error = false;
    let done = false;
    const onFrame = () => {
      frames++;
      check();
    };
    if (typeof v.requestVideoFrameCallback === 'function') v.requestVideoFrameCallback(onFrame);
    const onError = () => {
      error = true;
      check();
    };
    const timer = setInterval(check, 250);
    v.addEventListener('error', onError);
    v.addEventListener('timeupdate', check);
    v.muted = true;
    v.play().catch((e) => {
      if (e && e.name === 'NotSupportedError') onError();
    });
    function check() {
      if (done) return;
      let f = frames;
      if (!f && typeof v.getVideoPlaybackQuality === 'function') f = v.getVideoPlaybackQuality().totalVideoFrames;
      const verdict = measureVerdict({
        error,
        hasVideo,
        frames: f,
        currentTime: v.currentTime,
        readyState: v.readyState,
        width: v.videoWidth,
        elapsedMs: performance.now() - begun,
      });
      if (verdict === 'wait') return;
      done = true;
      clearInterval(timer);
      v.removeEventListener('error', onError);
      v.removeEventListener('timeupdate', check);
      resolve(verdict);
    }
  });
}

/**
 * The element failed. The session's state says why: it ended (reopen it,
 * or say why not), the browser cannot play the file as it is (convert it),
 * or the conversion failed (try the processor once, else say so).
 */
async function onVideoError(playing = false) {
  // While stale, what fails is the ended session's stream: play opens anew.
  if (state.measuring || !state.session || state.message || staleBuffer) return;
  const v = ui.video;
  const at = here();
  // A session that ended while the player was paused (idle) is opened again
  // when the person plays, not before.
  const wasPlaying = playing || !v.paused || state.starting;
  const networkError = Boolean(v.error && v.error.code === 2);
  const session = state.session;
  const r = await callModule('state', { session: session.session });
  if (session !== state.session) return;
  if (!r.ok && r.gone) {
    showMessage(refusal(r));
    return;
  }
  const st = r.ok ? r.value || {} : { problem: 'failed' };
  const ended = st.problem === 'not_found' ? 'not_found' : st.open === false ? st.ended : '';
  if (ended) {
    switch (endedAction(ended)) {
      case 'reopen':
        if (!wasPlaying) {
          reopenLater(at);
        } else if (reopens < 3) {
          reopens++;
          await openSession(state.mode, at);
        } else {
          showMessage({ key: 'problem.failed', actions: ['retry'] });
        }
        return;
      case 'replaced':
        showMessage({ key: 'problem.replaced', actions: ['play_here'] });
        return;
      case 'changed':
        await fileChanged(at, wasPlaying);
        return;
      case 'access':
        // On a link: expired, its PIN changed, revoked. Opening again
        // would be refused.
        showMessage({ key: onLink ? 'problem.link_access' : 'problem.access' });
        return;
      default:
        return;
    }
  }
  if (st.problem) {
    showMessage({ key: problemKey(st.problem, onLink), actions: ['retry'] });
    return;
  }
  // From here the session is open: its address is read again rather than a
  // new session opened (which on a share link spends a download).
  if (state.mode === 'direct' && networkError) {
    // The connection broke, the file is fine: play on from here.
    if (reopens < 3) {
      reopens++;
      directTime = at;
      v.src = session.url;
      if (wasPlaying) playNow();
      return;
    }
    showMessage({ key: 'problem.failed', actions: ['retry'] });
    return;
  }
  if (state.mode === 'direct') {
    state.directFailed = true;
    const next = afterDirect(state.probe, safari, 'decode');
    if (next.mode === 'transcode') {
      state.why = 'decode';
      await openSession('transcode', at);
    } else {
      showMessage({ key: `problem.${next.why}` });
    }
    return;
  }
  if (st.stderr) console.warn('[video] ffmpeg:', st.stderr);
  const exit = typeof st.last_exit === 'number' ? st.last_exit : null;
  // ffmpeg finished: the video ended where filex's probe did not expect it.
  if (exit === 0) return;
  // ffmpeg was killed or ran out of memory: the same conversion again would
  // die the same way. Out of memory, say so; killed, one quality lower, once,
  // if there is one, else say so.
  const killed = killedAction(st.exit_reason, (state.probe.transcode || {}).qualities, state.quality || session.quality || 0, Boolean(state.lowered));
  if (killed) {
    if (killed.quality) {
      state.lowered = true;
      state.quality = killed.quality;
      await openSession('transcode', at);
      return;
    }
    showMessage({ key: killed.key, actions: ['retry'] });
    return;
  }
  if (exit === null || exit === -1) {
    // filex stopped it (the connection broke): play on from here, with a
    // new address of the same session (a paused player sets it at play).
    if (reopens < 3) {
      reopens++;
      state.parked = at;
      if (wasPlaying) {
        resumeParked();
      } else {
        staleBuffer = true;
        paint();
      }
      return;
    }
  } else {
    const tr = state.probe.transcode;
    if (!state.fellBack && session.hwaccel && session.hwaccel !== 'none' && (tr.kinds || []).includes('none')) {
      state.fellBack = true;
      state.hwaccel = 'none';
      if (tr.software_quality && state.quality > tr.software_quality) state.quality = tr.software_quality;
      await openSession('transcode', at);
      return;
    }
    // Tone mapping failed too (an ffmpeg without zimg, a driver without
    // HDR): the HDR picture is converted flat, pale, and the page says so.
    if (state.probe.hdr && !state.flat) {
      state.flat = true;
      state.slowFlat = false;
      await openSession('transcode', at);
      return;
    }
  }
  showMessage({ key: 'problem.convert_failed', actions: ['retry'] });
}

/**
 * The file was rewritten, replaced or removed while it played (`changed`):
 * read it again; gone, say so; else play the new one from the same place
 * (or near its end, if it is shorter now), the way it was playing.
 */
async function fileChanged(at, wasPlaying) {
  const r = await callModule('probe');
  if (!r.ok) {
    showMessage(refusal(r));
    return;
  }
  const p = r.value || {};
  if (p.problem === 'not_found' || p.problem === 'denied') {
    showMessage({ key: 'problem.changed_gone' });
    return;
  }
  state.probe = p;
  state.directFailed = false;
  state.fellBack = false;
  state.flat = false;
  state.slowFlat = false;
  state.lowered = false;
  state.hwaccel = 'auto';
  hwRetried = false;
  const tr = p.transcode || {};
  if (!(tr.qualities || []).includes(state.quality)) state.quality = tr.default_quality || 0;
  const dur = duration();
  const from = dur > 0 ? Math.min(at, Math.max(0, dur - 1)) : at;
  let mode = '';
  if (state.mode === 'direct' && p.content_type) mode = 'direct';
  else if (tr.available && !safari) mode = 'transcode';
  if (!mode) {
    startPlaying();
    return;
  }
  state.mode = mode;
  if (wasPlaying) await openSession(mode, from);
  else reopenLater(from);
}

function runAction(a) {
  const at = state.session ? here() : 0;
  switch (a) {
    case 'retry':
      if (!state.probe) {
        begin();
      } else if (lastAttempt) {
        reopens = 0;
        openSession(lastAttempt.mode, lastAttempt.at);
      } else {
        clearMessage();
        startPlaying();
      }
      break;
    case 'play_here':
      reopens = 0;
      openSession(state.mode || 'transcode', at);
      break;
    case 'original':
      state.why = '';
      openSession('direct', at);
      break;
    default:
  }
}

function chooseQuality(id) {
  const at = state.session ? here() : 0;
  if (id === 'original') {
    if (state.mode === 'direct' || state.directFailed) return;
    state.why = '';
    openSession('direct', at);
    return;
  }
  const q = Number(id) || 0;
  if (state.mode === 'transcode' && q === state.quality && state.session) return;
  state.quality = q;
  state.lowered = false;
  if (state.mode === 'direct') state.why = '';
  openSession('transcode', at);
}

// ── playing ────────────────────────────────────────────────────────────

function togglePlay() {
  const v = ui.video;
  if (!state.session || state.message) return;
  if (v.paused || v.ended) {
    if (state.dead) {
      reopens = 0;
      openSession(state.mode, here());
      return;
    }
    if (state.parked !== null) {
      resumeParked();
      return;
    }
    if (v.ended) seekTo(0);
    playNow();
  } else {
    v.pause();
  }
}

function toggleMute() {
  const v = ui.video;
  v.muted = !v.muted;
  if (!v.muted) {
    state.soundBlocked = false;
    if (v.volume === 0) v.volume = 1;
  }
  paintControls();
}

function toggleFullscreen() {
  if (!canFullscreen) return;
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  else ui.player.requestFullscreen().catch(() => {});
}

/** The arrow keys: gathered for a moment, so five presses are one address. */
function stepSeek(delta) {
  if (!state.session) return;
  pendingSeek = seekTarget(here(), delta, duration());
  paintTime();
  clearTimeout(seekTimer);
  seekTimer = setTimeout(() => {
    const target = pendingSeek;
    pendingSeek = null;
    seekTo(target);
  }, state.mode === 'transcode' ? 350 : 0);
}

/**
 * Seeks to `target` seconds: in the file itself (direct), within what the
 * browser holds of a conversion, else with a new address that starts there.
 * A paused conversion only remembers the place: an address the browser
 * reads starts an ffmpeg, so the new one is set when the person plays.
 */
function seekTo(target) {
  const v = ui.video;
  if (!state.session) return;
  const to = seekTarget(target, 0, duration());
  if (state.dead) {
    state.parked = to;
    paint();
    return;
  }
  if (state.mode === 'direct') {
    v.currentTime = to;
    paintTime();
    return;
  }
  if (!staleBuffer && inBuffer(to, state.start, ranges(v.buffered))) {
    state.parked = null;
    v.currentTime = to - state.start;
    paintTime();
    return;
  }
  if (v.paused && !v.ended) {
    state.parked = to;
    paint();
    return;
  }
  state.parked = to;
  resumeParked();
}

/** Plays a conversion from its remembered place, with a new address. */
function resumeParked() {
  const v = ui.video;
  const to = state.parked;
  state.parked = null;
  staleBuffer = false;
  state.start = to;
  state.starting = true;
  state.waiting = false;
  stall.reset();
  v.pause();
  setStart(to);
  paint();
}

// ── start ──────────────────────────────────────────────────────────────

async function begin() {
  clearMessage();
  state.phase = 'probing';
  paint();
  const r = await callModule('probe');
  if (!r.ok) {
    showMessage(refusal(r));
    return;
  }
  state.probe = r.value || {};
  const tr = state.probe.transcode || {};
  state.quality = tr.default_quality || 0;
  state.phase = 'player';
  if (state.probe.detail) console.info('[video] probe:', state.probe.problem, state.probe.detail);
  startPlaying();
}

function startPlaying() {
  const p = state.probe;
  const step = firstStep(p, safari);
  if (step.mode === 'direct') {
    tryDirect();
    return;
  }
  if (step.mode === 'transcode') {
    state.why = step.why;
    openSession('transcode', 0);
    return;
  }
  const failed = p.problem && p.problem !== 'probe_unavailable';
  showMessage({ key: failed ? problemKey(p.problem, onLink) : `problem.${step.why}` });
}

async function start() {
  build();
  paint();
  try {
    fx = await connect();
  } catch {
    state.phase = 'outside';
    showMessage({ key: 'app.outside' });
    return;
  }
  setLanguage(fx.session.locale);
  onLink = Boolean(fx.session.link);
  fx.on('locale', (d) => {
    setLanguage(d && d.locale);
    document.title = title();
    paint();
  });
  state.file = (fx.session.files || [])[0] || null;
  document.title = title();
  if (!state.file) {
    state.phase = 'outside';
    showMessage({ key: 'app.no_file' });
    return;
  }
  if (state.file.encrypted) {
    state.phase = 'outside';
    showMessage({ key: 'problem.encrypted' });
    return;
  }
  await begin();
}

function title() {
  return state.file ? `${state.file.name} - ${t('app.title')}` : t('app.title');
}

// The session holds a place on the server until it ends: close it with the
// page.
window.addEventListener('pagehide', () => {
  if (fx && state.session) fx.call('close', { session: state.session.session }).catch(() => {});
});

start();
