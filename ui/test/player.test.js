// The player's decisions without a page: the address a conversion plays
// from, the clock, which way a file is tried first, what an ended session
// means, whether the file as it is played, when the server is behind, and
// the names people read.
import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  MAX_START,
  MEASURE_TIMEOUT_MS,
  StallWatch,
  afterDirect,
  behindAction,
  clock,
  codecName,
  containerName,
  endedAction,
  firstStep,
  formatStart,
  fpsLabel,
  hwKey,
  inBuffer,
  isSafari,
  killedAction,
  StartLimiter,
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
} from '../lib/player.js';

// filex's own rule for `start` (pkg/pluginkit/mediacmd ParseStart).
const startRe = /^[0-9]{1,7}(\.[0-9]{1,6})?$/;

test('start is seconds as filex reads them', () => {
  for (const [given, want] of [
    [0, '0'],
    [12, '12'],
    [1830.5, '1830.5'],
    [1 / 3, '0.333333'],
    [0.0000004, '0'],
    [0.0000006, '0.000001'],
    [-5, '0'],
    [Number.NaN, '0'],
    [MAX_START + 100, String(MAX_START)],
  ]) {
    const s = formatStart(given);
    assert.equal(s, want, `${given}`);
    assert.match(s, startRe, `${given} -> ${s}`);
  }
});

test('a conversion starts at its address; a direct one ignores start', () => {
  const url = '/_appui/_media/video/tok42';
  assert.equal(streamUrl(url, 0), url);
  assert.equal(streamUrl(url, 1830.5), `${url}?start=1830.5`);
  assert.equal(streamUrl(`${url}?x=1`, 10), `${url}?x=1&start=10`);
  assert.equal(streamUrl(url, -3), url);
});

test('the clock', () => {
  assert.equal(clock(0), '0:00');
  assert.equal(clock(5.9), '0:05');
  assert.equal(clock(65), '1:05');
  assert.equal(clock(3600), '1:00:00');
  assert.equal(clock(1830.48), '30:30');
  assert.equal(clock(36005), '10:00:05');
  assert.equal(clock(Number.NaN), '0:00');
  assert.equal(clock(-1), '0:00');
});

// A conversion's clock starts at 0 where it starts: the player shows
// start + currentTime.
test('where the video is', () => {
  assert.equal(position('transcode', 600, 12.5), 612.5);
  assert.equal(position('direct', 600, 12.5), 12.5);
  assert.equal(position('transcode', 0, undefined), 0);
});

test('a seek stays inside the video', () => {
  assert.equal(seekTarget(10, -5, 100), 5);
  assert.equal(seekTarget(2, -5, 100), 0);
  assert.equal(seekTarget(98, 5, 100), 99.5);
  assert.equal(seekTarget(98, 5, Number.NaN), 103);
});

test('a seek within what the browser holds of a conversion moves there', () => {
  // The stream started at 600; the browser holds 0-40 of its own clock.
  const held = [[0, 40]];
  assert.equal(inBuffer(620, 600, held), true);
  assert.equal(inBuffer(639.9, 600, held), false, 'too close to the edge');
  assert.equal(inBuffer(650, 600, held), false);
  assert.equal(inBuffer(590, 600, held), false, 'before the start is a new address');
  assert.equal(inBuffer(620, 600, []), false);
});

