package plan

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/mediacmd"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// ── sources the tests are made of ──────────────────────────────────────

// xavc is what a Sony XAVC HS clip probes as: 4K HEVC, 4:2:2 10-bit, 50
// frames a second, PCM sound, in MP4 - the file of filex issue #145.
func xavc() *Source {
	return &Source{
		Container: "mov,mp4,m4a,3gp,3g2,mj2", DurationS: 1830.5, Size: 96 << 30,
		Video:        &Video{Index: 0, Codec: "hevc", Profile: "Rext", PixFmt: "yuv422p10le", Chroma: "4:2:2", BitDepth: 10, Width: 3840, Height: 2160, FPS: 50},
		Audio:        &Audio{Index: 1, Codec: "pcm_s24be", Channels: 2, Layout: "stereo", SampleRate: 48000},
		VideoStreams: 1, AudioStreams: 1,
	}
}

// hlg is the same clip recorded in HLG, the way Sony's cameras record HDR.
func hlg() *Source {
	s := xavc()
	s.Video.ColorTransfer = TransferHLG
	return s
}

// pq is an HDR10 film: 4K HEVC Main 10, 4:2:0, PQ, 23.976 frames a second.
func pq() *Source {
	return &Source{
		Container: "matroska,webm", DurationS: 7260,
		Video:        &Video{Index: 0, Codec: "hevc", Profile: "Main 10", PixFmt: "yuv420p10le", Chroma: "4:2:0", BitDepth: 10, Width: 3840, Height: 2160, FPS: 23.976, ColorTransfer: TransferPQ},
		Audio:        &Audio{Index: 1, Codec: "eac3", Channels: 6, Layout: "5.1(side)", SampleRate: 48000},
		VideoStreams: 1, AudioStreams: 1,
	}
}

func phone() *Source {
	return &Source{
		Container: "mov,mp4,m4a,3gp,3g2,mj2", DurationS: 31,
		Video:        &Video{Index: 0, Codec: "h264", Profile: "High", PixFmt: "yuv420p", Chroma: "4:2:0", BitDepth: 8, Width: 1920, Height: 1080, FPS: 29.97, Rotation: 90},
		Audio:        &Audio{Index: 1, Codec: "aac", Channels: 2, SampleRate: 48000},
		VideoStreams: 1, AudioStreams: 1,
	}
}

func avchd() *Source {
	return &Source{
		Container:    "mpegts",
		Video:        &Video{Index: 0, Codec: "h264", Chroma: "4:2:0", BitDepth: 8, Width: 1920, Height: 1080, FPS: 25},
		Audio:        &Audio{Index: 1, Codec: "ac3", Channels: 2, SampleRate: 48000},
		VideoStreams: 1, AudioStreams: 1,
	}
}

func web() *Source {
	return &Source{
		Container:    "mov,mp4,m4a,3gp,3g2,mj2",
		Video:        &Video{Index: 0, Codec: "h264", Chroma: "4:2:0", BitDepth: 8, Width: 1280, Height: 720, FPS: 25},
		Audio:        &Audio{Index: 1, Codec: "aac", Channels: 2, SampleRate: 44100},
		VideoStreams: 1, AudioStreams: 1,
	}
}

func caps(preferred string, working ...string) *wire.MediaCapabilities {
	c := &wire.MediaCapabilities{
		Transcode: true, Probe: true, Preferred: preferred,
		HWAccel: map[string]wire.MediaHWInfo{
			KindVAAPI: {Encoders: []string{"h264_vaapi", "hevc_vaapi"}, Reason: "no render node"},
			KindQSV:   {Encoders: []string{"h264_qsv", "hevc_qsv"}, Reason: "no render node"},
			KindNVENC: {Reason: "built without NVENC"},
		},
		Encoders: []string{"aac", "h264_qsv", "h264_vaapi", "hevc_qsv", "hevc_vaapi", "libx264"},
		Limits:   wire.MediaLimits{MaxTranscodes: 2, MaxTranscodesPerUser: 1, MaxSessionsPerUser: 8, IdleTimeoutS: 300, SessionTTLS: 14400},
	}
	for _, k := range working {
		info := c.HWAccel[k]
		info.Available, info.Reason = true, ""
		if k == KindNVENC {
			info.Encoders = []string{"h264_nvenc", "hevc_nvenc"}
		}
		c.HWAccel[k] = info
	}
	return c
}

