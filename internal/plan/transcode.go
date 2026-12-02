package plan

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Ladder is the qualities a conversion offers, by the picture's short side.
// "Original" - the file itself, played directly - is not one of them.
var Ladder = []int{1080, 720, 480}

// Qualities are the qualities a conversion of s offers: the rungs of the
// Ladder that do not make the picture larger than it is. A picture smaller
// than the lowest rung offers its own size. Unknown size: the whole ladder.
// No video at all: none (only the sound is converted).
func Qualities(s *Source) []int {
	if s != nil && s.Video == nil {
		return []int{}
	}
	short := s.ShortSide()
	if short <= 0 {
		return slices.Clone(Ladder)
	}
	var out []int
	for _, q := range Ladder {
		if q <= short {
			out = append(out, q)
		}
	}
	if len(out) == 0 {
		// Its own short side, made even downwards: never larger.
		out = append(out, max(2, short-short%2))
	}
	return out
}

// DefaultQuality is the quality a conversion starts at: the highest offered
// on graphics hardware, 720p or lower on the processor (which keeps up with
// a 720p conversion where 1080p may stall). 0 when none is offered.
func DefaultQuality(qualities []int, kind string) int {
	if len(qualities) == 0 {
		return 0
	}
	if kind == KindNone {
		for _, q := range qualities {
			if q <= 720 {
				return q
			}
		}
	}
	return qualities[0]
}

// even rounds to the nearest even number, at least 2: H.264 in 4:2:0 wants
// even sides.
func even(x float64) int {
	n := int(math.Round(x/2)) * 2
	if n < 2 {
		n = 2
	}
	return n
}

// Size is the output size for quality q: the short side q, the long side in
// proportion, both even. 0, 0 when the source's size is not known.
func Size(s *Source, q int) (w, h int) {
	dw, dh := s.Display()
	if dw <= 0 || dh <= 0 || q <= 0 {
		return 0, 0
	}
	if dw >= dh {
		return even(float64(dw) * float64(q) / float64(dh)), even(float64(q))
	}
	return even(float64(q)), even(float64(dh) * float64(q) / float64(dw))
}

// OutputFPS is the frame rate a conversion writes: the source's, halved
// until it is at most 30 on the processor (which cannot encode 50 frames a
// second of 1080p in time on a small server) or 60 on graphics hardware.
// 0 when the source does not say.
func OutputFPS(s *Source, kind string) float64 {
	if s == nil || s.Video == nil || s.Video.FPS <= 0 {
		return 0
	}
	limit := 60.5
	if kind == KindNone {
		limit = 30.5
	}
	f := s.Video.FPS
	for f > limit {
		f /= 2
	}
	return f
}

