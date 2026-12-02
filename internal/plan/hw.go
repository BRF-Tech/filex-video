package plan

import (
	"errors"
	"slices"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// The kinds of hardware a conversion runs on (wire.MediaHW*). Software is
// "none": the processor decodes, scales and encodes.
const (
	KindVAAPI = wire.MediaHWVAAPI
	KindQSV   = wire.MediaHWQSV
	KindNVENC = wire.MediaHWNVENC
	KindNone  = wire.MediaHWNone
	KindAuto  = wire.MediaHWAuto
)

// Encoder is the H.264 encoder a kind converts with. Every browser that
// plays a conversion (Chrome, Edge, Firefox) plays H.264 in MP4.
func Encoder(kind string) string {
	switch kind {
	case KindVAAPI:
		return "h264_vaapi"
	case KindQSV:
		return "h264_qsv"
	case KindNVENC:
		return "h264_nvenc"
	}
	return "libx264"
}

// hwOrder is the order the kinds are tried in after filex's own preferred
// one: the order filex itself tries them in.
var hwOrder = []string{KindVAAPI, KindQSV, KindNVENC}

// Usable reports whether a conversion can run on kind here: filex's trial
// encode with that hardware worked and its ffmpeg has the kind's H.264
// encoder. The processor needs libx264; a server that lists no encoders at
// all (it did not say) is given the benefit of the doubt.
func Usable(caps *wire.MediaCapabilities, kind string) bool {
	if caps == nil || !caps.Transcode {
		return false
	}
	enc := Encoder(kind)
	if kind == KindNone {
		return len(caps.Encoders) == 0 || slices.Contains(caps.Encoders, enc)
	}
	info, ok := caps.HWAccel[kind]
	if !ok || !info.Available {
		return false
	}
	return slices.Contains(info.Encoders, enc) || slices.Contains(caps.Encoders, enc)
}

// Kinds are the kinds a conversion can run on here, the hardware first (in
// the order Choose tries them), the processor last.
func Kinds(caps *wire.MediaCapabilities) []string {
	var out []string
	if caps == nil || !caps.Transcode {
		return out
	}
	if p := caps.Preferred; p != KindNone && p != "" && Usable(caps, p) {
		out = append(out, p)
	}
	for _, k := range hwOrder {
		if !slices.Contains(out, k) && Usable(caps, k) {
			out = append(out, k)
		}
	}
	if Usable(caps, KindNone) {
		out = append(out, KindNone)
	}
	return out
}

// Why a choice is not what was asked for.
const (
	// ForcedRotation: a rotated picture is turned by ffmpeg's own software
	// filters, which do not take frames held by the graphics, so it is
	// converted on the processor.
	ForcedRotation = "rotation"
)

// Choice is the kind a conversion runs on.
type Choice struct {
	Kind    string `json:"kind"`
	Encoder string `json:"encoder"`
	// Forced says why it is not the kind asked for ("rotation"), or "".
	Forced string `json:"forced,omitempty"`
}

// The reasons a conversion cannot be chosen.
var (
	// ErrNoTranscode: filex converts nothing here (no ffmpeg, or the
	// administrator switched conversions off).
	ErrNoTranscode = errors.New("this server converts no videos")
	// ErrNoEncoder: ffmpeg is there, but with no H.264 encoder that works.
	ErrNoEncoder = errors.New("this server's ffmpeg has no H.264 encoder that works")
	// ErrHWUnavailable: the kind asked for outright does not work here.
	ErrHWUnavailable = errors.New("that hardware does not work on this server")
	// ErrHWUnknown: not a kind.
	ErrHWUnknown = errors.New("not a kind of hardware: auto, vaapi, qsv, nvenc or none")
)

// Choose is the kind a conversion of s runs on when want is asked for:
// "auto" (or "") is filex's preferred kind when it is usable, else the next
// usable hardware, else the processor; a kind named outright must be usable.
// A rotated picture converts on the processor whatever was asked
// (ForcedRotation).
func Choose(caps *wire.MediaCapabilities, want string, s *Source) (Choice, error) {
	switch want {
	case "", KindAuto, KindVAAPI, KindQSV, KindNVENC, KindNone:
	default:
		return Choice{}, ErrHWUnknown
	}
	if caps == nil || !caps.Transcode {
		return Choice{}, ErrNoTranscode
	}
	kinds := Kinds(caps)
	if len(kinds) == 0 {
		return Choice{}, ErrNoEncoder
	}
	if s.Rotated() {
		if !slices.Contains(kinds, KindNone) {
			return Choice{}, ErrNoEncoder
		}
		c := Choice{Kind: KindNone, Encoder: Encoder(KindNone)}
		asked := want
		if asked == "" || asked == KindAuto {
			asked = kinds[0]
		}
		if asked != KindNone {
			c.Forced = ForcedRotation
		}
		return c, nil
	}
	if want == "" || want == KindAuto {
		return Choice{Kind: kinds[0], Encoder: Encoder(kinds[0])}, nil
	}
	if !slices.Contains(kinds, want) {
		return Choice{}, ErrHWUnavailable
	}
	return Choice{Kind: want, Encoder: Encoder(want)}, nil
}
