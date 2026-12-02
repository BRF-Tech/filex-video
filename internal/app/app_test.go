package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/plugintest"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"

	filexvideo "github.com/brf-tech/filex-video"
	"github.com/brf-tech/filex-video/internal/plan"
)

// The app against plugintest's fake filex: the manifest's permissions are
// the grant and the fake judges every stream request the way filex does
// (the call it comes from, the mode, the hardware, the ffmpeg options by the
// host's own rule, the limits), so a request filex would refuse fails here.

// The fake host is the app's Host as it is: the method names are pluginkit's.
var _ Host = (*plugintest.Host)(nil)

func harness(t *testing.T) *plugintest.Harness {
	t.Helper()
	m := filexvideo.Manifest()
	return plugintest.NewFor(m, func(h *plugintest.Host) *pluginkit.Plugin { return New(h, m).Plugin() })
}

// xavcProbe is a Sony XAVC HS clip as filex's ffprobe reports it (issue
// #145): 4K HEVC 4:2:2 10-bit at 50 frames a second, PCM sound, a timecode
// track filex leaves out.
func xavcProbe() *pluginkit.MediaProbe {
	return &pluginkit.MediaProbe{
		DurationS: 1830.48, Container: "mov,mp4,m4a,3gp,3g2,mj2", BitRate: 205_000_000, Size: 46_900_000_000,
		Video: []pluginkit.MediaVideoStream{{
			Index: 0, Codec: "hevc", Profile: "Rext", PixFmt: "yuv422p10le", Chroma: "4:2:2", BitDepth: 10,
			Width: 3840, Height: 2160, FPS: 50, ColorTransfer: "arib-std-b67", Default: true,
		}},
		Audio:     []pluginkit.MediaAudioStream{{Index: 1, Codec: "pcm_s24be", Channels: 2, Layout: "stereo", SampleRate: 48000, Default: true}},
		Subtitles: []pluginkit.MediaSubtitleInfo{},
	}
}

// n5095 is the QNAP TS-664's Celeron N5095 in filex's full image: VA-API and
// Quick Sync both pass filex's trial, Quick Sync is not preferred.
func n5095() *pluginkit.MediaCapabilities {
	return &pluginkit.MediaCapabilities{
		Transcode: true, Probe: true, Preferred: plan.KindVAAPI,
		HWAccel: map[string]pluginkit.MediaHWInfo{
			plan.KindVAAPI: {Available: true, Encoders: []string{"h264_vaapi", "hevc_vaapi"}},
			plan.KindQSV:   {Available: true, Encoders: []string{"h264_qsv", "hevc_qsv"}},
			plan.KindNVENC: {Reason: "this ffmpeg was built without NVENC"},
		},
		Encoders: []string{"aac", "h264_qsv", "h264_vaapi", "hevc_qsv", "hevc_vaapi", "libx264"},
		Limits:   pluginkit.MediaLimits{MaxTranscodes: 2, MaxTranscodesPerUser: 1, MaxSessionsPerUser: 8, IdleTimeoutS: 300, SessionTTLS: 14400},
	}
}

func clip(name, mime string) plugintest.File {
	return plugintest.File{Name: name, Mime: mime, Data: []byte("not really a video")}
}

// call makes the page's call and decodes the answer into T, failing on a
// refusal.
func call[T any](t *testing.T, h *plugintest.Harness, method string, params any) T {
	t.Helper()
	out, err := h.UICall("player", method, params)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	if len(out.Error) > 0 {
		t.Fatalf("%s refused: %v", method, out.Error)
	}
	b, err := json.Marshal(out.Result)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v in %s", method, err, b)
	}
	return v
}

// refused makes the page's call and answers the sentence it is refused
// with.
func refused(t *testing.T, h *plugintest.Harness, method string, params any) wire.Text {
	t.Helper()
	out, err := h.UICall("player", method, params)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	if len(out.Error) == 0 {
		t.Fatalf("%s was answered %v, want a refusal", method, out.Result)
	}
	return out.Error
}

// ── probe ──────────────────────────────────────────────────────────────

