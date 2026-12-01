package media

import "strings"

// VideoColor describes the source conversion needed for SDR composition.
type VideoColor struct {
	kind        videoColorKind
	missingTags string
}

type videoColorKind uint8

const (
	colorUnspecified videoColorKind = iota
	colorBT709
	colorWideSDR
	colorHDR
)

func classifyVideoColor(transfer, primaries, matrix string) VideoColor {
	var color VideoColor
	wideMatrix := matrix == "bt2020nc" || matrix == "bt2020c"
	switch {
	case transfer == "smpte2084" || transfer == "arib-std-b67":
		color.kind = colorHDR
	case wideMatrix || primaries == "bt2020" || primaries == "smpte431" || primaries == "smpte432":
		color.kind = colorWideSDR
	case matrix == "bt709":
		color.kind = colorBT709
	}
	if color.kind != colorHDR && color.kind != colorWideSDR {
		return color
	}
	// zscale requires complete input tags. Infer only missing values from
	// known phone HDR and wide-gamut conventions before the conversion.
	var tags []string
	if missingColorTag(primaries) {
		primaries = "bt2020"
		tags = append(tags, "color_primaries="+primaries)
	}
	if missingColorTag(matrix) {
		matrix = "bt709"
		if primaries == "bt2020" {
			matrix = "bt2020nc"
		}
		tags = append(tags, "colorspace="+matrix)
	}
	if missingColorTag(transfer) {
		transfer = "bt709"
		switch primaries {
		case "bt2020":
			transfer = "bt2020-10"
		case "smpte432":
			transfer = "iec61966-2-1"
		}
		tags = append(tags, "color_trc="+transfer)
	}
	color.missingTags = strings.Join(tags, ":")
	return color
}

func missingColorTag(value string) bool {
	return value == "" || value == "unknown" || value == "unspecified"
}

func (m Meta) SourceColor() VideoColor {
	color := m.Color
	if m.IsHDR {
		color.kind = colorHDR
	}
	return color
}

// Apply the same conversion to proxies and original export inputs. This
// keeps the timeline in limited-range BT.709 before color edits or mixing.
func (color VideoColor) sdrFilters() string {
	const bt709 = "zscale=primaries=bt709:transfer=bt709:matrix=bt709:range=limited,format=yuv420p"
	var prefix string
	if color.missingTags != "" {
		prefix = "setparams=" + color.missingTags + ","
	}
	switch color.kind {
	case colorHDR:
		return prefix + "zscale=transfer=linear:npl=100,tonemap=tonemap=hable:desat=0," + bt709
	case colorWideSDR:
		return prefix + bt709
	default:
		return ""
	}
}
