package player

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"image"
	"math"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

func drawSVGUnderlays(dst *image.RGBA, data []byte, viewport rasterx.Matrix2D) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	stack := []rasterx.Matrix2D{viewport}
	budget := 16 << 20
	for budget > 0 {
		token, err := decoder.Token()
		if err != nil {
			return
		}
		switch element := token.(type) {
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.StartElement:
			if len(stack) > 128 {
				return
			}
			if element.Name.Local != "svg" && element.Name.Local != "g" && element.Name.Local != "image" {
				if decoder.Skip() != nil {
					return
				}
				continue
			}
			matrix := stack[len(stack)-1]
			var href string
			var left, top, width, height float64
			for _, attr := range element.Attr {
				switch attr.Name.Local {
				case "transform":
					matrix = svgTransform(matrix, attr.Value)
				case "x":
					left = svgLength(attr.Value, 0)
				case "y":
					top = svgLength(attr.Value, 0)
				case "width":
					width = svgLength(attr.Value, 0)
				case "height":
					height = svgLength(attr.Value, 0)
				case "href":
					href = attr.Value
				}
			}
			stack = append(stack, matrix)
			if element.Name.Local != "image" || width <= 0 || height <= 0 {
				continue
			}
			prefix, encoded, found := strings.Cut(href, ",")
			if !found || (prefix != "data:image/png;base64" && prefix != "data:image/jpeg;base64") {
				continue
			}
			payload, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				continue
			}
			config, format, err := image.DecodeConfig(bytes.NewReader(payload))
			if err != nil || (format != "png" && format != "jpeg") || config.Width <= 0 || config.Height <= 0 || max(config.Width, config.Height) > 4096 || config.Width*config.Height > budget {
				continue
			}
			budget -= config.Width * config.Height
			source, _, err := image.Decode(bytes.NewReader(payload))
			if err != nil {
				continue
			}
			matrix = matrix.Translate(left, top).Scale(width/float64(config.Width), height/float64(config.Height))
			if determinant := matrix.A*matrix.D - matrix.B*matrix.C; determinant == 0 || !finite(determinant) || !finite(matrix.E) || !finite(matrix.F) {
				continue
			}
			draw.BiLinear.Transform(dst, f64.Aff3{matrix.A, matrix.C, matrix.E, matrix.B, matrix.D, matrix.F}, source, source.Bounds(), draw.Over, nil)
		}
	}
}

func svgTransform(matrix rasterx.Matrix2D, raw string) rasterx.Matrix2D {
	for _, part := range strings.Split(raw, ")") {
		name, values, found := strings.Cut(part, "(")
		if !found {
			continue
		}
		args, err := oksvg.ReadFloatList(values)
		if err != nil || len(args) == 0 {
			continue
		}
		switch strings.Trim(name, ", \t\r\n") {
		case "translate":
			dy := 0.0
			if len(args) > 1 {
				dy = args[1]
			}
			matrix = matrix.Translate(args[0], dy)
		case "scale":
			matrix = matrix.Scale(args[0], args[len(args)-1])
		case "matrix":
			if len(args) == 6 {
				matrix = matrix.Mult(rasterx.Matrix2D{A: args[0], B: args[1], C: args[2], D: args[3], E: args[4], F: args[5]})
			}
		case "rotate":
			var left, top float64
			if len(args) == 3 {
				left, top = args[1], args[2]
			}
			matrix = matrix.Translate(left, top).Rotate(args[0]*math.Pi/180).Translate(-left, -top)
		}
	}
	return matrix
}