func TestProbe_TheFileOfIssue145(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	h.Host.MediaProbeFn = func(string) (*pluginkit.MediaProbe, error) { return xavcProbe(), nil }
	h.Select(clip("C0042.MP4", "video/mp4"))

	a := call[ProbeAnswer](t, h, MethodProbe, nil)
	if a.Problem != "" || a.Source == nil || a.Source.Video == nil || a.Source.Video.Chroma != "4:2:2" || a.Source.Audio == nil {
		t.Fatalf("answer %+v", a)
	}
	if a.Ext != "mp4" || a.Direct != plan.Maybe || a.DirectReason != plan.ReasonVideoFormat || a.ContentType != "video/mp4" {
		t.Fatalf("direct: %+v", a)
	}
	if !a.HDR {
		t.Fatal("HLG is said, the conversion makes SDR")
	}
	tr := a.Transcode
	if !tr.Available || tr.Auto != plan.KindVAAPI || !slices.Equal(tr.Kinds, []string{plan.KindVAAPI, plan.KindQSV, plan.KindNone}) {
		t.Fatalf("transcode %+v", tr)
	}
	if !slices.Equal(tr.Qualities, []int{1080, 720, 480}) || tr.DefaultQuality != 1080 || tr.SoftwareQuality != 720 {
		t.Fatalf("qualities %+v", tr)
	}
	if tr.Limits.MaxTranscodes != 2 || tr.Busy {
		t.Fatalf("limits %+v", tr)
	}
}

// filex's slim image: no ffmpeg, no ffprobe. A direct stream still works,
// so the page tries it; the answer says a conversion cannot be had.
func TestProbe_NoFFmpeg(t *testing.T) {
	h := harness(t)
	c := n5095()
	c.Transcode, c.Probe, c.Reason = false, false, "ffmpeg was not found"
	h.Host.MediaCaps = c
	h.Select(clip("holiday.mov", "application/octet-stream"))

	a := call[ProbeAnswer](t, h, MethodProbe, nil)
	if a.Problem != "probe_unavailable" || a.Source != nil {
		t.Fatalf("answer %+v", a)
	}
	if a.Direct != plan.Maybe || a.ContentType != "video/mp4" {
		t.Fatalf("a .mov is still tried as it is, served as MP4 (the catalogue's type is generic): %+v", a)
	}
	if a.Transcode.Available || a.Transcode.Reason != "no_ffmpeg" {
		t.Fatalf("transcode %+v", a.Transcode)
	}

	off := n5095()
	off.Transcode, off.Limits.MaxTranscodes, off.Reason = false, 0, "the administrator allows no transcodes"
	h.Host.MediaCaps = off
	if a := call[ProbeAnswer](t, h, MethodProbe, nil); a.Transcode.Reason != "off" {
		t.Fatalf("switched off: %+v", a.Transcode)
	}
}

func TestProbe_AFileFFprobeCannotRead(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	h.Host.MediaProbeFn = func(string) (*pluginkit.MediaProbe, error) {
		return nil, &pluginkit.HostError{Code: wire.ErrInvalid, Message: "moov atom not found"}
	}
	h.Select(clip("broken.mxf", "application/mxf"))
	a := call[ProbeAnswer](t, h, MethodProbe, nil)
	if a.Problem != "invalid" || !strings.Contains(a.Detail, "moov") || a.Direct != plan.No || a.ContentType != "" {
		t.Fatalf("answer %+v", a)
	}
}

func TestProbe_Busy(t *testing.T) {
	h := harness(t)
	c := n5095()
	c.Active = pluginkit.MediaActive{Transcodes: 2}
	h.Host.MediaCaps = c
	h.Host.MediaProbeFn = func(string) (*pluginkit.MediaProbe, error) { return xavcProbe(), nil }
	h.Select(clip("C0042.MP4", "video/mp4"))
	if a := call[ProbeAnswer](t, h, MethodProbe, nil); !a.Transcode.Busy {
		t.Fatalf("two conversions of other people run: %+v", a.Transcode)
	}
}

func TestProbe_WithoutAFile(t *testing.T) {
	h := harness(t)
	if txt := refused(t, h, MethodProbe, nil); txt["en"] == "" || txt["tr"] == "" {
		t.Fatalf("refusal %v", txt)
	}
}

// ── open ───────────────────────────────────────────────────────────────

// The page tries the file as it is first: a direct session, served as the
// type browsers expect for the container.
func TestOpen_Direct(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	h.Select(clip("C0042.MP4", "video/mp4"))

	a := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "direct"})
	if a.Problem != "" || a.Mode != "direct" || a.ContentType != "video/mp4" || !strings.HasPrefix(a.URL, "/_appui/_media/video/") || a.Session == "" {
		t.Fatalf("answer %+v", a)
	}
	if len(h.Host.Streams) != 1 || h.Host.Streams[0].Request.ContentType != "video/mp4" {
		t.Fatalf("streams %+v", h.Host.Streams)
	}

	// A container no browser plays is not opened as it is.
	h.Select(clip("A001.MXF", "application/mxf"))
	if a := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "direct"}); a.Problem != "not_direct" {
		t.Fatalf("mxf: %+v", a)
	}
}

// Issue #145 end to end: the browser could not decode the file, the page
// asks for 1080p on auto, and the N5095's VA-API converts it.
func TestOpen_TranscodeTheFileOfIssue145(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	probes := 0
	h.Host.MediaProbeFn = func(string) (*pluginkit.MediaProbe, error) { probes++; return xavcProbe(), nil }
	h.Select(clip("C0042.MP4", "video/mp4"))
	p := call[ProbeAnswer](t, h, MethodProbe, nil)

	a := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode", "quality": 1080, "hwaccel": "auto", "source": p.Source})
	if a.Problem != "" || a.Mode != "transcode" || a.HWAccel != plan.KindVAAPI || a.Encoder != "h264_vaapi" || a.ContentType != "video/mp4" {
		t.Fatalf("answer %+v", a)
	}
	// HLG: scaled on the graphics, tone-mapped to SDR on the processor, at
	// the processor's pace (25 of 50 frames a second).
	if a.Quality != 1080 || a.Width != 1920 || a.Height != 1080 || a.FPS != 25 || a.ToneMap != plan.ToneMapProcessor {
		t.Fatalf("output %+v", a)
	}
	if probes != 1 {
		t.Fatalf("the source handed back spares a probe: %d probes", probes)
	}
	st := h.Host.Streams[len(h.Host.Streams)-1]
	if st.Request.HWAccel != plan.KindVAAPI || !slices.Contains(st.Request.Args, "h264_vaapi") || !slices.Contains(st.Request.Args, "0:1") {
		t.Fatalf("request %+v", st.Request)
	}
	if i := slices.Index(st.Request.Args, "-vf"); i < 0 || !strings.Contains(st.Request.Args[i+1], "tonemap=tonemap=hable") {
		t.Fatalf("not tone-mapped: %q", st.Request.Args)
	}

	// Flat, the page's last try: no tone mapping, the graphics' own pace.
	a = call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode", "quality": 1080, "source": p.Source, "flat": true})
	if a.Problem != "" || a.ToneMap != "" || a.FPS != 50 {
		t.Fatalf("flat %+v", a)
	}
	st = h.Host.Streams[len(h.Host.Streams)-1]
	if i := slices.Index(st.Request.Args, "-vf"); i < 0 || strings.Contains(st.Request.Args[i+1], "tonemap") {
		t.Fatalf("flat is tone-mapped: %q", st.Request.Args)
	}

	// Without the source, open probes the file itself.
	a = call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode", "hwaccel": "none"})
	if a.Problem != "" || a.HWAccel != plan.KindNone || a.Encoder != "libx264" || a.Quality != 720 || probes != 2 {
		t.Fatalf("on the processor, at its default: %+v (%d probes)", a, probes)
	}
}

// The person's limit is one conversion: a second one in this app replaces
// the first (filex ends it as "replaced"); the server's limit held by other
// people is "busy", and a refused open ends nothing.
func TestOpen_Limits(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	h.Host.MediaProbeFn = func(string) (*pluginkit.MediaProbe, error) { return xavcProbe(), nil }
	h.Select(clip("C0042.MP4", "video/mp4"))

	first := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode", "quality": 720})
	second := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode", "quality": 480})
	if first.Problem != "" || second.Problem != "" {
		t.Fatalf("%+v %+v", first, second)
	}
	s := call[StateAnswer](t, h, MethodState, map[string]any{"session": first.Session})
	if s.Open || s.Ended != wire.MediaEndedReplaced {
		t.Fatalf("the first: %+v", s)
	}

	c := n5095()
	c.Active = pluginkit.MediaActive{Transcodes: 2}
	h.Host.MediaCaps = c
	busy := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode", "quality": 720})
	if busy.Problem != "busy" {
		t.Fatalf("busy: %+v", busy)
	}
	if s := call[StateAnswer](t, h, MethodState, map[string]any{"session": second.Session}); !s.Open {
		t.Fatalf("a refused open ended the open one: %+v", s)
	}
}

func TestOpen_Refusals(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	h.Host.MediaProbeFn = func(string) (*pluginkit.MediaProbe, error) { return xavcProbe(), nil }
	h.Select(clip("C0042.MP4", "video/mp4"))

	cases := []struct {
		name   string
		params map[string]any
		want   string
	}{
		{"hardware that does not work", map[string]any{"mode": "transcode", "hwaccel": "nvenc"}, "hw_unavailable"},
		{"a device path", map[string]any{"mode": "transcode", "hwaccel": "/dev/dri/renderD128"}, "invalid"},
		{"a quality the file does not offer", map[string]any{"mode": "transcode", "quality": 1440}, "quality"},
		{"a source no probe answers", map[string]any{"mode": "transcode", "source": map[string]any{"video": map[string]any{"index": 0, "codec": "hevc", "width": 3840, "height": 2160, "rotation": 45}}}, "invalid"},
	}
	for _, c := range cases {
		if a := call[OpenAnswer](t, h, MethodOpen, c.params); a.Problem != c.want {
			t.Errorf("%s: %+v, want %s", c.name, a, c.want)
		}
	}
	if txt := refused(t, h, MethodOpen, map[string]any{"mode": "hls"}); txt["en"] == "" {
		t.Error("an unknown mode is a page this module does not know")
	}
	if txt := refused(t, h, MethodOpen, map[string]any{"mode": "transcode", "args": []string{"-report"}}); txt["en"] == "" {
		t.Error("the page never writes ffmpeg options: an unknown member is refused")
	}

	off := n5095()
	off.Transcode = false
	h.Host.MediaCaps = off
	if a := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode"}); a.Problem != "no_transcode" {
		t.Errorf("no ffmpeg: %+v", a)
	}
}

// A turned phone video converts on the processor even where hardware
// works, and the answer says why.
func TestOpen_ARotatedPicture(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	h.Host.MediaProbeFn = func(string) (*pluginkit.MediaProbe, error) {
		p := xavcProbe()
		p.Video[0].Codec, p.Video[0].Chroma, p.Video[0].BitDepth, p.Video[0].Rotation = "h264", "4:2:0", 8, 90
		p.Video[0].Width, p.Video[0].Height, p.Video[0].FPS = 1920, 1080, 30
		return p, nil
	}
	h.Select(clip("IMG_0001.MOV", "video/quicktime"))
	a := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "transcode", "quality": 720})
	if a.Problem != "" || a.HWAccel != plan.KindNone || a.Forced != plan.ForcedRotation || a.Width != 720 || a.Height != 1280 {
		t.Fatalf("answer %+v", a)
	}
}

// ── state and close ────────────────────────────────────────────────────

// cappedLink is filex on a share link with a download limit: such a link
// does not stream (link_capped, direct or transcode, nothing spent), and a
// probe still answers. plugintest does not play a share link.
type cappedLink struct{}

func (cappedLink) MediaCapabilitiesGet() (*pluginkit.MediaCapabilities, error) { return n5095(), nil }
func (cappedLink) MediaProbeFile(string, int) (*pluginkit.MediaProbe, error) {
	return xavcProbe(), nil
}
func (cappedLink) MediaStreamOpen(pluginkit.MediaStreamRequest) (*pluginkit.MediaStream, error) {
	return nil, &pluginkit.HostError{Code: wire.ErrLinkCapped, Message: "a share link with a download limit does not stream"}
}
func (cappedLink) MediaStreamStateGet(string) (*pluginkit.MediaStreamState, error) {
	return nil, &pluginkit.HostError{Code: wire.ErrNotFound, Message: "no such session"}
}
func (cappedLink) MediaStreamClose(string) error { return nil }

// On a share link the module is told the file by its place in the link; a
// link with a download limit opens no stream, and the page is told so.
func TestOpen_AShareLinkWithADownloadLimit(t *testing.T) {
	a := New(cappedLink{}, filexvideo.Manifest())
	in := func(mode string) *wire.UICallInput {
		return &wire.UICallInput{
			ViewID: "player", Method: "open", Params: json.RawMessage(`{"mode":"` + mode + `"}`),
			Context: wire.CallContext{Link: true, Inputs: []wire.FileRef{{Ref: "f1", Name: "C0001.MP4", PathRel: "C0001.MP4"}}},
		}
	}
	for _, mode := range []string{"direct", "transcode"} {
		out, err := a.Open(in(mode))
		if err != nil {
			t.Fatal(err)
		}
		if got := out.(*OpenAnswer); got.Problem != "link_capped" || got.Session != "" {
			t.Fatalf("%s on a capped link: %+v", mode, got)
		}
	}
	probe, err := a.Probe(in("direct"))
	if err != nil {
		t.Fatal(err)
	}
	if p := probe.(*ProbeAnswer); p.Problem != "" || p.Source == nil || !p.Transcode.Available {
		t.Fatalf("the probe on a link: %+v", p)
	}
}

func TestStateAndClose(t *testing.T) {
	h := harness(t)
	h.Host.MediaCaps = n5095()
	h.Select(clip("C0042.MP4", "video/mp4"))
	a := call[OpenAnswer](t, h, MethodOpen, map[string]any{"mode": "direct"})

	if s := call[StateAnswer](t, h, MethodState, map[string]any{"session": a.Session}); !s.Open || s.Ended != "" {
		t.Fatalf("open: %+v", s)
	}
	h.Host.EndStream(a.Session, wire.MediaEndedIdle)
	if s := call[StateAnswer](t, h, MethodState, map[string]any{"session": a.Session}); s.Open || s.Ended != wire.MediaEndedIdle {
		t.Fatalf("idle: %+v", s)
	}
	if c := call[CloseAnswer](t, h, MethodClose, map[string]any{"session": a.Session}); !c.Closed {
		t.Fatalf("closing an ended session is not an error: %+v", c)
	}
	if s := call[StateAnswer](t, h, MethodState, map[string]any{"session": "ms-nobody"}); s.Problem != "not_found" {
		t.Fatalf("an unknown session: %+v", s)
	}
	if c := call[CloseAnswer](t, h, MethodClose, map[string]any{"session": "ms-nobody"}); c.Closed || c.Problem != "not_found" {
		t.Fatalf("closing an unknown session: %+v", c)
	}
	if txt := refused(t, h, MethodState, map[string]any{}); txt["en"] == "" {
		t.Fatal("a state without a session")
	}
	if txt := refused(t, h, MethodClose, map[string]any{"session": strings.Repeat("x", 200)}); txt["en"] == "" {
		t.Fatal("a session name past 128 characters")
	}
}

// exitHost answers one state: a conversion that ended as filex says.
type exitHost struct {
	cappedLink
	st pluginkit.MediaStreamState
}

func (h exitHost) MediaStreamStateGet(string) (*pluginkit.MediaStreamState, error) {
	st := h.st
	return &st, nil
}

// filex says why a conversion died (exit_reason): killed or out of memory
// reaches the page, which does not open it again as it was; a conversion
// filex stopped itself (a broken connection) has no reason.
func TestState_SaysWhyTheConversionDied(t *testing.T) {
	minus1 := -1
	for _, reason := range []string{wire.MediaExitOutOfMemory, wire.MediaExitKilled, ""} {
		a := New(exitHost{st: pluginkit.MediaStreamState{Open: true, LastExit: &minus1, ExitReason: reason}}, filexvideo.Manifest())
		out, err := a.State(&wire.UICallInput{ViewID: "player", Method: "state", Params: json.RawMessage(`{"session":"ms-1"}`)})
		if err != nil {
			t.Fatal(err)
		}
		s := out.(*StateAnswer)
		if s.ExitReason != reason || s.LastExit == nil || *s.LastExit != -1 {
			t.Fatalf("%q: %+v", reason, s)
		}
	}
}

func TestProblemOf(t *testing.T) {
	for code, want := range map[string]string{
		wire.ErrBusy: "busy", wire.ErrUnavailable: "unavailable", wire.ErrInvalid: "invalid",
		wire.ErrNotFound: "not_found", wire.ErrPermissionDenied: "denied", wire.ErrTimeout: "timeout",
		wire.ErrInternal: "failed", wire.ErrLinkCapped: "link_capped",
	} {
		if got := problemOf(&pluginkit.HostError{Code: code}); got != want {
			t.Errorf("%s: %s, want %s", code, got, want)
		}
	}
	if problemOf(errors.New("boom")) != "failed" {
		t.Error("an error that is not filex's")
	}
}
