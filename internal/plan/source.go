// Package plan decides how a video is played: whether the browser is likely
// to play the file as it is (a direct stream), which qualities a conversion
// offers, which hardware converts it, and the ffmpeg output options of one
// conversion. It is pure - no host, no I/O - so every rule is tested in
// plan_test.go, and the options it writes are held there to the very rule
// filex holds them to (pluginkit/mediacmd).
package plan

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// Source is what the player needs to know of a file: the container, its
// length, and the one video and one audio stream it plays. It is read from
// filex's media_probe (FromProbe), handed to the page, and handed back with
// an `open` call so a quality change does not run ffprobe again - which is
// why Check holds it to sane bounds before anything is built from it.
type Source struct {
	// Container is ffprobe's format name ("mov,mp4,m4a,3gp,3g2,mj2").
	Container string  `json:"container,omitempty"`
	DurationS float64 `json:"duration_s,omitempty"`
	Size      int64   `json:"size,omitempty"`
	BitRate   int64   `json:"bit_rate,omitempty"`
	// Video and Audio are the streams a conversion maps; nil when the file
	// has none.
	Video *Video `json:"video,omitempty"`
	Audio *Audio `json:"audio,omitempty"`
	// VideoStreams, AudioStreams and Subtitles count what the file holds; a
	// conversion carries one video and one audio stream and no subtitles.
	VideoStreams int `json:"video_streams"`
	AudioStreams int `json:"audio_streams"`
	Subtitles    int `json:"subtitles"`
}

// Video is the video stream a conversion maps.
type Video struct {
	// Index is the stream's index in the file (`-map 0:<index>`).
	Index    int    `json:"index"`
	Codec    string `json:"codec"`
	Profile  string `json:"profile,omitempty"`
	PixFmt   string `json:"pix_fmt,omitempty"`
	Chroma   string `json:"chroma,omitempty"`
	BitDepth int    `json:"bit_depth,omitempty"`
	// Width and Height are the coded size, before Rotation.
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FPS    float64 `json:"fps,omitempty"`
	// Rotation is the display rotation in degrees, 0, 90, 180 or 270.
	Rotation int `json:"rotation,omitempty"`
	// FieldOrder is ffprobe's: "progressive", or "tt", "bb", "tb", "bt"
	// for an interlaced picture; "" when ffprobe does not say.
	FieldOrder    string `json:"field_order,omitempty"`
	ColorTransfer string `json:"color_transfer,omitempty"`
	BitRate       int64  `json:"bit_rate,omitempty"`
}

// Audio is the audio stream a conversion maps.
type Audio struct {
	Index      int    `json:"index"`
	Codec      string `json:"codec"`
	Profile    string `json:"profile,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	Layout     string `json:"layout,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	Language   string `json:"language,omitempty"`
}

// imageCodecs are the "video" streams that are a still picture: the cover
// art an MP4 or a Matroska file carries next to its real video.
var imageCodecs = map[string]bool{"mjpeg": true, "png": true, "bmp": true, "gif": true, "webp": true, "jpegls": true}

// FromProbe is the Source of a probe: the default video stream (a moving
// one before a cover picture), else the first; the default audio stream,
// else the first.
func FromProbe(p *wire.MediaProbe) Source {
	s := Source{
		Container:    p.Container,
		DurationS:    p.DurationS,
		Size:         p.Size,
		BitRate:      p.BitRate,
		VideoStreams: len(p.Video),
		AudioStreams: len(p.Audio),
		Subtitles:    len(p.Subtitles),
	}
	if v := pickVideo(p.Video); v != nil {
		s.Video = &Video{
			Index: v.Index, Codec: v.Codec, Profile: v.Profile, PixFmt: v.PixFmt, Chroma: v.Chroma,
			BitDepth: v.BitDepth, Width: v.Width, Height: v.Height, FPS: v.FPS,
			Rotation: normalRotation(v.Rotation), FieldOrder: v.FieldOrder, ColorTransfer: v.ColorTransfer,
			BitRate: v.BitRate,
		}
	}
	if a := pickAudio(p.Audio); a != nil {
		s.Audio = &Audio{
			Index: a.Index, Codec: a.Codec, Profile: a.Profile, Channels: a.Channels,
			Layout: a.Layout, SampleRate: a.SampleRate, Language: a.Language,
		}
	}
	return s
}

func pickVideo(vs []wire.MediaVideoStream) *wire.MediaVideoStream {
	var first, firstMoving *wire.MediaVideoStream
	for i := range vs {
		v := &vs[i]
		moving := !imageCodecs[strings.ToLower(v.Codec)]
		if v.Default && moving {
			return v
		}
		if first == nil {
			first = v
		}
		if firstMoving == nil && moving {
			firstMoving = v
		}
	}
	if firstMoving != nil {
		return firstMoving
	}
	return first
}

