// Package app is what the player's page asks its module (`fx.call(method)`):
// `probe` reads the file and the server once, `open` opens a stream session
// (the file as it is, or a conversion), `state` says why a session ended,
// and `close` ends one. It is assembled over a Host so the tests hand it
// plugintest's fake filex (app_test.go) and the module the real one
// (cmd/plugin). Every decision is internal/plan's; this package turns the
// page's questions into host calls and the host's answers into the page's.
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/brf-tech/filex-video/internal/plan"
	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// The calls the page makes.
const (
	MethodProbe = "probe"
	MethodOpen  = "open"
	MethodState = "state"
	MethodClose = "close"
)

// probeTimeoutS bounds ffprobe: a file is read from the storage over filex's
// loopback address, and a container with its index at the end (a camera's
// MP4) is read at both ends. It stays well inside the manifest's
// call_timeout_s (60), which the whole `probe` call runs under.
const probeTimeoutS = 30

// Host is what the app needs of filex: the streaming media host functions.
// The names and signatures are pluginkit's own, so *plugintest.Host is one.
type Host interface {
	MediaCapabilitiesGet() (*pluginkit.MediaCapabilities, error)
	MediaProbeFile(ref string, timeoutS int) (*pluginkit.MediaProbe, error)
	MediaStreamOpen(req pluginkit.MediaStreamRequest) (*pluginkit.MediaStream, error)
	MediaStreamStateGet(session string) (*pluginkit.MediaStreamState, error)
	MediaStreamClose(session string) error
}

// SDKHost is the real filex (pluginkit's host functions; inside wasm only).
type SDKHost struct{}

// MediaCapabilitiesGet is media_capabilities.
func (SDKHost) MediaCapabilitiesGet() (*pluginkit.MediaCapabilities, error) {
	return pluginkit.MediaCapabilitiesGet()
}

// MediaProbeFile is media_probe.
func (SDKHost) MediaProbeFile(ref string, timeoutS int) (*pluginkit.MediaProbe, error) {
	return pluginkit.MediaProbeFile(ref, timeoutS)
}

// MediaStreamOpen is media_stream_open.
func (SDKHost) MediaStreamOpen(req pluginkit.MediaStreamRequest) (*pluginkit.MediaStream, error) {
	return pluginkit.MediaStreamOpen(req)
}

// MediaStreamStateGet is media_stream_state.
func (SDKHost) MediaStreamStateGet(session string) (*pluginkit.MediaStreamState, error) {
	return pluginkit.MediaStreamStateGet(session)
}

// MediaStreamClose is media_stream_close.
func (SDKHost) MediaStreamClose(session string) error {
	return pluginkit.MediaStreamClose(session)
}

// App answers the page's calls.
type App struct {
	host     Host
	manifest wire.Manifest
}

// New is the app over host, describing manifest.
func New(host Host, manifest wire.Manifest) *App {
	return &App{host: host, manifest: manifest}
}

// Plugin is what pluginkit.Run registers.
func (a *App) Plugin() *pluginkit.Plugin {
	return &pluginkit.Plugin{
		Manifest: a.manifest,
		UI: map[string]pluginkit.UICallFunc{
			MethodProbe: a.Probe,
			MethodOpen:  a.Open,
			MethodState: a.State,
			MethodClose: a.Close,
		},
	}
}

// errNoFile: the page was opened without a file.
var errNoFile = &pluginkit.UIError{Text: wire.Text{
	"en": "The player was opened without a file.",
	"tr": "Oynatıcı bir dosya olmadan açıldı.",
}}

// errBadCall: the page sent parameters this module does not take - a page
// of another version, or a hand-made call.
var errBadCall = &pluginkit.UIError{Text: wire.Text{
	"en": "The player asked its module something it does not understand. Reload the page.",
	"tr": "Oynatıcı, modülüne anlamadığı bir şey sordu. Sayfayı yeniden yükleyin.",
}}

