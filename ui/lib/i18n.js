/**
 * The page's words, in the two languages the app speaks (filex-app.json
 * `languages`). Every key is in both; test/i18n.test.js holds them together
 * and keeps the Turkish in its own letters.
 *
 * A reader whose filex speaks another language reads English, as filex
 * itself falls back to English.
 */

export const STRINGS = {
  en: {
    'app.title': 'Video player',
    'app.outside': 'This player runs inside filex.',
    'app.no_file': 'The player was opened without a video.',

    'state.loading': 'Loading…',
    'state.checking': 'Checking whether your browser plays this file…',
    'state.starting': 'Starting the conversion on the server…',

    'control.play': 'Play (Space)',
    'control.pause': 'Pause (Space)',
    'control.mute': 'Mute (M)',
    'control.unmute': 'Turn the sound on (M)',
    'control.volume': 'Volume',
    'control.position': 'Position',
    'control.quality': 'Quality',
    'control.info': 'Details',
    'control.fullscreen': 'Full screen (F)',
    'control.exit_fullscreen': 'Exit full screen (F)',

    'quality.original': 'Original',
    'quality.original_failed': 'Your browser could not play this file as it is.',
    'quality.converted': 'Converted',

    'action.retry': 'Try again',
    'action.play_here': 'Play here',
    'action.original': 'Play the file as it is',

    'hw.vaapi': 'graphics card (VA-API)',
    'hw.qsv': 'Intel Quick Sync',
    'hw.nvenc': 'NVIDIA NVENC',
    'hw.none': 'processor (software)',

    'notice.direct': 'Playing the file as it is.',
    'notice.transcode': 'Converting on the server: {quality}, {hw}',
    'notice.switched': 'Your browser could not play this file as it is, so it is converted on the server: {quality}, {hw}',
    'notice.switched_slow': 'The file was too slow to load as it is, so it is converted on the server: {quality}, {hw}',
    'notice.container': 'Browsers do not play this kind of file as it is, so it is converted on the server: {quality}, {hw}',
    'notice.codec': "Browsers do not play this video's format as it is, so it is converted on the server: {quality}, {hw}",
    'notice.fallback': 'The graphics card could not convert this video, so the processor does.',
    'notice.rotation': 'A turned video is converted on the processor.',
    'notice.hdr': 'This video is HDR, and this server could not tone-map it: its colors may look paler than they are.',
    'notice.hdr_slow': 'This server is too slow to tone-map this HDR video, so it plays untouched: its colors may look paler than they are.',
    'notice.stall': 'The server converts slower than the video plays. A lower quality plays more smoothly.',
    'notice.stall_lowest': 'The server converts slower than the video plays.',
    'notice.lower_killed': 'The server stopped converting this video at a higher quality, so it plays at {quality}.',
    'notice.sound_off': 'Sound is off. Click to turn it on.',

    'problem.encrypted': 'This video is in an encrypted folder. The player cannot play an encrypted file; download it to watch it.',
    'problem.safari':
      'This browser cannot play this video as it is, and Safari (like every browser on an iPhone or an iPad) cannot play a video converted while you watch. Open it in Chrome, Edge or Firefox on a computer, or download it.',
    'problem.no_transcode_ffmpeg':
      "Your browser cannot play this video as it is, and this server has no ffmpeg to convert it (filex's slim image). Download it to watch it, or ask your administrator for filex's full image.",
    'problem.no_transcode_off':
      'Your browser cannot play this video as it is, and converting videos is switched off on this server. Download it to watch it, or ask your administrator.',
    'problem.no_transcode_no_encoder':
      "Your browser cannot play this video as it is, and this server's ffmpeg has no H.264 encoder that works. Download it to watch it.",
    'problem.no_transcode_capabilities':
      'Your browser cannot play this video as it is, and filex did not say whether it can convert it. Try again in a moment.',
    'problem.busy': 'The server is already converting as many videos as it allows at a time ({n}). Try again in a moment.',
    'problem.replaced': 'This video stopped because you started another one in the Video player.',
    'problem.access': 'This video can no longer be played: you were signed out, you may no longer open the file, or the app was stopped.',
    'problem.failed': 'The video could not be played. Try again in a moment.',
    'problem.convert_failed': 'The server could not convert this video.',
    'problem.out_of_memory': 'The server ran out of memory converting this video. Download it to watch it, or ask your administrator to give filex more memory.',
    'problem.killed': 'The server stopped converting this video. Try again in a moment.',
    'problem.invalid': 'This file could not be read. It may be damaged, or not a video.',
    'problem.timeout': 'Reading the file took too long. Try again in a moment.',
    'problem.unavailable': 'The file or the server could not be reached. Try again in a moment.',
    'problem.not_found': 'The file is no longer there.',
    'problem.denied': 'filex did not allow this file to be played.',
    'problem.link_capped': "This share link has a download limit, so the video is not played here. Use the page's Download button to watch it.",
    'problem.link_no_transcode': 'This share link cannot convert videos on this server right now. Play the file as it is, or try again later.',
    'problem.changed_gone': 'The file was deleted or moved while it played.',
    'problem.link_busy': 'The video cannot be converted right now: a share link converts one video at a time, and the server only so many. Try again in a while.',
    'problem.link_access': 'The share link no longer serves this video: it expired, its PIN changed, a download limit was set on it, or it was revoked.',
    'problem.link_gone': 'The share link is no longer available, or it asks for its PIN again. Reload the page.',
    'problem.link_crowded': 'Many people are using this share link right now. Try again in a moment.',
    'problem.quality': 'This quality is not available for this video.',
    'problem.hw_unavailable': 'The graphics card asked for does not work on this server.',
    'problem.not_direct': 'Browsers do not play this kind of file as it is.',

    'info.title': 'Details',
    'fact.file': 'File',
    'fact.size': 'Size',
    'fact.length': 'Length',
    'fact.container': 'Container',
    'fact.picture': 'Picture',
    'fact.format': 'Format',
    'fact.interlaced': 'interlaced',
    'fact.rotation': 'Turned',
    'fact.sound': 'Sound',
    'fact.no_sound': 'None',
    'fact.subtitles': 'Subtitles',
    'fact.subtitles_value': '{n} in the file, not shown',
    'fact.probe': 'File details',
    'fact.probe_unavailable': 'Not read: this server has no ffprobe',
    'fact.probe_failed': 'Could not be read',
    'fact.playing': 'Playing',
    'fact.tone_mapped': 'HDR tone-mapped to SDR',
    'fact.server': 'Conversions',
    'fact.server_value': 'At most {n} at a time, with: {kinds}',
    'playback.direct': 'The file as it is',
    'playback.transcode': '{what}, converted with {hw}',

    'unit.fps': '{n} fps',
    'unit.bits': '{n}-bit',
    'unit.channels': '{n} channels',
    'unit.khz': '{n} kHz',
    'unit.degrees': '{n}°',
    'unit.mbps': '{n} Mbit/s',
    'unit.kbps': '{n} kbit/s',
    'unit.gb': '{n} GB',
    'unit.mb': '{n} MB',
    'unit.kb': '{n} KB',
  },
  tr: {
    'app.title': 'Video oynatıcı',
    'app.outside': 'Bu oynatıcı filex içinde çalışır.',
    'app.no_file': 'Oynatıcı bir video olmadan açıldı.',

    'state.loading': 'Yükleniyor…',
    'state.checking': 'Tarayıcınızın bu dosyayı oynatıp oynatmadığına bakılıyor…',
    'state.starting': 'Sunucuda dönüştürme başlatılıyor…',

    'control.play': 'Oynat (Boşluk)',
    'control.pause': 'Duraklat (Boşluk)',
    'control.mute': 'Sesi kapat (M)',
    'control.unmute': 'Sesi aç (M)',
    'control.volume': 'Ses düzeyi',
    'control.position': 'Konum',
    'control.quality': 'Kalite',
    'control.info': 'Ayrıntılar',
    'control.fullscreen': 'Tam ekran (F)',
    'control.exit_fullscreen': 'Tam ekrandan çık (F)',

    'quality.original': 'Orijinal',
    'quality.original_failed': 'Tarayıcınız bu dosyayı olduğu gibi oynatamadı.',
    'quality.converted': 'Dönüştürülmüş',

    'action.retry': 'Yeniden dene',
    'action.play_here': 'Burada oynat',
    'action.original': 'Dosyayı olduğu gibi oynat',

    'hw.vaapi': 'ekran kartı (VA-API)',
    'hw.qsv': 'Intel Quick Sync',
    'hw.nvenc': 'NVIDIA NVENC',
    'hw.none': 'işlemci (yazılım)',

    'notice.direct': 'Dosya olduğu gibi oynatılıyor.',
    'notice.transcode': 'Sunucuda dönüştürülüyor: {quality}, {hw}',
    'notice.switched': 'Tarayıcınız bu dosyayı olduğu gibi oynatamadı, bu yüzden sunucuda dönüştürülüyor: {quality}, {hw}',
    'notice.switched_slow': 'Dosya olduğu gibi çok yavaş yüklendi, bu yüzden sunucuda dönüştürülüyor: {quality}, {hw}',
    'notice.container': 'Tarayıcılar bu tür dosyaları olduğu gibi oynatmaz, bu yüzden sunucuda dönüştürülüyor: {quality}, {hw}',
    'notice.codec': 'Tarayıcılar bu videonun biçimini olduğu gibi oynatmaz, bu yüzden sunucuda dönüştürülüyor: {quality}, {hw}',
    'notice.fallback': 'Ekran kartı bu videoyu dönüştüremedi, bu yüzden işlemci dönüştürüyor.',
    'notice.rotation': 'Döndürülmüş bir video işlemcide dönüştürülür.',
    'notice.hdr': 'Bu video HDR ve bu sunucu ton eşleme yapamadı: renkler olduğundan soluk görünebilir.',
    'notice.hdr_slow': 'Bu sunucu bu HDR videoyu ton eşleyecek kadar hızlı değil, bu yüzden video dokunulmadan oynatılıyor: renkler olduğundan soluk görünebilir.',
    'notice.stall': 'Sunucu, videonun oynadığından daha yavaş dönüştürüyor. Daha düşük bir kalite daha akıcı oynar.',
    'notice.stall_lowest': 'Sunucu, videonun oynadığından daha yavaş dönüştürüyor.',
    'notice.lower_killed': 'Sunucu bu videoyu daha yüksek kalitede dönüştürmeyi durdurdu, bu yüzden video {quality} kalitesinde oynatılıyor.',
    'notice.sound_off': 'Ses kapalı. Açmak için tıklayın.',

    'problem.encrypted': 'Bu video şifreli bir klasörde. Oynatıcı şifreli bir dosyayı oynatamaz; izlemek için indirin.',
    'problem.safari':
      "Bu tarayıcı bu videoyu olduğu gibi oynatamıyor; Safari de (iPhone ve iPad'deki her tarayıcı gibi) siz izlerken dönüştürülen bir videoyu oynatamaz. Bir bilgisayarda Chrome, Edge ya da Firefox ile açın veya indirin.",
    'problem.no_transcode_ffmpeg':
      "Tarayıcınız bu videoyu olduğu gibi oynatamıyor ve bu sunucuda onu dönüştürecek ffmpeg yok (filex'in hafif imajı). İzlemek için indirin ya da yöneticinizden filex'in tam imajını isteyin.",
    'problem.no_transcode_off':
      'Tarayıcınız bu videoyu olduğu gibi oynatamıyor ve bu sunucuda video dönüştürme kapalı. İzlemek için indirin ya da yöneticinize sorun.',
    'problem.no_transcode_no_encoder':
      "Tarayıcınız bu videoyu olduğu gibi oynatamıyor ve bu sunucudaki ffmpeg'de çalışan bir H.264 kodlayıcı yok. İzlemek için indirin.",
    'problem.no_transcode_capabilities':
      'Tarayıcınız bu videoyu olduğu gibi oynatamıyor ve filex onu dönüştürüp dönüştüremeyeceğini söylemedi. Biraz sonra yeniden deneyin.',
    'problem.busy': 'Sunucu, aynı anda izin verdiği kadar videoyu ({n}) zaten dönüştürüyor. Biraz sonra yeniden deneyin.',
    'problem.replaced': 'Video oynatıcıda başka bir video başlattığınız için bu video durdu.',
    'problem.access': 'Bu video artık oynatılamıyor: oturumunuz kapandı, dosyayı artık açamıyor olabilirsiniz ya da uygulama durduruldu.',
    'problem.failed': 'Video oynatılamadı. Biraz sonra yeniden deneyin.',
    'problem.convert_failed': 'Sunucu bu videoyu dönüştüremedi.',
    'problem.out_of_memory': "Sunucunun belleği bu videoyu dönüştürmeye yetmedi. İzlemek için indirin ya da yöneticinizden filex'e daha fazla bellek vermesini isteyin.",
    'problem.killed': 'Sunucu bu videoyu dönüştürmeyi durdurdu. Biraz sonra yeniden deneyin.',
    'problem.invalid': 'Bu dosya okunamadı. Hasarlı olabilir ya da bir video değildir.',
    'problem.timeout': 'Dosyayı okumak çok uzun sürdü. Biraz sonra yeniden deneyin.',
    'problem.unavailable': 'Dosyaya ya da sunucuya ulaşılamadı. Biraz sonra yeniden deneyin.',
    'problem.not_found': 'Dosya artık orada değil.',
    'problem.denied': 'filex bu dosyanın oynatılmasına izin vermedi.',
    'problem.link_capped': 'Bu paylaşım bağlantısının indirme sınırı olduğu için video burada oynatılmıyor. İzlemek için sayfadaki İndir düğmesini kullanın.',
    'problem.link_no_transcode': 'Bu paylaşım bağlantısı şu anda bu sunucuda video dönüştüremiyor. Dosyayı olduğu gibi oynatın ya da daha sonra yeniden deneyin.',
    'problem.changed_gone': 'Dosya oynatılırken silindi ya da taşındı.',
    'problem.link_busy': 'Video şu anda dönüştürülemiyor: bir paylaşım bağlantısı aynı anda tek video dönüştürür, sunucu da ancak belli sayıda. Biraz sonra yeniden deneyin.',
    'problem.link_access': "Paylaşım bağlantısı artık bu videoyu sunmuyor: süresi doldu, PIN'i değişti, indirme sınırı kondu ya da iptal edildi.",
    'problem.link_gone': "Paylaşım bağlantısı artık kullanılamıyor ya da PIN'ini yeniden soruyor. Sayfayı yeniden yükleyin.",
    'problem.link_crowded': 'Bu paylaşım bağlantısını şu anda çok kişi kullanıyor. Biraz sonra yeniden deneyin.',
    'problem.quality': 'Bu video için bu kalite kullanılamıyor.',
    'problem.hw_unavailable': 'İstenen ekran kartı bu sunucuda çalışmıyor.',
    'problem.not_direct': 'Tarayıcılar bu tür dosyaları olduğu gibi oynatmaz.',

    'info.title': 'Ayrıntılar',
    'fact.file': 'Dosya',
    'fact.size': 'Boyut',
    'fact.length': 'Süre',
    'fact.container': 'Kapsayıcı',
    'fact.picture': 'Görüntü',
    'fact.format': 'Biçim',
    'fact.interlaced': 'geçmeli',
    'fact.rotation': 'Döndürme',
    'fact.sound': 'Ses',
    'fact.no_sound': 'Yok',
    'fact.subtitles': 'Altyazılar',
    'fact.subtitles_value': 'Dosyada {n} tane, gösterilmiyor',
    'fact.probe': 'Dosya ayrıntıları',
    'fact.probe_unavailable': 'Okunmadı: bu sunucuda ffprobe yok',
    'fact.probe_failed': 'Okunamadı',
    'fact.playing': 'Oynatılan',
    'fact.tone_mapped': "HDR, SDR'ye ton eşlendi",
    'fact.server': 'Dönüştürme',
    'fact.server_value': 'Aynı anda en çok {n}, şununla: {kinds}',
    'playback.direct': 'Dosyanın kendisi',
    'playback.transcode': '{what}, {hw} ile dönüştürülüyor',

    'unit.fps': '{n} fps',
    'unit.bits': '{n} bit',
    'unit.channels': '{n} kanal',
    'unit.khz': '{n} kHz',
    'unit.degrees': '{n}°',
    'unit.mbps': '{n} Mbit/s',
    'unit.kbps': '{n} kbit/s',
    'unit.gb': '{n} GB',
    'unit.mb': '{n} MB',
    'unit.kb': '{n} KB',
  },
};

/** Strings that are the same in both languages on purpose: names, units. */
export const SAME_IN_BOTH = new Set([
  'hw.qsv',
  'hw.nvenc',
  'unit.fps',
  'unit.khz',
  'unit.degrees',
  'unit.mbps',
  'unit.kbps',
  'unit.gb',
  'unit.mb',
  'unit.kb',
]);

/** The page's language for a filex locale (`tr`, `tr-TR`, `en-GB`, `es`). */
export function pickLanguage(locale) {
  const tag = String(locale || '').toLowerCase();
  return tag === 'tr' || tag.startsWith('tr-') ? 'tr' : 'en';
}

/**
 * A translator for a locale: t(key, vars) is the sentence with `{name}`
 * filled in. A key the catalogue does not have is said as itself, so a
 * missing string shows up instead of disappearing.
 */
export function translator(locale) {
  const lang = pickLanguage(locale);
  const table = STRINGS[lang];
  return (key, vars) => {
    const s = table[key] ?? STRINGS.en[key] ?? key;
    if (!vars) return s;
    return s.replace(/\{([a-z_]+)\}/g, (all, name) => (name in vars ? String(vars[name]) : all));
  };
}