test('names', () => {
  assert.equal(qualityLabel(1080), '1080p');
  assert.equal(hwKey('qsv'), 'hw.qsv');
  assert.equal(hwKey('vaapi'), 'hw.vaapi');
  assert.equal(hwKey('nvenc'), 'hw.nvenc');
  assert.equal(hwKey('none'), 'hw.none');
  assert.equal(hwKey(undefined), 'hw.none');
  assert.equal(containerName('mov,mp4,m4a,3gp,3g2,mj2'), 'MP4 / QuickTime');
  assert.equal(containerName('matroska,webm'), 'Matroska / WebM');
  assert.equal(containerName('mxf'), 'MXF');
  assert.equal(containerName('mpegts'), 'MPEG-TS');
  assert.equal(containerName('mpeg'), 'MPEG-PS');
  assert.equal(containerName('avi'), 'AVI');
  assert.equal(containerName('nut'), 'NUT');
  assert.equal(containerName(''), '');
  assert.equal(codecName('hevc'), 'HEVC (H.265)');
  assert.equal(codecName('pcm_s24be'), 'PCM');
  assert.equal(codecName('prores'), 'Apple ProRes');
  assert.equal(codecName('h264'), 'H.264');
  assert.equal(codecName('rv40'), 'RV40');
  assert.deepEqual(rateParts(12000), { key: 'unit.mbps', n: '12' });
  assert.deepEqual(rateParts(4350), { key: 'unit.mbps', n: '4.4' });
  assert.deepEqual(rateParts(800), { key: 'unit.kbps', n: '800' });
  assert.deepEqual(sizeParts(46_900_000_000), { key: 'unit.gb', n: '46.9' });
  assert.deepEqual(sizeParts(830_400_000), { key: 'unit.mb', n: '830' });
  assert.deepEqual(sizeParts(12), { key: 'unit.kb', n: '1' });
  assert.equal(localNumber('46.9', 'tr'), '46,9');
  assert.equal(localNumber('46.9', 'en'), '46.9');
  assert.equal(fpsLabel(29.97002997), '29.97');
  assert.equal(fpsLabel(50), '50');
});

test('Safari, and every browser on an iPhone, is Safari engine', () => {
  const mac = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15';
  const iphoneChrome = 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/126.0 Mobile/15E148 Safari/604.1';
  const chrome = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36';
  const edge = `${chrome} Edg/131.0.0.0`;
  const firefox = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0';
  const android = 'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36';
  assert.equal(isSafari(mac), true);
  assert.equal(isSafari(iphoneChrome), true);
  assert.equal(isSafari(chrome), false);
  assert.equal(isSafari(edge), false);
  assert.equal(isSafari(firefox), false);
  assert.equal(isSafari(android), false);
  assert.equal(isSafari(''), false);
});

const probe = (over) => ({
  ext: 'mp4',
  direct: 'maybe',
  content_type: 'video/mp4',
  transcode: { available: true, kinds: ['vaapi', 'qsv', 'none'], qualities: [1080, 720, 480], default_quality: 1080 },
  ...over,
});

test('which way a file is tried first', () => {
  // Issue #145: the browser may play 4:2:2 HEVC, so it is tried.
  assert.deepEqual(firstStep(probe({ direct_reason: 'video_format' }), false), { mode: 'direct', why: '' });
  assert.deepEqual(firstStep(probe({ direct: 'yes' }), false), { mode: 'direct', why: '' });
  // ProRes in a MOV: Chrome does not, Safari may.
  assert.deepEqual(firstStep(probe({ direct: 'no', direct_reason: 'video_codec' }), false), { mode: 'transcode', why: 'video_codec' });
  assert.deepEqual(firstStep(probe({ direct: 'no', direct_reason: 'video_codec' }), true), { mode: 'direct', why: '' });
  // MXF, AVCHD: no browser plays the container.
  assert.deepEqual(firstStep(probe({ direct: 'no', content_type: '' }), false), { mode: 'transcode', why: 'container' });
  assert.deepEqual(firstStep(probe({ direct: 'no', content_type: '' }), true), { mode: 'none', why: 'safari' });
  // The slim image: no conversion, the file as it is still tried.
  const slim = { available: false, reason: 'no_ffmpeg', kinds: [], qualities: [] };
  assert.deepEqual(firstStep(probe({ direct: 'no', transcode: slim }), false), { mode: 'direct', why: '' });
  assert.deepEqual(firstStep(probe({ content_type: '', transcode: slim }), false), { mode: 'none', why: 'no_transcode_ffmpeg' });
  assert.deepEqual(
    firstStep(probe({ content_type: '', transcode: { ...slim, reason: 'off' } }), false),
    { mode: 'none', why: 'no_transcode_off' },
  );
});