func pickAudio(as []wire.MediaAudioStream) *wire.MediaAudioStream {
	for i := range as {
		if as[i].Default {
			return &as[i]
		}
	}
	if len(as) > 0 {
		return &as[0]
	}
	return nil
}

// normalRotation is a rotation in degrees as one of 0, 90, 180, 270 (a
// display matrix may say -90).
func normalRotation(r int) int {
	r %= 360
	if r < 0 {
		r += 360
	}
	switch {
	case r < 45 || r >= 315:
		return 0
	case r < 135:
		return 90
	case r < 225:
		return 180
	}
	return 270
}

// Display is the size the picture is shown at: the coded size, turned by
// its rotation. 0, 0 without a video stream.
func (s *Source) Display() (w, h int) {
	if s == nil || s.Video == nil {
		return 0, 0
	}
	if s.Video.Rotation == 90 || s.Video.Rotation == 270 {
		return s.Video.Height, s.Video.Width
	}
	return s.Video.Width, s.Video.Height
}

// ShortSide is the smaller of the displayed width and height - what "1080p"
// measures, for a portrait video as for a landscape one.
func (s *Source) ShortSide() int {
	w, h := s.Display()
	return min(w, h)
}

// Rotated reports whether the picture is turned when it is shown.
func (s *Source) Rotated() bool {
	return s != nil && s.Video != nil && s.Video.Rotation != 0
}

// The transfers of an HDR picture, as ffprobe names them.
const (
	// TransferPQ is HDR10's (SMPTE ST 2084).
	TransferPQ = "smpte2084"
	// TransferHLG is hybrid log-gamma's (ARIB STD-B67), what cameras record
	// HDR in.
	TransferHLG = "arib-std-b67"
)

// HDR reports whether the picture is HDR10 (PQ) or HLG. A conversion makes
// SDR H.264, so it tone-maps such a picture (ToneMapOf); converted without
// (BuildFlat) it looks pale, and the page says so.
func (s *Source) HDR() bool {
	if s == nil || s.Video == nil {
		return false
	}
	switch s.Video.ColorTransfer {
	case TransferPQ, TransferHLG:
		return true
	}
	return false
}

// nameRe is a codec, profile, pixel format or layout name as ffprobe writes
// them. Names only steer the plan and never reach ffmpeg, so the bound is
// loose: printable, at most 128 characters.
var nameRe = regexp.MustCompile(`^[^\x00-\x1f\x7f]{0,128}$`)

// ErrSource is a Source handed back by the page that is not one FromProbe
// could have made.
var ErrSource = errors.New("not a source the probe could have answered")

// Check holds a Source the page handed back to what a probe could answer.
// Nothing of it reaches ffmpeg but numbers (the stream indexes, the size,
// the frame rate), and those are bounded here; the names only steer the
// plan's choices.
func (s *Source) Check() error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrSource, what) }
	if !nameRe.MatchString(s.Container) {
		return bad("container")
	}
	if !finite(s.DurationS) || s.DurationS < 0 || s.DurationS > 31*24*3600 {
		return bad("duration_s")
	}
	if s.Size < 0 || s.BitRate < 0 || s.VideoStreams < 0 || s.AudioStreams < 0 || s.Subtitles < 0 ||
		s.VideoStreams > 4096 || s.AudioStreams > 4096 || s.Subtitles > 4096 {
		return bad("counts")
	}
	if v := s.Video; v != nil {
		switch {
		case v.Index < 0 || v.Index > 4095:
			return bad("video.index")
		case v.Width < 0 || v.Width > 16384 || v.Height < 0 || v.Height > 16384:
			return bad("video size")
		case !finite(v.FPS) || v.FPS < 0 || v.FPS > 1000:
			return bad("video.fps")
		case v.Rotation != 0 && v.Rotation != 90 && v.Rotation != 180 && v.Rotation != 270:
			return bad("video.rotation")
		case v.BitDepth < 0 || v.BitDepth > 16 || v.BitRate < 0:
			return bad("video.bit_depth")
		}
		for _, n := range []string{v.Codec, v.Profile, v.PixFmt, v.Chroma, v.FieldOrder, v.ColorTransfer} {
			if !nameRe.MatchString(n) {
				return bad("video names")
			}
		}
	}
	if a := s.Audio; a != nil {
		switch {
		case a.Index < 0 || a.Index > 4095:
			return bad("audio.index")
		case a.Channels < 0 || a.Channels > 64 || a.SampleRate < 0 || a.SampleRate > 768000:
			return bad("audio format")
		}
		for _, n := range []string{a.Codec, a.Profile, a.Layout, a.Language} {
			if !nameRe.MatchString(n) {
				return bad("audio names")
			}
		}
	}
	return nil
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }
