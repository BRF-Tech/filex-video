package plan

import "strings"

// Extensions are the kinds of file the player opens (the manifest's viewer
// view names exactly these; manifest_test.go holds the two together). `.ts`
// is left out on purpose: TypeScript sources share it, and a viewer that
// claimed it would open them in a video player. Cameras write MPEG-TS as
// `.mts`, `.m2ts` and `.m2t`, which are here.
func Extensions() []string {
	return []string{
		"3g2", "3gp", "asf", "avi", "dv", "f4v", "flv", "m2t", "m2ts", "m2v", "m4v", "mkv",
		"mov", "mp4", "mpeg", "mpg", "mts", "mxf", "ogv", "qt", "vob", "webm", "wmv",
	}
}

// Family is a container as browsers see it.
type Family string

const (
	// FamilyMP4 is ISO base media: .mp4, .m4v, .mov, .3gp and kin.
	FamilyMP4 Family = "mp4"
	// FamilyWebM is WebM.
	FamilyWebM Family = "webm"
	// FamilyMatroska is Matroska that does not say it is WebM.
	FamilyMatroska Family = "matroska"
	// FamilyOgg is Ogg.
	FamilyOgg Family = "ogg"
	// FamilyNone is a container no browser plays from an address: MXF,
	// MPEG-TS and MPEG-PS, AVI, ASF/WMV, FLV, DV, raw streams.
	FamilyNone Family = ""
)

var familyByExt = map[string]Family{
	"mp4": FamilyMP4, "m4v": FamilyMP4, "mov": FamilyMP4, "qt": FamilyMP4, "3gp": FamilyMP4,
	"3g2": FamilyMP4, "f4v": FamilyMP4,
	"webm": FamilyWebM, "mkv": FamilyMatroska, "ogv": FamilyOgg,
}

// FamilyOf is the container family of a file: what ffprobe found when it
// read the file (a misnamed file is judged by what it is), else what its
// extension says.
func FamilyOf(ext string, s *Source) Family {
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	if s != nil && s.Container != "" {
		c := strings.ToLower(s.Container)
		switch {
		case strings.Contains(c, "mp4") || strings.HasPrefix(c, "mov"):
			return FamilyMP4
		case strings.Contains(c, "matroska") || strings.Contains(c, "webm"):
			if ext == "webm" {
				return FamilyWebM
			}
			return FamilyMatroska
		case c == "ogg":
			return FamilyOgg
		}
		return FamilyNone
	}
	return familyByExt[ext]
}

// ContentType is what a direct stream of the file is served as: the type a
// browser expects for the family, never the catalogue's (which may be a
// generic application/octet-stream for a QuickTime movie). "" for a
// container no browser plays.
func ContentType(ext string, s *Source) string {
	switch FamilyOf(ext, s) {
	case FamilyMP4:
		return "video/mp4"
	case FamilyWebM:
		return "video/webm"
	case FamilyMatroska:
		return "video/x-matroska"
	case FamilyOgg:
		return "video/ogg"
	}
	return ""
}

// Verdict is how likely a browser is to play a file as it is.
type Verdict string

const (
	// Yes: the container and the codecs are ones every current desktop
	// browser plays.
	Yes Verdict = "yes"
	// Maybe: it depends on the browser and the machine (HEVC, 10-bit or
	// 4:2:2 H.264, PCM sound): the page plays it and measures.
	Maybe Verdict = "maybe"
	// No: Chrome, Edge and Firefox do not play it; the page converts it
	// at once (Safari still tries, it plays ProRes and more).
	No Verdict = "no"
)

// Why a verdict is not Yes.
const (
	ReasonContainer   = "container"
	ReasonVideoCodec  = "video_codec"
	ReasonVideoFormat = "video_format"
	ReasonAudioCodec  = "audio_codec"
	ReasonUnknown     = "unknown"
)

func worse(a, b Verdict) Verdict {
	rank := map[Verdict]int{Yes: 0, Maybe: 1, No: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// Direct is the verdict on playing the file as it is, and why it is not
// Yes. Without a probe it is the container's alone (Maybe at best).
func Direct(ext string, s *Source) (Verdict, string) {
	if FamilyOf(ext, s) == FamilyNone {
		return No, ReasonContainer
	}
	if s == nil {
		return Maybe, ReasonUnknown
	}
	v, why := Yes, ""
	if s.Video != nil {
		if vv, vwhy := videoVerdict(s.Video); vv != Yes {
			v, why = vv, vwhy
		}
	}
	if s.Audio != nil {
		// Sound a browser does not decode leaves the picture playing in
		// silence: never worse than Maybe, so the picture is still tried.
		if av := audioVerdict(s.Audio.Codec); av != Yes && v == Yes {
			v, why = worse(v, av), ReasonAudioCodec
		}
	}
	return v, why
}

func eightBit420(v *Video) bool {
	return (v.Chroma == "" || v.Chroma == "4:2:0") && v.BitDepth <= 8
}

func videoVerdict(v *Video) (Verdict, string) {
	switch strings.ToLower(v.Codec) {
	case "h264":
		if eightBit420(v) {
			return Yes, ""
		}
		// High 10 and High 4:2:2: some browsers decode them in software,
		// most graphics do not.
		return Maybe, ReasonVideoFormat
	case "vp8":
		return Yes, ""
	case "vp9", "av1":
		if eightBit420(v) || (v.Chroma == "4:2:0" && v.BitDepth <= 10) {
			return Yes, ""
		}
		return Maybe, ReasonVideoFormat
	case "hevc":
		// Played where the platform decodes it (Safari, Chrome and Edge
		// with the graphics' decoder); 4:2:2 is beyond most graphics.
		if v.Chroma == "4:2:2" || v.Chroma == "4:4:4" {
			return Maybe, ReasonVideoFormat
		}
		return Maybe, ReasonVideoCodec
	case "theora":
		return Maybe, ReasonVideoCodec
	}
	return No, ReasonVideoCodec
}

func audioVerdict(codec string) Verdict {
	switch c := strings.ToLower(codec); {
	case c == "aac" || c == "mp3" || c == "opus" || c == "vorbis" || c == "flac":
		return Yes
	default:
		return Maybe
	}
}