test('what follows when the file as it is did not play', () => {
  assert.deepEqual(afterDirect(probe(), false, 'decode'), { mode: 'transcode', why: 'decode' });
  assert.deepEqual(afterDirect(probe(), false, 'slow'), { mode: 'transcode', why: 'slow' });
  assert.deepEqual(afterDirect(probe(), true, 'decode'), { mode: 'none', why: 'safari' });
  assert.deepEqual(
    afterDirect(probe({ transcode: { available: false, reason: 'no_encoder' } }), false, 'decode'),
    { mode: 'none', why: 'no_transcode_no_encoder' },
  );
  assert.deepEqual(
    afterDirect(probe({ transcode: { available: false, reason: 'capabilities' } }), false, 'decode'),
    { mode: 'none', why: 'no_transcode_capabilities' },
  );
});

test('an ended session', () => {
  for (const e of ['idle', 'expired', 'stopped', 'not_found']) assert.equal(endedAction(e), 'reopen', e);
  assert.equal(endedAction('replaced'), 'replaced');
  assert.equal(endedAction('changed'), 'changed');
  assert.equal(endedAction('access'), 'access');
  assert.equal(endedAction('closed'), 'ignore');
  assert.equal(endedAction(undefined), 'ignore');
});

test('the module problems the page names', () => {
  assert.equal(problemKey('busy'), 'problem.busy');
  assert.equal(problemKey('no_transcode'), 'problem.no_transcode_ffmpeg');
  assert.equal(problemKey('no_encoder'), 'problem.no_transcode_no_encoder');
  assert.equal(problemKey('invalid'), 'problem.invalid');
  assert.equal(problemKey('something new'), 'problem.failed');
});

test('on a share link: the link converts one at a time, and a capped link does not stream', () => {
  assert.equal(problemKey('busy', true), 'problem.link_busy');
  assert.equal(problemKey('busy', false), 'problem.busy');
  assert.equal(problemKey('link_capped', true), 'problem.link_capped');
  assert.equal(problemKey('invalid', true), 'problem.invalid');
});

test("a conversion's address keeps to filex's restart limit: 8 at once, then one every 4 s", () => {
  const s = new StartLimiter();
  const t0 = 1_000_000;
  for (let i = 0; i < 8; i++) {
    assert.equal(s.wait(t0), 0, `start ${i + 1}`);
    assert.equal(s.take(t0), true);
  }
  assert.equal(s.take(t0), false, 'the ninth at once');
  assert.equal(s.wait(t0), 4000);
  assert.equal(s.wait(t0 + 1500), 2500);
  assert.equal(s.wait(t0 + 4000), 0);
  assert.equal(s.take(t0 + 4000), true);
  assert.equal(s.take(t0 + 4001), false, 'one per 4 s after the burst');
  // A long pause fills it again, up to the burst and no more.
  const later = t0 + 4000 + 10 * 4000;
  for (let i = 0; i < 8; i++) assert.equal(s.take(later), true, `after a pause ${i + 1}`);
  assert.equal(s.take(later), false);
  s.reset();
  assert.equal(s.take(later), true, 'a new session starts afresh');
});

test("a share link's refusals say only their kind", () => {
  // 401 (its PIN asked again) and 410 (expired, downloads used up) are
  // unavailable; a file the link does not serve is not_found.
  assert.equal(linkRefusal('unavailable', 'unavailable'), 'gone');
  assert.equal(linkRefusal('not_found', ''), 'gone');
  // Two calls at once per link: one more is asked again.
  assert.equal(linkRefusal('failed', 'busy, try again'), 'busy');
  assert.equal(linkRefusal('failed', 'Busy, try again'), 'busy');
  // The app's own sentence keeps its words, even one that mentions busy.
  assert.equal(linkRefusal('failed', 'The player asked its module something it did not understand.'), 'text');
  assert.equal(linkRefusal('failed', 'busybox'), 'text');
  assert.equal(linkRefusal('invalid', 'x'), 'text');
  assert.equal(linkRefusal(undefined, undefined), 'text');
});