// ── the probe ──────────────────────────────────────────────────────────

// The default moving picture is the one played, not the cover art beside
// it; the default sound, else the first.
func TestFromProbe_PicksThePictureAndTheSound(t *testing.T) {
	p := &wire.MediaProbe{
		DurationS: 60, Container: "matroska,webm", Size: 1234,
		Video: []wire.MediaVideoStream{
			{Index: 0, Codec: "mjpeg", Width: 600, Height: 600, Default: true},
			{Index: 1, Codec: "h264", Width: 1920, Height: 1080, FPS: 24, Rotation: -90},
		},
		Audio: []wire.MediaAudioStream{
			{Index: 2, Codec: "opus", Channels: 6, Language: "tur"},
			{Index: 3, Codec: "aac", Channels: 2, Language: "eng", Default: true},
		},
		Subtitles: []wire.MediaSubtitleInfo{{Index: 4, Codec: "subrip"}},
	}
	s := FromProbe(p)
	if s.Video == nil || s.Video.Index != 1 || s.Video.Rotation != 270 {
		t.Fatalf("video %+v", s.Video)
	}
	if s.Audio == nil || s.Audio.Index != 3 {
		t.Fatalf("audio %+v", s.Audio)
	}
	if s.VideoStreams != 2 || s.AudioStreams != 2 || s.Subtitles != 1 || s.Size != 1234 {
		t.Fatalf("counts %+v", s)
	}
	if w, h := s.Display(); w != 1080 || h != 1920 {
		t.Fatalf("a picture turned a quarter is shown %dx%d", w, h)
	}

	none := FromProbe(&wire.MediaProbe{Video: []wire.MediaVideoStream{}, Audio: []wire.MediaAudioStream{}})
	if none.Video != nil || none.Audio != nil {
		t.Fatalf("an empty probe: %+v", none)
	}
	art := FromProbe(&wire.MediaProbe{Video: []wire.MediaVideoStream{{Index: 0, Codec: "png", Width: 500, Height: 500}}})
	if art.Video == nil || art.Video.Index != 0 {
		t.Fatal("a file whose only picture is a still keeps it")
	}
}