// firstFile is the file the page was opened with.
func firstFile(in *wire.UICallInput) (wire.FileRef, error) {
	if len(in.Context.Inputs) == 0 || in.Context.Inputs[0].Ref == "" {
		return wire.FileRef{}, errNoFile
	}
	return in.Context.Inputs[0], nil
}

// extOf is a file name's extension, lower-case, without its dot.
func extOf(name string) string {
	return strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
}

// params reads a call's parameters strictly: an unknown member is a page
// this module does not know, and is refused rather than half understood.
func params(raw json.RawMessage, into any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return errBadCall
	}
	return nil
}

// ── probe ──────────────────────────────────────────────────────────────

// ProbeAnswer is what `probe` answers the page: the file (Source, or why
// it could not be read: Problem), whether the browser is likely to play it
// as it is (Direct, DirectReason, and the type a direct stream is served
// as), and what a conversion can do here (Transcode).
type ProbeAnswer struct {
	Ext string `json:"ext"`
	// Problem: "" (read), probe_unavailable (no ffprobe on the server),
	// invalid (ffprobe cannot read it), timeout, unavailable (the storage
	// or ffprobe failed), denied.
	Problem string       `json:"problem,omitempty"`
	Detail  string       `json:"detail,omitempty"`
	Source  *plan.Source `json:"source,omitempty"`
	HDR     bool         `json:"hdr,omitempty"`
	// Direct is plan.Direct's verdict: yes, maybe or no.
	Direct       plan.Verdict `json:"direct"`
	DirectReason string       `json:"direct_reason,omitempty"`
	// ContentType is what a direct stream is served as; "" when no browser
	// plays the container.
	ContentType string    `json:"content_type,omitempty"`
	Transcode   Transcode `json:"transcode"`
}

// Transcode is what a conversion can do on this server for this file.
type Transcode struct {
	Available bool `json:"available"`
	// Reason when it is not: no_ffmpeg, off (the administrator allows no
	// conversion), no_encoder, capabilities (filex did not answer).
	Reason string `json:"reason,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Kinds are the kinds it can run on, hardware first, the processor
	// last; Auto is the one "auto" means for this file, and Forced why it
	// is not the first of Kinds ("rotation").
	Kinds  []string `json:"kinds"`
	Auto   string   `json:"auto,omitempty"`
	Forced string   `json:"forced,omitempty"`
	// Qualities are the short sides offered (1080, 720, 480); DefaultQuality
	// is where a conversion on Auto starts, SoftwareQuality where one on the
	// processor does.
	Qualities       []int `json:"qualities"`
	DefaultQuality  int   `json:"default_quality,omitempty"`
	SoftwareQuality int   `json:"software_quality,omitempty"`
	// Busy: every conversion the server allows is in use by somebody else
	// right now (a hint; `open` is what decides).
	Busy   bool                  `json:"busy,omitempty"`
	Limits pluginkit.MediaLimits `json:"limits"`
}

// Probe is the page's `probe` call.
func (a *App) Probe(in *wire.UICallInput) (any, error) {
	f, err := firstFile(in)
	if err != nil {
		return nil, err
	}
	ans := &ProbeAnswer{Ext: extOf(f.Name)}
	caps, cerr := a.host.MediaCapabilitiesGet()
	if cerr != nil {
		caps = nil
	}
	if caps != nil && !caps.Probe {
		ans.Problem, ans.Detail = "probe_unavailable", "ffprobe is not installed on the server"
	} else {
		p, perr := a.host.MediaProbeFile(f.Ref, probeTimeoutS)
		if perr != nil {
			ans.Problem, ans.Detail = problemOf(perr), perr.Error()
		} else {
			src := plan.FromProbe(p)
			ans.Source = &src
			ans.HDR = src.HDR()
		}
	}
	ans.Direct, ans.DirectReason = plan.Direct(ans.Ext, ans.Source)
	ans.ContentType = plan.ContentType(ans.Ext, ans.Source)
	ans.Transcode = offer(caps, cerr, ans.Source)
	return ans, nil
}

// offer is what a conversion can do, from the server's capabilities.
func offer(caps *pluginkit.MediaCapabilities, cerr error, src *plan.Source) Transcode {
	t := Transcode{Kinds: []string{}, Qualities: []int{}}
	switch {
	case cerr != nil || caps == nil:
		t.Reason = "capabilities"
		if cerr != nil {
			t.Detail = cerr.Error()
		}
		return t
	case !caps.Transcode:
		// filex says why in English for a log; the one thing the page needs
		// is whether an administrator switched conversions off (a limit of
		// 0) or ffmpeg is not there.
		t.Reason, t.Detail = "no_ffmpeg", caps.Reason
		if caps.Limits.MaxTranscodes == 0 && !strings.Contains(strings.ToLower(caps.Reason), "ffmpeg") {
			t.Reason = "off"
		}
		t.Limits = caps.Limits
		return t
	}
	t.Limits = caps.Limits
	t.Kinds = plan.Kinds(caps)
	choice, err := plan.Choose(caps, plan.KindAuto, src)
	if err != nil {
		t.Reason, t.Detail = "no_encoder", err.Error()
		return t
	}
	t.Available = true
	t.Auto, t.Forced = choice.Kind, choice.Forced
	t.Qualities = plan.Qualities(src)
	t.DefaultQuality = plan.DefaultQuality(t.Qualities, choice.Kind)
	t.SoftwareQuality = plan.DefaultQuality(t.Qualities, plan.KindNone)
	lim := caps.Limits.MaxTranscodes
	t.Busy = lim > 0 && caps.Active.Mine == 0 && caps.Active.Transcodes >= lim
	return t
}

// problemOf names a host error for the page.
func problemOf(err error) string {
	var he *pluginkit.HostError
	if errors.As(err, &he) {
		switch he.Code {
		case wire.ErrInvalid:
			return "invalid"
		case wire.ErrTimeout:
			return "timeout"
		case wire.ErrUnavailable:
			return "unavailable"
		case wire.ErrBusy:
			return "busy"
		case wire.ErrNotFound:
			return "not_found"
		case wire.ErrPermissionDenied:
			return "denied"
		case wire.ErrLinkCapped:
			return "link_capped"
		}
	}
	return "failed"
}

// ── open ───────────────────────────────────────────────────────────────

// OpenParams is what `open` is asked.
type OpenParams struct {
	// Mode is direct or transcode.
	Mode string `json:"mode"`
	// Quality is the short side of a conversion (one of the probe's
	// Qualities; 0 = its default for the kind).
	Quality int `json:"quality,omitempty"`
	// HWAccel is the hardware a conversion asks for: auto (default),
	// vaapi, qsv, nvenc or none.
	HWAccel string `json:"hwaccel,omitempty"`
	// Source is the probe's Source, handed back so a conversion does not
	// run ffprobe again; without it, `open` probes the file itself.
	Source *plan.Source `json:"source,omitempty"`
	// Flat converts an HDR picture without tone mapping (plan.BuildFlat):
	// the page's last try where tone mapping fails on this server.
	Flat bool `json:"flat,omitempty"`
}

// OpenAnswer is an open session, or why there is none (Problem).
type OpenAnswer struct {
	// Problem: busy (the server, or on a share link the link, runs its most
	// conversions), no_transcode, no_encoder, hw_unavailable, quality,
	// not_direct, unavailable (on a share link: no conversion left for
	// links), invalid, not_found, denied, link_capped (a share link with a
	// download limit, which does not stream), failed.
	Problem string `json:"problem,omitempty"`
	Detail  string `json:"detail,omitempty"`

	Session     string `json:"session,omitempty"`
	URL         string `json:"url,omitempty"`
	Mode        string `json:"mode,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	// ExpiresAt is RFC 3339; IdleTimeoutS the seconds without a byte read
	// after which filex ends the session.
	ExpiresAt    string `json:"expires_at,omitempty"`
	IdleTimeoutS int    `json:"idle_timeout_s,omitempty"`

	// A conversion's: the kind filex answered it runs on, the encoder, the
	// quality and size it makes, and why the kind is not the one asked for.
	HWAccel string  `json:"hwaccel,omitempty"`
	Encoder string  `json:"encoder,omitempty"`
	Quality int     `json:"quality,omitempty"`
	Width   int     `json:"width,omitempty"`
	Height  int     `json:"height,omitempty"`
	FPS     float64 `json:"fps,omitempty"`
	Kbps    int     `json:"kbps,omitempty"`
	Forced  string  `json:"forced,omitempty"`
	// ToneMap: how an HDR picture is made SDR (plan.ToneMapGPU,
	// plan.ToneMapProcessor); "" for SDR, or HDR converted flat.
	ToneMap string `json:"tone_map,omitempty"`
}