test('whether the file as it is played', () => {
  const base = { error: false, hasVideo: true, frames: 0, currentTime: 0, readyState: 0, width: 0, elapsedMs: 100 };
  assert.equal(measureVerdict(base), 'wait');
  assert.equal(measureVerdict({ ...base, frames: 1 }), 'ok');
  assert.equal(measureVerdict({ ...base, error: true }), 'fail');
  // The sound plays, the picture does not.
  assert.equal(measureVerdict({ ...base, currentTime: 2, readyState: 4, width: 3840 }), 'fail');
  assert.equal(measureVerdict({ ...base, elapsedMs: MEASURE_TIMEOUT_MS }), 'slow');
  // It would not start, even muted: the first picture's size is its word.
  assert.equal(measureVerdict({ ...base, elapsedMs: MEASURE_TIMEOUT_MS, readyState: 2, width: 1920 }), 'ok');
  // Sound alone.
  assert.equal(measureVerdict({ ...base, hasVideo: false, currentTime: 0.5 }), 'ok');
  assert.equal(measureVerdict({ ...base, hasVideo: false, elapsedMs: MEASURE_TIMEOUT_MS, readyState: 3 }), 'ok');
});

test('the server falls behind', () => {
  const w = new StallWatch(6, 60);
  w.begin(0);
  w.end(4000);
  assert.equal(w.behind(5000), false, '4 s of waiting');
  w.begin(10000);
  assert.equal(w.behind(12000), false, '4 + 2 s, still waiting');
  assert.equal(w.behind(13000), true, '4 + 3 s');
  w.end(13000);
  assert.equal(w.behind(70000), false, 'the first stall left the window');
  w.reset();
  assert.equal(w.behind(70000), false);
  w.end(71000);
  assert.equal(w.behind(71000), false, 'an end without a beginning counts nothing');
});

test('a server too slow to tone-map plays the HDR video untouched, once', () => {
  // HDR tone-mapped on the processor (on graphics hardware or not): flat.
  assert.equal(behindAction({ tone_map: 'processor', hwaccel: 'vaapi' }, false), 'flat');
  assert.equal(behindAction({ tone_map: 'processor', hwaccel: 'none' }, false), 'flat');
  // Already flat (slow or failed): a lower quality is what is left.
  assert.equal(behindAction({ tone_map: '', hwaccel: 'vaapi' }, true), 'hint');
  assert.equal(behindAction({ tone_map: 'processor', hwaccel: 'vaapi' }, true), 'hint');
  // tonemap_vaapi runs on the graphics, an SDR video has nothing to drop.
  assert.equal(behindAction({ tone_map: 'gpu', hwaccel: 'vaapi' }, false), 'hint');
  assert.equal(behindAction({ hwaccel: 'qsv' }, false), 'hint');
  assert.equal(behindAction(null, false), 'hint');
});

test('out of memory says so at once; killed goes one quality down once, then says why', () => {
  const qs = [1080, 720, 480];
  // Out of memory: a lower quality decodes the same, so nothing is tried.
  assert.deepEqual(killedAction('out_of_memory', qs, 1080, false), { key: 'problem.out_of_memory' });
  assert.deepEqual(killedAction('out_of_memory', qs, 720, false), { key: 'problem.out_of_memory' });
  assert.deepEqual(killedAction('out_of_memory', [], 0, false), { key: 'problem.out_of_memory' });
  // Killed at 1080p: 720p, once.
  assert.deepEqual(killedAction('killed', qs, 1080, false), { quality: 720 });
  assert.deepEqual(killedAction('killed', qs, 720, false), { quality: 480 });
  // Not twice, and not below the lowest.
  assert.deepEqual(killedAction('killed', qs, 720, true), { key: 'problem.killed' });
  assert.deepEqual(killedAction('killed', qs, 480, false), { key: 'problem.killed' });
  // A conversion without a quality ladder (sound only) has nothing lower.
  assert.deepEqual(killedAction('killed', [], 0, false), { key: 'problem.killed' });
  assert.deepEqual(killedAction('killed', undefined, 720, false), { key: 'problem.killed' });
  // Any other ending is not this one's: a broken connection is opened again.
  assert.equal(killedAction(undefined, qs, 1080, false), null);
  assert.equal(killedAction('', qs, 1080, false), null);
  assert.equal(killedAction('exited', qs, 1080, false), null);
});
