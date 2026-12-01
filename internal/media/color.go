package media

// VideoColor describes the source conversion needed for SDR composition.
type VideoColor uint8

const (
	ColorUnspecified VideoColor = iota
	ColorBT709
	ColorWideSDR
	ColorHDR
)

func classifyVideoColor(transfer, primaries, matrix string) VideoColor {
	if transfer == "smpte2084" || transfer == "arib-std-b67" {
		return ColorHDR
	}
	switch primaries {
	case "bt2020", "smpte431", "smpte432":
		return ColorWideSDR
	}
	switch matrix {
	case "bt2020nc", "bt2020c":
		return ColorWideSDR
	case "bt709":
		return ColorBT709
	default:
		return ColorUnspecified
	}
}

func (m Meta) SourceColor() VideoColor {
	if m.IsHDR {
		return ColorHDR
	}
	return m.Color
}

// Apply the same conversion to proxies and original export inputs. This
// keeps the timeline in limited-range BT.709 before color edits or mixing.
func (color VideoColor) sdrFilters() string {
	const bt709 = "zscale=primaries=bt709:transfer=bt709:matrix=bt709:range=limited,format=yuv420p"
	switch color {
	case ColorHDR:
		return "zscale=transfer=linear:npl=100,tonemap=tonemap=hable:desat=0," + bt709
	case ColorWideSDR:
		return bt709
	default:
		return ""
	}
}
