package media

import "strings"

// VideoColor describes the source conversion needed for SDR composition.
type VideoColor struct {
	kind        videoColorKind
	missingTags string
	rangeTag    string
	pixelFormat string
}

type videoColorKind uint8

const (
	colorUnspecified videoColorKind = iota
	colorBT709
	colorConvertSDR
	colorHDR
)

type videoColorTags struct {
	Transfer  string `json:"color_transfer"`
	Primaries string `json:"color_primaries"`
	Matrix    string `json:"color_space"`
	Range     string `json:"color_range"`
}

func (tags videoColorTags) withDefaults(fallback videoColorTags) videoColorTags {
	if missingColorTag(tags.Transfer) {
		tags.Transfer = fallback.Transfer
	}
	if missingColorTag(tags.Primaries) {
		tags.Primaries = fallback.Primaries
	}
	if missingColorTag(tags.Matrix) {
		tags.Matrix = fallback.Matrix
	}
	if missingColorTag(tags.Range) {
		tags.Range = fallback.Range
	}
	return tags
}

func (tags videoColorTags) conversion() VideoColor {
	color := classifyVideoColor(tags.Transfer, tags.Primaries, tags.Matrix)
	color.rangeTag = tags.Range
	return color
}

func classifyVideoColor(transfer, primaries, matrix string) VideoColor {
	var color VideoColor
	wideMatrix := matrix == "bt2020nc" || matrix == "bt2020c"
	legacyMatrix := matrix == "smpte170m" || matrix == "bt470bg" || matrix == "smpte240m"
	legacyPrimaries := primaries == "smpte170m" || primaries == "bt470bg" || primaries == "bt470m" || primaries == "smpte240m"
	legacyTransfer := transfer == "smpte170m" || transfer == "smpte240m" ||
		transfer == "bt470m" || transfer == "bt470bg" || transfer == "gamma22" || transfer == "gamma28"
	switch {
	case transfer == "smpte2084" || transfer == "arib-std-b67":
		color.kind = colorHDR
	case wideMatrix || primaries == "bt2020" || primaries == "smpte431" || primaries == "smpte432":
		color.kind = colorConvertSDR
	case legacyMatrix || legacyPrimaries || legacyTransfer || transfer == "iec61966-2-1" || transfer == "linear":
		color.kind = colorConvertSDR
	case matrix == "bt709":
		color.kind = colorBT709
	}
	if color.kind != colorHDR && color.kind != colorConvertSDR {
		return color
	}
	// zscale requires complete input tags. Keep explicit metadata and fill
	// missing tags from the source's known color convention.
	var tags []string
	if missingColorTag(primaries) {
		switch {
		case color.kind == colorHDR || wideMatrix:
			primaries = "bt2020"
		case legacyMatrix:
			primaries = matrix
		case transfer == "smpte170m" || transfer == "smpte240m":
			primaries = transfer
		default:
			primaries = "bt709"
		}
		tags = append(tags, "color_primaries="+primaries)
	}
	if missingColorTag(matrix) {
		matrix = "bt709"
		switch primaries {
		case "bt2020":
			matrix = "bt2020nc"
		case "smpte170m", "bt470bg", "smpte240m":
			matrix = primaries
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
		case "smpte170m", "bt470bg":
			transfer = "smpte170m"
		case "smpte240m":
			transfer = "smpte240m"
		case "bt470m":
			transfer = "gamma22"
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
	var inputParams []string
	if color.missingTags != "" {
		inputParams = append(inputParams, color.missingTags)
	}
	if color.rangeTag == "pc" || color.rangeTag == "tv" {
		inputParams = append(inputParams, "range="+color.rangeTag)
	}
	var prefix string
	if len(inputParams) != 0 {
		prefix = "setparams=" + strings.Join(inputParams, ":") + ","
	}
	switch color.kind {
	case colorHDR:
		// Give zscale a fixed input format before its first frame. The filter
		// graph may have negotiated against earlier SDR frames outside a cut.
		if color.pixelFormat != "" {
			prefix += "format=pix_fmts=" + color.pixelFormat + ","
		}
		return prefix + "zscale=transfer=linear:npl=100,tonemap=tonemap=hable:desat=0," + bt709
	case colorConvertSDR:
		return prefix + bt709
	default:
		if color.rangeTag == "pc" {
			return prefix + "scale=in_range=pc:out_range=tv:out_color_matrix=bt709,format=yuv420p"
		}
		return ""
	}
}