// rate writes a frame rate the way an ffmpeg value may carry it: a decimal
// (29.97, 23.976, 25), never a fraction - a `/` is not allowed in a value.
func rate(f float64) string {
	r := math.Round(f*1000) / 1000
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// LikelyInterlaced reports whether the picture is interlaced and wants
// deinterlacing before it is scaled. ffprobe's field order decides when it
// says one; otherwise it is a guess: an MPEG-2 or DV picture, or a broadcast
// or camcorder size (480, 576, 1080) at 30 frames a second or fewer in
// MPEG-TS or MPEG-PS (AVCHD's .mts 1080i). The processor's deinterlacer only
// touches frames flagged interlaced in any case.
func LikelyInterlaced(s *Source) bool {
	if s == nil || s.Video == nil {
		return false
	}
	switch s.Video.FieldOrder {
	case "progressive":
		return false
	case "tt", "bb", "tb", "bt":
		return true
	}
	switch strings.ToLower(s.Video.Codec) {
	case "mpeg2video", "dvvideo":
		return true
	}
	c := strings.ToLower(s.Container)
	if c != "mpegts" && c != "mpeg" {
		return false
	}
	switch s.Video.Height {
	case 480, 576, 1080:
		return s.Video.FPS > 0 && s.Video.FPS <= 30.5
	}
	return false
}

// VideoKbps is the average bit rate a conversion aims at for quality q:
// 8 Mbit/s at 1080p, in proportion to the picture's area to the power of
// 3/4 below it (4.35 at 720p, 2.35 at 480p), half as much again above 30
// frames a second. At least 500 kbit/s.
func VideoKbps(q int, fps float64) int {
	if q <= 0 {
		q = 1080
	}
	k := 8000 * math.Pow(float64(q)/1080, 1.5)
	if fps > 30.5 {
		k *= 1.5
	}
	n := int(math.Round(k/50) * 50)
	return max(n, 500)
}

// AudioKbps is the AAC bit rate of a conversion: stereo at 160 kbit/s.
const AudioKbps = 160

// Transcode is one conversion: where it runs, what it makes, and the ffmpeg
// output options filex is asked to run it with.
type Transcode struct {
	Kind    string  `json:"kind"`
	Encoder string  `json:"encoder"`
	Quality int     `json:"quality"`
	Width   int     `json:"width,omitempty"`
	Height  int     `json:"height,omitempty"`
	FPS     float64 `json:"fps,omitempty"`
	Kbps    int     `json:"kbps,omitempty"`
	// Deinterlaced: the graph deinterlaces (always on the processor, which
	// passes progressive frames through; on graphics hardware only for a
	// LikelyInterlaced source).
	Deinterlaced bool `json:"deinterlaced,omitempty"`
	// ToneMap: how the graph turns an HDR picture into SDR (ToneMapGPU,
	// ToneMapProcessor), or "" for an SDR picture or a flat conversion.
	ToneMap string   `json:"tone_map,omitempty"`
	Args    []string `json:"-"`
}

// How an HDR picture becomes SDR.
const (
	// ToneMapGPU is tonemap_vaapi, on the graphics: VA-API and PQ only.
	// The filter tone-maps HDR10 by its mastering-display metadata and
	// fails every frame that has none - all of HLG, and an HDR10 file
	// written without it (which then fails over to the processor, as any
	// conversion the graphics fail does).
	ToneMapGPU = "gpu"
	// ToneMapProcessor is zscale and tonemap, on the processor, at the
	// output size: where the graphics run the conversion they scale first
	// (to 10-bit) and the processor tone-maps the smaller picture.
	ToneMapProcessor = "processor"
)

// ToneMapOf is how a conversion of s on kind tone-maps it: "" for an SDR
// picture (nothing changes), ToneMapGPU for PQ on VA-API, ToneMapProcessor
// for the rest.
func ToneMapOf(s *Source, kind string) string {
	if !s.HDR() {
		return ""
	}
	if kind == KindVAAPI && s.Video.ColorTransfer == TransferPQ {
		return ToneMapGPU
	}
	return ToneMapProcessor
}

// ErrQuality is a quality the source does not offer.
var ErrQuality = errors.New("not a quality this video offers")

// Build is the conversion of s at quality q on kind: H.264 (8-bit 4:2:0, the
// one every browser plays, whatever the source's chroma and depth) and AAC
// stereo in the fragmented MP4 filex writes around it, an HDR picture
// tone-mapped to SDR (ToneMapOf). s nil is a source filex could not probe:
// the first video and audio streams, the height q, the width in proportion.
// The options are output options only - filex writes the hardware flags,
// the start, the input and the container - and every one is on mediacmd's
// list.
func Build(s *Source, kind string, q int) (*Transcode, error) {
	return build(s, kind, q, true)
}

// BuildFlat is Build without tone mapping: an HDR picture converted as it
// is, pale. The page's last try where the tone-mapping filters fail on a
// server (an ffmpeg built without zimg, a driver without HDR).
func BuildFlat(s *Source, kind string, q int) (*Transcode, error) {
	return build(s, kind, q, false)
}

func build(s *Source, kind string, q int, toneMap bool) (*Transcode, error) {
	switch kind {
	case KindVAAPI, KindQSV, KindNVENC, KindNone:
	default:
		return nil, ErrHWUnknown
	}
	qs := Qualities(s)
	hasVideo := s == nil || s.Video != nil
	if hasVideo && !slices.Contains(qs, q) {
		return nil, ErrQuality
	}
	t := &Transcode{Kind: kind, Encoder: Encoder(kind)}
	var args []string
	if hasVideo {
		t.Quality = q
		t.Width, t.Height = Size(s, q)
		pace := kind
		if toneMap {
			t.ToneMap = ToneMapOf(s, kind)
			// The processor tone-maps every frame: it keeps the
			// processor's pace even when the graphics encode.
			if t.ToneMap == ToneMapProcessor {
				pace = KindNone
			}
		}
		t.FPS = OutputFPS(s, pace)
		t.Kbps = VideoKbps(q, t.FPS)
		t.Deinterlaced = kind == KindNone || LikelyInterlaced(s)
		if s == nil {
			args = append(args, "-map", "0:v:0")
		} else {
			args = append(args, "-map", "0:"+strconv.Itoa(s.Video.Index))
		}
	}
	switch {
	case s == nil:
		args = append(args, "-map", "0:a:0?")
	case s.Audio != nil:
		args = append(args, "-map", "0:"+strconv.Itoa(s.Audio.Index))
	}
	if hasVideo {
		// Frames are dropped only when the rate is halved: a filter that
		// keeps the source's rate would only round it (29.97 for 30000/1001).
		drop := ""
		if t.FPS > 0 && t.FPS < s.Video.FPS {
			drop = rate(t.FPS)
		}
		transfer := ""
		if s != nil {
			transfer = s.Video.ColorTransfer
		}
		args = append(args, "-vf", graph(t, transfer, q, drop))
		args = append(args, videoArgs(t)...)
	} else {
		args = append(args, "-vn")
	}
	if s == nil || s.Audio != nil {
		args = append(args, "-c:a", "aac", "-b:a", strconv.Itoa(AudioKbps)+"k", "-ac", "2", "-ar", "48000")
	} else {
		args = append(args, "-an")
	}
	args = append(args, "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1", "-max_muxing_queue_size", "1024")
	t.Args = args
	return t, nil
}

// graph is the video filter graph. On graphics hardware it works whether
// the hardware decoded the source or the processor did (filex's hardware
// flags make ffmpeg fall back to the processor for what the graphics cannot
// decode - 4:2:2 HEVC on older graphics and drivers, ProRes everywhere):
// `format=nv12|<hw>` passes hardware frames through and turns the
// processor's into 8-bit 4:2:0, `hwupload` uploads those and passes hardware
// frames on, and the hardware scaler makes the size and the 8-bit 4:2:0 the
// encoder takes.
//
// An HDR picture is tone-mapped after it is scaled, so the work is done on
// the smaller picture: the graphics scale to 10-bit (p010le) instead, then
// tonemap_vaapi makes 8-bit SDR on the graphics (ToneMapGPU), or the
// picture is downloaded, tone-mapped on the processor and handed to the
// encoder as 8-bit 4:2:0 (ToneMapProcessor; VA-API's encoder takes only
// frames on the graphics, so it is uploaded again there). transfer is the
// source's (TransferPQ, TransferHLG).
//
// drop is the rate frames are dropped to before they are scaled, or "" to
// keep every frame.
func graph(t *Transcode, transfer string, q int, drop string) string {
	w, h := "-2", strconv.Itoa(q)
	if t.Width > 0 && t.Height > 0 {
		w, h = strconv.Itoa(t.Width), strconv.Itoa(t.Height)
	}
	sw := "nv12"
	if t.ToneMap != "" {
		sw = "p010le"
	}
	// processor tone-maps the scaled picture the graphics hold.
	processor := func(upload bool) []string {
		g := append([]string{"hwdownload", "format=p010le"}, toneMapCPU(transfer)...)
		g = append(g, "format=nv12")
		if upload {
			g = append(g, "hwupload")
		}
		return g
	}
	var f []string
	if t.Kind == KindNone {
		// On the processor, deinterlace first (a flagged frame only).
		f = append(f, "yadif=deint=interlaced")
	}
	if drop != "" {
		f = append(f, "fps="+drop)
	}
	switch t.Kind {
	case KindVAAPI:
		f = append(f, "format="+sw+"|vaapi", "hwupload")
		if t.Deinterlaced {
			f = append(f, "deinterlace_vaapi=auto=1")
		}
		f = append(f, "scale_vaapi=w="+w+":h="+h+":format="+sw)
		switch t.ToneMap {
		case ToneMapGPU:
			f = append(f, "tonemap_vaapi=format=nv12:t=bt709:m=bt709:p=bt709")
		case ToneMapProcessor:
			f = append(f, processor(true)...)
		}
	case KindQSV:
		f = append(f, "format="+sw+"|qsv", "hwupload=extra_hw_frames=16")
		if t.Deinterlaced {
			f = append(f, "vpp_qsv=deinterlace=1")
		}
		f = append(f, "scale_qsv=w="+w+":h="+h+":format="+sw)
		if t.ToneMap != "" {
			f = append(f, processor(false)...)
		}
	case KindNVENC:
		f = append(f, "format="+sw+"|cuda", "hwupload")
		if t.Deinterlaced {
			f = append(f, "yadif_cuda=deint=interlaced")
		}
		f = append(f, "scale_cuda=w="+w+":h="+h+":format="+sw)
		if t.ToneMap != "" {
			f = append(f, processor(false)...)
		}
	default:
		f = append(f, "scale=w="+w+":h="+h+":flags=fast_bilinear")
		if t.ToneMap != "" {
			f = append(f, toneMapCPU(transfer)...)
		}
		f = append(f, "format=yuv420p")
	}
	return strings.Join(f, ",")
}

// toneMapCPU turns an HDR picture (PQ or HLG, BT.2020) into BT.709 SDR on
// the processor: to linear light (100 nits nominal peak), to BT.709's
// primaries, Hable's curve with no desaturation (colours keep their hue),
// back to BT.709's gamma and matrix in limited range. The source's transfer,
// matrix and primaries are named rather than read from the frames, which a
// scaler on the way may not carry; so are the first step's output primaries
// (p=bt2020): left out, zscale takes them from the frame, and a frame that
// does not say fails with "no path between colorspaces".
func toneMapCPU(transfer string) []string {
	return []string{
		"zscale=tin=" + transfer + ":min=bt2020nc:pin=bt2020:rin=tv:t=linear:p=bt2020:npl=100",
		"format=gbrpf32le",
		"zscale=p=bt709",
		"tonemap=tonemap=hable:desat=0",
		"zscale=t=bt709:m=bt709:r=tv",
	}
}

// videoArgs are the encoder's options: a bit rate the network carries (an
// average, a ceiling, a buffer) and a key frame every two seconds, which is
// where filex's fragmented MP4 cuts a fragment - so the picture starts after
// two seconds at most.
func videoArgs(t *Transcode) []string {
	kbps := t.Kbps
	maxK, bufK := kbps*3/2, kbps*2
	gop := 50
	if t.FPS > 0 {
		gop = max(12, min(300, int(math.Round(t.FPS*2))))
	}
	k := func(n int) string { return strconv.Itoa(n) + "k" }
	switch t.Kind {
	case KindVAAPI:
		return []string{"-c:v", "h264_vaapi", "-profile:v", "high",
			"-b:v", k(kbps), "-maxrate", k(maxK), "-bufsize", k(bufK), "-g", strconv.Itoa(gop)}
	case KindQSV:
		return []string{"-c:v", "h264_qsv", "-preset", "veryfast", "-profile:v", "high",
			"-b:v", k(kbps), "-maxrate", k(maxK), "-bufsize", k(bufK), "-g", strconv.Itoa(gop)}
	case KindNVENC:
		return []string{"-c:v", "h264_nvenc", "-preset", "p4", "-profile:v", "high", "-rc", "vbr",
			"-b:v", k(kbps), "-maxrate", k(maxK), "-bufsize", k(bufK), "-g", strconv.Itoa(gop)}
	}
	// The processor: a quality (CRF) held under the same ceiling.
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-crf", "23",
		"-maxrate", k(maxK), "-bufsize", k(bufK), "-g", strconv.Itoa(gop)}
}