// Open is the page's `open` call.
func (a *App) Open(in *wire.UICallInput) (any, error) {
	f, err := firstFile(in)
	if err != nil {
		return nil, err
	}
	var p OpenParams
	if err := params(in.Params, &p); err != nil {
		return nil, err
	}
	if p.Source != nil {
		if err := p.Source.Check(); err != nil {
			return &OpenAnswer{Problem: "invalid", Detail: err.Error()}, nil
		}
	}
	switch p.Mode {
	case wire.MediaModeDirect:
		return a.openDirect(f, p), nil
	case wire.MediaModeTranscode:
		return a.openTranscode(f, p), nil
	}
	return nil, errBadCall
}

func (a *App) openDirect(f wire.FileRef, p OpenParams) *OpenAnswer {
	ext := extOf(f.Name)
	ct := plan.ContentType(ext, p.Source)
	if ct == "" {
		return &OpenAnswer{Problem: "not_direct", Detail: "no browser plays this container from an address"}
	}
	st, err := a.host.MediaStreamOpen(pluginkit.MediaStreamRequest{Ref: f.Ref, Mode: wire.MediaModeDirect, ContentType: ct})
	if err != nil {
		return &OpenAnswer{Problem: problemOf(err), Detail: err.Error()}
	}
	return answerOf(st)
}

func (a *App) openTranscode(f wire.FileRef, p OpenParams) *OpenAnswer {
	caps, err := a.host.MediaCapabilitiesGet()
	if err != nil {
		return &OpenAnswer{Problem: problemOf(err), Detail: err.Error()}
	}
	src := p.Source
	if src == nil && caps.Probe {
		// The page did not hand the probe back: probe here. A file ffprobe
		// cannot read now is converted as an unknown source (plan.Build's
		// nil), and ffmpeg says what it makes of it.
		if probed, perr := a.host.MediaProbeFile(f.Ref, probeTimeoutS); perr == nil {
			s := plan.FromProbe(probed)
			src = &s
		}
	}
	choice, err := plan.Choose(caps, p.HWAccel, src)
	if err != nil {
		return &OpenAnswer{Problem: chooseProblem(err), Detail: err.Error()}
	}
	q := p.Quality
	if q == 0 {
		q = plan.DefaultQuality(plan.Qualities(src), choice.Kind)
	}
	build := plan.Build
	if p.Flat {
		build = plan.BuildFlat
	}
	t, err := build(src, choice.Kind, q)
	if err != nil {
		if errors.Is(err, plan.ErrQuality) {
			return &OpenAnswer{Problem: "quality", Detail: fmt.Sprintf("%dp: %v", q, err)}
		}
		return &OpenAnswer{Problem: "invalid", Detail: err.Error()}
	}
	st, err := a.host.MediaStreamOpen(pluginkit.MediaStreamRequest{
		Ref: f.Ref, Mode: wire.MediaModeTranscode, HWAccel: choice.Kind, Args: t.Args,
	})
	if err != nil {
		p := problemOf(err)
		// Hardware filex stopped finding usable between the two calls is
		// refused as `unavailable`; the page says so. (`invalid` is a kind
		// filex does not know: Choose names only the kinds it reported.)
		if p == "unavailable" && choice.Kind != plan.KindNone {
			if now, cerr := a.host.MediaCapabilitiesGet(); cerr == nil && !plan.Usable(now, choice.Kind) {
				p = "hw_unavailable"
			}
		}
		return &OpenAnswer{Problem: p, Detail: err.Error()}
	}
	ans := answerOf(st)
	if ans.HWAccel == "" {
		ans.HWAccel = choice.Kind
	}
	ans.Encoder, ans.Quality, ans.Width, ans.Height = t.Encoder, t.Quality, t.Width, t.Height
	ans.FPS, ans.Kbps, ans.Forced, ans.ToneMap = t.FPS, t.Kbps, choice.Forced, t.ToneMap
	return ans
}

func chooseProblem(err error) string {
	switch {
	case errors.Is(err, plan.ErrNoTranscode):
		return "no_transcode"
	case errors.Is(err, plan.ErrNoEncoder):
		return "no_encoder"
	case errors.Is(err, plan.ErrHWUnavailable):
		return "hw_unavailable"
	}
	return "invalid"
}

func answerOf(st *pluginkit.MediaStream) *OpenAnswer {
	ans := &OpenAnswer{
		Session: st.Session, URL: st.URL, Mode: st.Mode, ContentType: st.ContentType,
		IdleTimeoutS: st.IdleTimeoutS, HWAccel: st.HWAccel,
	}
	if !st.ExpiresAt.IsZero() {
		ans.ExpiresAt = st.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return ans
}

// ── state and close ────────────────────────────────────────────────────

// SessionParams names a session.
type SessionParams struct {
	Session string `json:"session"`
}

func (p SessionParams) check() error {
	if p.Session == "" || len(p.Session) > 128 {
		return errBadCall
	}
	return nil
}

// StateAnswer is a session's state, or Problem not_found once filex has
// forgotten it (a minute after it ended).
type StateAnswer struct {
	Problem string `json:"problem,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Open    bool   `json:"open"`
	// Ended: closed, replaced, idle, expired, access or stopped.
	Ended     string `json:"ended,omitempty"`
	Running   bool   `json:"running,omitempty"`
	Runs      int    `json:"runs,omitempty"`
	BytesSent int64  `json:"bytes_sent,omitempty"`
	// LastExit is the last conversion's exit code (-1: filex stopped it),
	// absent before one ended.
	LastExit *int `json:"last_exit,omitempty"`
	// ExitReason says why the last conversion died when neither ffmpeg nor
	// filex ended it: killed (a signal) or out_of_memory (filex's memory
	// ran out), with LastExit -1. The page does not open it again as it was.
	ExitReason string `json:"exit_reason,omitempty"`
	// Stderr is the end of ffmpeg's error output, for the browser's
	// console; the page shows a sentence of its own.
	Stderr string `json:"stderr,omitempty"`
}

// State is the page's `state` call.
func (a *App) State(in *wire.UICallInput) (any, error) {
	var p SessionParams
	if err := params(in.Params, &p); err != nil {
		return nil, err
	}
	if err := p.check(); err != nil {
		return nil, err
	}
	st, err := a.host.MediaStreamStateGet(p.Session)
	if err != nil {
		return &StateAnswer{Problem: problemOf(err), Detail: err.Error()}, nil
	}
	return &StateAnswer{
		Open: st.Open, Ended: st.Ended, Running: st.Running, Runs: st.Runs,
		BytesSent: st.BytesSent, LastExit: st.LastExit, ExitReason: st.ExitReason, Stderr: st.StderrTail,
	}, nil
}

// CloseAnswer is what `close` answers: closed, or why not.
type CloseAnswer struct {
	Closed  bool   `json:"closed"`
	Problem string `json:"problem,omitempty"`
}

// Close is the page's `close` call: the player closes the session it no
// longer plays, so a conversion does not hold its place until it is idle.
func (a *App) Close(in *wire.UICallInput) (any, error) {
	var p SessionParams
	if err := params(in.Params, &p); err != nil {
		return nil, err
	}
	if err := p.check(); err != nil {
		return nil, err
	}
	if err := a.host.MediaStreamClose(p.Session); err != nil {
		return &CloseAnswer{Problem: problemOf(err)}, nil
	}
	return &CloseAnswer{Closed: true}, nil
}
