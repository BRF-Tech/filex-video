// The page's words: both languages say everything, with the same
// placeholders, in their own letters, with a plain hyphen wherever a person
// reads a dash - and every key the page asks for is there.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

import { SAME_IN_BOTH, STRINGS, pickLanguage, translator } from '../lib/i18n.js';

const here = dirname(fileURLToPath(import.meta.url));

const placeholders = (s) => [...s.matchAll(/\{([a-z_]+)\}/g)].map((m) => m[1]).sort();

test('both languages have the same keys, none of them empty', () => {
  const en = Object.keys(STRINGS.en).sort();
  const tr = Object.keys(STRINGS.tr).sort();
  assert.deepEqual(tr, en);
  for (const [lang, table] of Object.entries(STRINGS)) {
    for (const [k, v] of Object.entries(table)) {
      assert.ok(typeof v === 'string' && v.trim() !== '', `${lang} ${k} is empty`);
    }
  }
});

test('a sentence has the same placeholders in both languages', () => {
  for (const k of Object.keys(STRINGS.en)) {
    assert.deepEqual(placeholders(STRINGS.tr[k]), placeholders(STRINGS.en[k]), k);
  }
});

test('Turkish is translated, not copied', () => {
  for (const k of Object.keys(STRINGS.en)) {
    if (SAME_IN_BOTH.has(k)) continue;
    assert.notEqual(STRINGS.tr[k], STRINGS.en[k], `${k} reads the same in Turkish`);
  }
  for (const k of SAME_IN_BOTH) assert.ok(k in STRINGS.en, `SAME_IN_BOTH names ${k}, which is not a key`);
});

test('Turkish keeps its own letters', () => {
  const all = Object.values(STRINGS.tr).join('\n');
  for (const letter of ['ı', 'İ', 'ş', 'ğ', 'ü', 'ö', 'ç']) {
    assert.ok(all.includes(letter), `no "${letter}" anywhere in the Turkish strings`);
  }
  // Words a keyboard without Turkish letters writes: none of them may appear.
  const ascii =
    /\b(Yukleniyor|oynatici|Oynatici|donusturme|Donusturme|donusturuluyor|Donusturulmus|tarayici|Tarayici|tarayicinizin|Tarayiciniz|Ayrintilar|Goruntu|Bicim|Sure|Suru|Altyazilar|Dondurme|degil|icin|Icin|islemci|ekran karti|sifreli|yoneticiniz|Sesi ac|Tam ekrandan cik|Bosluk|Duzey|duzeyi|Yok edildi|Kapsayici|gecmeli|Ozgun)\b/;
  for (const [k, v] of Object.entries(STRINGS.tr)) {
    assert.doesNotMatch(v, ascii, `${k}: "${v}" is written without its Turkish letters`);
  }
});

test('a dash a person reads is a plain hyphen', () => {
  for (const [lang, table] of Object.entries(STRINGS)) {
    for (const [k, v] of Object.entries(table)) {
      assert.doesNotMatch(v, /[‒–—―−]/, `${lang} ${k} has a long dash`);
    }
  }
});

test('the page speaks Turkish to a Turkish filex and English to everyone else', () => {
  assert.equal(pickLanguage('tr'), 'tr');
  assert.equal(pickLanguage('tr-TR'), 'tr');
  assert.equal(pickLanguage('TR'), 'tr');
  assert.equal(pickLanguage('en-GB'), 'en');
  assert.equal(pickLanguage('es'), 'en');
  assert.equal(pickLanguage(''), 'en');
  assert.equal(pickLanguage(undefined), 'en');

  const t = translator('tr');
  assert.equal(t('notice.transcode', { quality: '1080p', hw: t('hw.qsv') }), 'Sunucuda dönüştürülüyor: 1080p, Intel Quick Sync');
  assert.equal(translator('en')('notice.transcode', { quality: '720p', hw: 'processor (software)' }), 'Converting on the server: 720p, processor (software)');
  assert.equal(t('problem.busy', { n: 2 }).includes('(2)'), true);
  assert.equal(t('no.such.key'), 'no.such.key', 'a missing key shows itself');
});

// Every key the page asks for by name, and every key it builds from a value
// (the module's problems, the hardware kinds, the units, the actions), is in
// the catalogue.
test('every key the page uses is in the catalogue', () => {
  const sources = ['../main.js', '../lib/player.js'].map((f) => readFileSync(join(here, f), 'utf8'));
  const named = new Set();
  for (const src of sources) {
    for (const m of src.matchAll(/\bt\('([a-z0-9_.]+)'/g)) named.add(m[1]);
    for (const m of src.matchAll(/(?:key|key:)\s*'([a-z0-9_]+\.[a-z0-9_.]+)'/g)) named.add(m[1]);
    for (const m of src.matchAll(/'((?:notice|problem|unit|hw)\.[a-z0-9_]+)'/g)) named.add(m[1]);
  }
  assert.ok(named.size > 40, `only ${named.size} keys found: the scan is broken`);
  const built = [
    ...['retry', 'play_here', 'original'].map((a) => `action.${a}`),
    ...['vaapi', 'qsv', 'nvenc', 'none'].map((k) => `hw.${k}`),
    // firstStep and afterDirect's `why`, said as problem.<why>
    ...['safari', 'no_transcode_ffmpeg', 'no_transcode_off', 'no_transcode_no_encoder', 'no_transcode_capabilities'].map((w) => `problem.${w}`),
    // problemKey's answers
    ...['busy', 'invalid', 'timeout', 'unavailable', 'not_found', 'denied', 'quality', 'hw_unavailable', 'not_direct', 'failed', 'link_capped', 'link_busy'].map((p) => `problem.${p}`),
  ];
  for (const k of [...named, ...built]) {
    assert.ok(k in STRINGS.en, `the page asks for "${k}", which the catalogue does not have`);
  }
});
