package player

import (
	"bytes"
	"encoding/xml"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/srwiley/rasterx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

var svgLatin = sync.OnceValues(func() (*sfnt.Font, error) { return sfnt.Parse(goregular.TTF) })
var svgCJK = sync.OnceValues(func() (*sfnt.Font, error) {
	data, err := fontAssets.ReadFile("fonts/NotoSansSC-Regular.otf")
	if err != nil {
		return nil, err
	}
	return sfnt.Parse(data)
})

type svgTextStyle struct {
	size   float64
	anchor string
}

func svgLength(raw string, fallback float64) float64 {
	number, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(raw), "px"), 64)
	if err != nil || !finite(number) || math.Abs(number) > 1<<20 {
		return fallback
	}
	return number
}

func outlineSVGText(data []byte) []byte {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var output bytes.Buffer
	var styles []svgTextStyle
	var pen fixed.Point26_6
	var copied int64
	remaining := 8192
	for {
		start := decoder.InputOffset()
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local != "text" && (len(styles) == 0 || element.Name.Local != "tspan") {
				continue
			}
			style := svgTextStyle{size: 16}
			if len(styles) > 0 {
				style = styles[len(styles)-1]
			} else {
				pen = fixed.Point26_6{}
			}
			if len(styles) > 64 {
				return data
			}
			output.Write(data[copied:start])
			output.WriteString("<g")
			for _, attr := range element.Attr {
				switch attr.Name.Local {
				case "x":
					pen.X = svgPosition(attr.Value)
				case "y":
					pen.Y = svgPosition(attr.Value)
				case "dx":
					pen.X += svgPosition(attr.Value)
				case "dy":
					pen.Y += svgPosition(attr.Value)
				case "font-size":
					style.size = svgLength(attr.Value, style.size)
				case "text-anchor":
					style.anchor = attr.Value
				case "transform", "fill", "fill-opacity", "stroke", "stroke-width", "stroke-opacity", "stroke-linejoin", "opacity", "style", "class":
					output.WriteString(" " + attr.Name.Local + `="`)
					xml.EscapeText(&output, []byte(attr.Value))
					output.WriteByte('"')
				}
			}
			output.WriteByte('>')
			styles = append(styles, style)
		case xml.EndElement:
			if len(styles) == 0 || (element.Name.Local != "text" && element.Name.Local != "tspan") {
				continue
			}
			output.Write(data[copied:start])
			output.WriteString("</g>")
			styles = styles[:len(styles)-1]
		case xml.CharData:
			if len(styles) == 0 {
				continue
			}
			remaining -= len(element)
			if remaining < 0 || output.Len() > len(data)+8<<20 {
				return data
			}
			output.Write(data[copied:start])
			if outline := styles[len(styles)-1].path(string(element), &pen); len(outline) > 0 {
				output.WriteString(`<path d="`)
				output.WriteString(outline.ToSVGPath())
				output.WriteString(`"/>`)
			}
		default:
			continue
		}
		copied = decoder.InputOffset()
	}
	output.Write(data[copied:])
	return output.Bytes()
}

func svgPosition(raw string) fixed.Int26_6 { return fixed.Int26_6(svgLength(raw, 0) * 64) }

func (style svgTextStyle) path(value string, pen *fixed.Point26_6) rasterx.Path {
	if style.size <= 0 || style.size > 2048 {
		return nil
	}
	var path rasterx.Path
	var buffer sfnt.Buffer
	var previous sfnt.GlyphIndex
	var last *sfnt.Font
	size := fixed.Int26_6(style.size * 64)
	start := pen.X
	for _, char := range value {
		source, err := svgLatin()
		if err != nil {
			return nil
		}
		glyph, _ := source.GlyphIndex(&buffer, char)
		if glyph == 0 && char > 127 {
			if fallback, err := svgCJK(); err == nil {
				source = fallback
				glyph, _ = source.GlyphIndex(&buffer, char)
			}
		}
		if previous != 0 && last == source {
			kern, _ := source.Kern(&buffer, previous, glyph, size, font.HintingNone)
			pen.X += kern
		}
		segments, err := source.LoadGlyph(&buffer, glyph, size, nil)
		if err != nil {
			continue
		}
		for _, segment := range segments {
			points := segment.Args
			switch segment.Op {
			case sfnt.SegmentOpMoveTo:
				if len(path) > 0 {
					path.Stop(true)
				}
				path.Start(points[0].Add(*pen))
			case sfnt.SegmentOpLineTo:
				path.Line(points[0].Add(*pen))
			case sfnt.SegmentOpQuadTo:
				path.QuadBezier(points[0].Add(*pen), points[1].Add(*pen))
			case sfnt.SegmentOpCubeTo:
				path.CubeBezier(points[0].Add(*pen), points[1].Add(*pen), points[2].Add(*pen))
			}
		}
		advance, _ := source.GlyphAdvance(&buffer, glyph, size, font.HintingNone)
		pen.X += advance
		previous, last = glyph, source
	}
	if len(path) > 0 {
		path.Stop(true)
	}
	if style.anchor == "middle" || style.anchor == "end" {
		offset := float64(start-pen.X) / 64
		if style.anchor == "middle" {
			offset /= 2
		}
		var aligned rasterx.Path
		path.AddTo(&rasterx.MatrixAdder{M: rasterx.Identity.Translate(offset, 0), Adder: &aligned})
		return aligned
	}
	return path
}