func TestSourceCheck(t *testing.T) {
	for name, s := range map[string]*Source{"xavc": xavc(), "phone": phone(), "avchd": avchd(), "empty": {}} {
		if err := s.Check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := map[string]func(*Source){
		"NaN fps":       func(s *Source) { s.Video.FPS = math.NaN() },
		"a huge width":  func(s *Source) { s.Video.Width = 1 << 20 },
		"a slant":       func(s *Source) { s.Video.Rotation = 45 },
		"an index":      func(s *Source) { s.Audio.Index = -1 },
		"a control":     func(s *Source) { s.Video.Codec = "h264\n" },
		"a long name":   func(s *Source) { s.Container = strings.Repeat("m", 200) },
		"a duration":    func(s *Source) { s.DurationS = math.Inf(1) },
		"a sample rate": func(s *Source) { s.Audio.SampleRate = 10_000_000 },
	}
	for name, spoil := range bad {
		s := xavc()
		spoil(s)
		if err := s.Check(); !errors.Is(err, ErrSource) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// ── direct ─────────────────────────────────────────────────────────────

func TestDirect(t *testing.T) {
	cases := []struct {
		name, ext string
		src       *Source
		want      Verdict
		why       string
		ct        string
	}{
		{"an ordinary MP4", "mp4", web(), Yes, "", "video/mp4"},
		// Issue #145: the browser says it can play HEVC, and cannot play
		// 4:2:2 - so it is tried and measured, never assumed.
		{"XAVC 4:2:2 10-bit HEVC", "mp4", xavc(), Maybe, ReasonVideoFormat, "video/mp4"},
		{"a phone's MOV", "mov", phone(), Yes, "", "video/mp4"},
		{"AVCHD", "mts", avchd(), No, ReasonContainer, ""},
		{"MXF", "mxf", &Source{Container: "mxf", Video: &Video{Codec: "h264", Chroma: "4:2:2", BitDepth: 10}}, No, ReasonContainer, ""},
		{"ProRes in MOV", "mov", &Source{Container: "mov,mp4,m4a,3gp,3g2,mj2", Video: &Video{Codec: "prores", Chroma: "4:2:2", BitDepth: 10}}, No, ReasonVideoCodec, "video/mp4"},
		{"VP9 in WebM", "webm", &Source{Container: "matroska,webm", Video: &Video{Codec: "vp9", Chroma: "4:2:0", BitDepth: 8}, Audio: &Audio{Codec: "opus"}}, Yes, "", "video/webm"},
		{"H.264 in MKV", "mkv", &Source{Container: "matroska,webm", Video: &Video{Codec: "h264", Chroma: "4:2:0", BitDepth: 8}}, Yes, "", "video/x-matroska"},
		{"PCM sound beside a playable picture", "mov", &Source{Container: "mov,mp4,m4a,3gp,3g2,mj2", Video: &Video{Codec: "h264", Chroma: "4:2:0", BitDepth: 8}, Audio: &Audio{Codec: "pcm_s16le"}}, Maybe, ReasonAudioCodec, "video/mp4"},
		{"High 10 H.264", "mp4", &Source{Container: "mov,mp4,m4a,3gp,3g2,mj2", Video: &Video{Codec: "h264", Chroma: "4:2:0", BitDepth: 10}}, Maybe, ReasonVideoFormat, "video/mp4"},
		{"MPEG-2 in MPEG-PS", "mpg", &Source{Container: "mpeg", Video: &Video{Codec: "mpeg2video"}}, No, ReasonContainer, ""},
		{"an MP4 that is MPEG-TS inside", "mp4", &Source{Container: "mpegts", Video: &Video{Codec: "h264", Chroma: "4:2:0", BitDepth: 8}}, No, ReasonContainer, ""},
		{"no probe, an MP4", "mp4", nil, Maybe, ReasonUnknown, "video/mp4"},
		{"no probe, an AVI", "avi", nil, No, ReasonContainer, ""},
		{"no probe, a WMV", "WMV", nil, No, ReasonContainer, ""},
	}
	for _, c := range cases {
		v, why := Direct(c.ext, c.src)
		if v != c.want || why != c.why {
			t.Errorf("%s: %s (%s), want %s (%s)", c.name, v, why, c.want, c.why)
		}
		if ct := ContentType(c.ext, c.src); ct != c.ct {
			t.Errorf("%s: served as %q, want %q", c.name, ct, c.ct)
		}
	}
}

// Every kind the viewer opens has a container family or none on purpose.
func TestExtensions(t *testing.T) {
	exts := Extensions()
	if !slices.IsSorted(exts) {
		t.Fatal("Extensions is sorted (the manifest lists them in this order)")
	}
	for _, e := range []string{"mp4", "mov", "mxf", "mts", "m2ts", "avi", "mkv", "webm", "wmv"} {
		if !slices.Contains(exts, e) {
			t.Errorf(".%s is missing", e)
		}
	}
	if slices.Contains(exts, "ts") || slices.Contains(exts, "mod") {
		t.Fatal(".ts and .mod are source code more often than video")
	}
}

// ── qualities and sizes ────────────────────────────────────────────────

func TestQualities(t *testing.T) {
	cases := []struct {
		name string
		src  *Source
		want []int
	}{
		{"4K", xavc(), []int{1080, 720, 480}},
		{"1080p", avchd(), []int{1080, 720, 480}},
		{"720p", web(), []int{720, 480}},
		{"a turned 1080p phone video", phone(), []int{1080, 720, 480}},
		{"a 640x360 clip", &Source{Video: &Video{Width: 640, Height: 360}}, []int{360}},
		{"a 321x241 clip", &Source{Video: &Video{Width: 321, Height: 241}}, []int{240}},
		{"no probe", nil, []int{1080, 720, 480}},
		{"a size the probe did not say", &Source{Video: &Video{Codec: "h264"}}, []int{1080, 720, 480}},
		{"sound only", &Source{Audio: &Audio{Codec: "aac"}}, []int{}},
	}
	for _, c := range cases {
		if got := Qualities(c.src); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if q := DefaultQuality([]int{1080, 720, 480}, KindQSV); q != 1080 {
		t.Errorf("on graphics hardware the highest: %d", q)
	}
	if q := DefaultQuality([]int{1080, 720, 480}, KindNone); q != 720 {
		t.Errorf("on the processor 720p: %d", q)
	}
	if q := DefaultQuality([]int{360}, KindNone); q != 360 {
		t.Errorf("a small clip's own size: %d", q)
	}
	if q := DefaultQuality([]int{}, KindNone); q != 0 {
		t.Errorf("nothing offered: %d", q)
	}
}

func TestSize(t *testing.T) {
	cases := []struct {
		name string
		src  *Source
		q    int
		w, h int
	}{
		{"UHD to 1080p", xavc(), 1080, 1920, 1080},
		{"UHD to 480p", xavc(), 480, 854, 480},
		{"DCI 4K to 1080p", &Source{Video: &Video{Width: 4096, Height: 2160}}, 1080, 2048, 1080},
		{"a turned phone video to 720p", phone(), 720, 720, 1280},
		{"portrait to 480p", &Source{Video: &Video{Width: 1080, Height: 1920}}, 480, 480, 854},
		{"unknown size", &Source{Video: &Video{}}, 720, 0, 0},
	}
	for _, c := range cases {
		w, h := Size(c.src, c.q)
		if w != c.w || h != c.h {
			t.Errorf("%s: %dx%d, want %dx%d", c.name, w, h, c.w, c.h)
		}
		if w%2 != 0 || h%2 != 0 {
			t.Errorf("%s: %dx%d has an odd side", c.name, w, h)
		}
	}
}

func TestOutputFPS(t *testing.T) {
	cases := []struct {
		fps  float64
		kind string
		want string
	}{
		{50, KindNone, "25"},
		{50, KindQSV, "50"},
		{59.94, KindNone, "29.97"},
		{59.94, KindVAAPI, "59.94"},
		{120, KindNVENC, "60"},
		{120, KindNone, "30"},
		{23.976023976, KindNone, "23.976"},
		{30, KindNone, "30"},
	}
	for _, c := range cases {
		s := &Source{Video: &Video{FPS: c.fps}}
		if got := rate(OutputFPS(s, c.kind)); got != c.want {
			t.Errorf("%v on %s: %s, want %s", c.fps, c.kind, got, c.want)
		}
	}
	if OutputFPS(&Source{Video: &Video{}}, KindNone) != 0 || OutputFPS(nil, KindNone) != 0 {
		t.Fatal("a rate the source does not say stays unsaid")
	}
}

func TestVideoKbps(t *testing.T) {
	for _, c := range []struct {
		q    int
		fps  float64
		want int
	}{{1080, 25, 8000}, {720, 25, 4350}, {480, 25, 2350}, {1080, 50, 12000}, {144, 25, 500}} {
		if got := VideoKbps(c.q, c.fps); got != c.want {
			t.Errorf("%dp at %v: %d, want %d", c.q, c.fps, got, c.want)
		}
	}
}

func TestLikelyInterlaced(t *testing.T) {
	if !LikelyInterlaced(avchd()) {
		t.Error("AVCHD 1080 at 25 in MPEG-TS")
	}
	p50 := avchd()
	p50.Video.FPS = 50
	if LikelyInterlaced(p50) {
		t.Error("1080p50 is progressive")
	}
	if LikelyInterlaced(xavc()) || LikelyInterlaced(web()) || LikelyInterlaced(nil) {
		t.Error("an MP4 is taken as progressive")
	}
	if !LikelyInterlaced(&Source{Container: "mxf", Video: &Video{Codec: "mpeg2video", Width: 1920, Height: 1080, FPS: 25}}) {
		t.Error("MPEG-2")
	}
	// ffprobe's field order, when it says one, decides.
	said := avchd()
	said.Video.FieldOrder = "progressive"
	if LikelyInterlaced(said) {
		t.Error("an AVCHD clip ffprobe calls progressive")
	}
	tff := xavc()
	tff.Video.FieldOrder = "tt"
	if !LikelyInterlaced(tff) {
		t.Error("an MP4 ffprobe calls top field first")
	}
}

// ── the hardware ───────────────────────────────────────────────────────

func TestChoose(t *testing.T) {
	cases := []struct {
		name   string
		caps   *wire.MediaCapabilities
		want   string
		src    *Source
		kind   string
		forced string
		err    error
	}{
		// The Celeron N5095 of issue #145: VA-API and Quick Sync both work.
		{"auto is filex's preferred", caps(KindQSV, KindQSV, KindVAAPI), KindAuto, xavc(), KindQSV, "", nil},
		{"auto with VA-API preferred", caps(KindVAAPI, KindQSV, KindVAAPI), "", xavc(), KindVAAPI, "", nil},
		{"auto without working hardware", caps(KindNone), KindAuto, xavc(), KindNone, "", nil},
		{"VA-API asked outright", caps(KindQSV, KindQSV, KindVAAPI), KindVAAPI, xavc(), KindVAAPI, "", nil},
		{"the processor asked outright", caps(KindQSV, KindQSV), KindNone, xavc(), KindNone, "", nil},
		{"hardware that does not work", caps(KindQSV, KindQSV), KindNVENC, xavc(), "", "", ErrHWUnavailable},
		{"NVENC", caps(KindNVENC, KindNVENC), KindAuto, xavc(), KindNVENC, "", nil},
		{"a turned picture on hardware", caps(KindQSV, KindQSV), KindAuto, phone(), KindNone, ForcedRotation, nil},
		{"a turned picture with no hardware", caps(KindNone), KindAuto, phone(), KindNone, "", nil},
		{"not a kind", caps(KindNone), "/dev/dri/renderD128", xavc(), "", "", ErrHWUnknown},
		{"no probe", caps(KindQSV, KindQSV), KindAuto, nil, KindQSV, "", nil},
	}
	for _, c := range cases {
		ch, err := Choose(c.caps, c.want, c.src)
		if c.err != nil {
			if !errors.Is(err, c.err) {
				t.Errorf("%s: %v, want %v", c.name, err, c.err)
			}
			continue
		}
		if err != nil || ch.Kind != c.kind || ch.Forced != c.forced || ch.Encoder != Encoder(c.kind) {
			t.Errorf("%s: %+v %v, want %s forced %q", c.name, ch, err, c.kind, c.forced)
		}
	}

	off := caps(KindNone)
	off.Transcode = false
	if _, err := Choose(off, KindAuto, xavc()); !errors.Is(err, ErrNoTranscode) {
		t.Errorf("no ffmpeg: %v", err)
	}
	noX264 := caps(KindNone)
	noX264.Encoders = []string{"aac", "libx265"}
	if _, err := Choose(noX264, KindAuto, xavc()); !errors.Is(err, ErrNoEncoder) {
		t.Errorf("no H.264 encoder: %v", err)
	}
	// A preferred kind whose ffmpeg lacks its H.264 encoder is passed over.
	noH264VAAPI := caps(KindVAAPI, KindVAAPI, KindQSV)
	noH264VAAPI.Encoders = []string{"aac", "h264_qsv", "libx264"}
	info := noH264VAAPI.HWAccel[KindVAAPI]
	info.Encoders = []string{"hevc_vaapi"}
	noH264VAAPI.HWAccel[KindVAAPI] = info
	if ch, err := Choose(noH264VAAPI, KindAuto, xavc()); err != nil || ch.Kind != KindQSV {
		t.Errorf("VA-API without h264_vaapi: %+v %v", ch, err)
	}
	if got := Kinds(caps(KindQSV, KindQSV, KindVAAPI)); !slices.Equal(got, []string{KindQSV, KindVAAPI, KindNone}) {
		t.Errorf("kinds %v", got)
	}
	unsaid := caps(KindNone)
	unsaid.Encoders = nil
	if !Usable(unsaid, KindNone) {
		t.Error("a server that lists no encoders is taken to have libx264")
	}
}

// ── the conversion ─────────────────────────────────────────────────────

// Whatever the source, kind and quality, filex takes the options: they are
// held to mediacmd, the host's own rule, and no value carries a path.
func TestBuild_EveryConversionIsOneFilexTakes(t *testing.T) {
	sources := map[string]*Source{
		"xavc": xavc(), "hlg": hlg(), "pq": pq(), "phone": phone(), "avchd": avchd(), "web": web(), "unknown": nil,
		"small":      {Video: &Video{Index: 0, Codec: "h264", Width: 640, Height: 360, FPS: 60}},
		"sound only": {Audio: &Audio{Index: 0, Codec: "pcm_s16le", Channels: 1}},
		"silent":     {Video: &Video{Index: 3, Codec: "prores", Width: 1920, Height: 1080, FPS: 23.976}},
	}
	for name, src := range sources {
		qs := Qualities(src)
		if len(qs) == 0 {
			qs = []int{0}
		}
		for _, kind := range []string{KindVAAPI, KindQSV, KindNVENC, KindNone} {
			for _, q := range qs {
				tc, err := Build(src, kind, q)
				if err != nil {
					t.Fatalf("%s on %s at %d: %v", name, kind, q, err)
				}
				if err := mediacmd.CheckArgs(tc.Args); err != nil {
					t.Errorf("%s on %s at %d: filex refuses %q: %v", name, kind, q, tc.Args, err)
				}
				flat, err := BuildFlat(src, kind, q)
				if err != nil {
					t.Fatalf("%s on %s at %d, flat: %v", name, kind, q, err)
				}
				if err := mediacmd.CheckArgs(flat.Args); err != nil {
					t.Errorf("%s on %s at %d, flat: filex refuses %q: %v", name, kind, q, flat.Args, err)
				}
				for _, a := range tc.Args {
					if strings.ContainsAny(a, "/\\") || strings.Contains(a, "..") {
						t.Errorf("%s on %s: %q", name, kind, a)
					}
				}
				for _, own := range []string{"-i", "-f", "-ss", "-movflags", "-y", "-hwaccel", "-init_hw_device", "-filter_hw_device"} {
					if slices.Contains(tc.Args, own) {
						t.Errorf("%s on %s: %s is filex's to write", name, kind, own)
					}
				}
			}
		}
	}
}

// The file of issue #145 on the N5095's Quick Sync at 1080p: frames the
// graphics may or may not have decoded become 8-bit 4:2:0 1920x1080 for
// h264_qsv; PCM becomes AAC stereo.
func TestBuild_XAVCOnQuickSync(t *testing.T) {
	tc, err := Build(xavc(), KindQSV, 1080)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-map", "0:0", "-map", "0:1",
		"-vf", "format=nv12|qsv,hwupload=extra_hw_frames=16,scale_qsv=w=1920:h=1080:format=nv12",
		"-c:v", "h264_qsv", "-preset", "veryfast", "-profile:v", "high",
		"-b:v", "12000k", "-maxrate", "18000k", "-bufsize", "24000k", "-g", "100",
		"-c:a", "aac", "-b:a", "160k", "-ac", "2", "-ar", "48000",
		"-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1", "-max_muxing_queue_size", "1024",
	}
	if !slices.Equal(tc.Args, want) {
		t.Fatalf("args\n%q\nwant\n%q", tc.Args, want)
	}
	if tc.Width != 1920 || tc.Height != 1080 || tc.FPS != 50 || tc.Encoder != "h264_qsv" || tc.Deinterlaced {
		t.Fatalf("%+v", tc)
	}
}

func TestBuild_TheGraphOfEachKind(t *testing.T) {
	graphOf := func(tc *Transcode) string {
		i := slices.Index(tc.Args, "-vf")
		if i < 0 {
			t.Fatalf("no -vf in %q", tc.Args)
		}
		return tc.Args[i+1]
	}
	cases := []struct {
		kind, graph, encoder string
	}{
		{KindVAAPI, "format=nv12|vaapi,hwupload,scale_vaapi=w=1280:h=720:format=nv12", "h264_vaapi"},
		{KindNVENC, "format=nv12|cuda,hwupload,scale_cuda=w=1280:h=720:format=nv12", "h264_nvenc"},
		// The processor: half the frames, scaled fast, 8-bit 4:2:0.
		{KindNone, "yadif=deint=interlaced,fps=25,scale=w=1280:h=720:flags=fast_bilinear,format=yuv420p", "libx264"},
	}
	for _, c := range cases {
		tc, err := Build(xavc(), c.kind, 720)
		if err != nil {
			t.Fatal(err)
		}
		if g := graphOf(tc); g != c.graph {
			t.Errorf("%s: %s, want %s", c.kind, g, c.graph)
		}
		if i := slices.Index(tc.Args, "-c:v"); i < 0 || tc.Args[i+1] != c.encoder {
			t.Errorf("%s: %q", c.kind, tc.Args)
		}
	}
	sw, _ := Build(xavc(), KindNone, 720)
	if !slices.Contains(sw.Args, "-crf") || slices.Contains(sw.Args, "-b:v") {
		t.Errorf("the processor encodes to a quality under a ceiling: %q", sw.Args)
	}

	// AVCHD 1080i: deinterlaced on the hardware before it is scaled.
	for kind, deint := range map[string]string{KindVAAPI: "deinterlace_vaapi=auto=1,scale_vaapi", KindQSV: "vpp_qsv=deinterlace=1,scale_qsv", KindNVENC: "yadif_cuda=deint=interlaced,scale_cuda"} {
		tc, _ := Build(avchd(), kind, 720)
		if !strings.Contains(graphOf(tc), deint) || !tc.Deinterlaced {
			t.Errorf("%s: %s", kind, graphOf(tc))
		}
	}
	// A source filex could not probe: the first streams, the height asked
	// for, the width in proportion.
	tc, err := Build(nil, KindNone, 480)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tc.Args[:4], []string{"-map", "0:v:0", "-map", "0:a:0?"}) || !strings.Contains(graphOf(tc), "scale=w=-2:h=480") {
		t.Errorf("unknown source: %q", tc.Args)
	}
}

// Only PQ and HLG are tone-mapped; on the graphics only PQ on VA-API
// (tonemap_vaapi takes HDR10's metadata, which HLG has not).
func TestToneMapOf(t *testing.T) {
	for _, c := range []struct {
		name string
		src  *Source
		kind string
		want string
	}{
		{"SDR", xavc(), KindVAAPI, ""},
		{"SDR on the processor", web(), KindNone, ""},
		{"unknown", nil, KindVAAPI, ""},
		{"sound only", &Source{Audio: &Audio{Index: 0, Codec: "flac", Channels: 2}}, KindNone, ""},
		{"PQ on VA-API", pq(), KindVAAPI, ToneMapGPU},
		{"PQ on Quick Sync", pq(), KindQSV, ToneMapProcessor},
		{"PQ on NVENC", pq(), KindNVENC, ToneMapProcessor},
		{"PQ on the processor", pq(), KindNone, ToneMapProcessor},
		{"HLG on VA-API", hlg(), KindVAAPI, ToneMapProcessor},
		{"HLG on Quick Sync", hlg(), KindQSV, ToneMapProcessor},
		{"HLG on the processor", hlg(), KindNone, ToneMapProcessor},
	} {
		if got := ToneMapOf(c.src, c.kind); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBuild_HDRIsToneMappedToSDR(t *testing.T) {
	graphOf := func(tc *Transcode) string {
		i := slices.Index(tc.Args, "-vf")
		if i < 0 {
			t.Fatalf("no -vf in %q", tc.Args)
		}
		return tc.Args[i+1]
	}
	cpu := func(transfer string) string {
		return "zscale=tin=" + transfer + ":min=bt2020nc:pin=bt2020:rin=tv:t=linear:p=bt2020:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv"
	}
	cases := []struct {
		name    string
		src     *Source
		kind    string
		q       int
		toneMap string
		fps     float64
		graph   string
	}{
		// The file of issue #145 in HLG on the N5095's VA-API: scaled to
		// 10-bit on the graphics, tone-mapped on the processor at 1080p,
		// at the processor's pace (25 of 50 frames), uploaded for
		// h264_vaapi.
		{"HLG on VA-API", hlg(), KindVAAPI, 1080, ToneMapProcessor, 25,
			"fps=25,format=p010le|vaapi,hwupload,scale_vaapi=w=1920:h=1080:format=p010le,hwdownload,format=p010le," + cpu(TransferHLG) + ",format=nv12,hwupload"},
		// HDR10 on VA-API: all on the graphics, every frame kept.
		{"PQ on VA-API", pq(), KindVAAPI, 1080, ToneMapGPU, 23.976,
			"format=p010le|vaapi,hwupload,scale_vaapi=w=1920:h=1080:format=p010le,tonemap_vaapi=format=nv12:t=bt709:m=bt709:p=bt709"},
		// Quick Sync and NVENC take the processor's 8-bit 4:2:0 themselves.
		{"PQ on Quick Sync", pq(), KindQSV, 1080, ToneMapProcessor, 23.976,
			"format=p010le|qsv,hwupload=extra_hw_frames=16,scale_qsv=w=1920:h=1080:format=p010le,hwdownload,format=p010le," + cpu(TransferPQ) + ",format=nv12"},
		{"PQ on NVENC", pq(), KindNVENC, 720, ToneMapProcessor, 23.976,
			"format=p010le|cuda,hwupload,scale_cuda=w=1280:h=720:format=p010le,hwdownload,format=p010le," + cpu(TransferPQ) + ",format=nv12"},
		{"HLG on Quick Sync", hlg(), KindQSV, 720, ToneMapProcessor, 25,
			"fps=25,format=p010le|qsv,hwupload=extra_hw_frames=16,scale_qsv=w=1280:h=720:format=p010le,hwdownload,format=p010le," + cpu(TransferHLG) + ",format=nv12"},
		// On the processor: scaled, then tone-mapped, then 8-bit 4:2:0.
		{"HLG on the processor", hlg(), KindNone, 720, ToneMapProcessor, 25,
			"yadif=deint=interlaced,fps=25,scale=w=1280:h=720:flags=fast_bilinear," + cpu(TransferHLG) + ",format=yuv420p"},
		{"PQ on the processor", pq(), KindNone, 480, ToneMapProcessor, 23.976,
			"yadif=deint=interlaced,scale=w=854:h=480:flags=fast_bilinear," + cpu(TransferPQ) + ",format=yuv420p"},
	}
	for _, c := range cases {
		tc, err := Build(c.src, c.kind, c.q)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if tc.ToneMap != c.toneMap || tc.FPS != c.fps {
			t.Errorf("%s: tone map %q at %v fps, want %q at %v", c.name, tc.ToneMap, tc.FPS, c.toneMap, c.fps)
		}
		if g := graphOf(tc); g != c.graph {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, g, c.graph)
		}
	}

	// An SDR picture is converted exactly as before, on every kind.
	for _, kind := range []string{KindVAAPI, KindQSV, KindNVENC, KindNone} {
		sdr, err := Build(xavc(), kind, 1080)
		if err != nil {
			t.Fatal(err)
		}
		flat, err := BuildFlat(xavc(), kind, 1080)
		if err != nil {
			t.Fatal(err)
		}
		if sdr.ToneMap != "" || strings.Contains(graphOf(sdr), "tonemap") || strings.Contains(graphOf(sdr), "p010le") || !slices.Equal(sdr.Args, flat.Args) {
			t.Errorf("SDR on %s: %s", kind, graphOf(sdr))
		}
	}

	// Flat: HDR converted as SDR would be, at the kind's own pace.
	flat, err := BuildFlat(hlg(), KindVAAPI, 1080)
	if err != nil {
		t.Fatal(err)
	}
	if flat.ToneMap != "" || flat.FPS != 50 || graphOf(flat) != "format=nv12|vaapi,hwupload,scale_vaapi=w=1920:h=1080:format=nv12" {
		t.Errorf("flat: %+v %s", flat, graphOf(flat))
	}
}

func TestBuild_SoundAndSilence(t *testing.T) {
	sound, err := Build(&Source{Audio: &Audio{Index: 2, Codec: "pcm_s24le", Channels: 4}}, KindNone, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sound.Args, "-vn") || slices.Contains(sound.Args, "-vf") || !slices.Contains(sound.Args, "0:2") {
		t.Errorf("sound only: %q", sound.Args)
	}
	silent, err := Build(&Source{Video: &Video{Index: 0, Codec: "prores", Width: 1920, Height: 1080, FPS: 25}}, KindQSV, 720)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(silent.Args, "-an") || slices.Contains(silent.Args, "-c:a") {
		t.Errorf("no sound: %q", silent.Args)
	}
}

func TestBuild_Refuses(t *testing.T) {
	if _, err := Build(web(), KindNone, 1080); !errors.Is(err, ErrQuality) {
		t.Errorf("a 720p video offers no 1080p: %v", err)
	}
	if _, err := Build(web(), "auto", 720); !errors.Is(err, ErrHWUnknown) {
		t.Errorf("Build takes a kind Choose chose, never auto: %v", err)
	}
}
