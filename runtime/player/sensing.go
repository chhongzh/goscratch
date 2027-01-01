package player

import (
	"image"
	"image/color"
	"math"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
)

type silhouette struct {
	pixels image.Image
	local  ebiten.GeoM
	area   image.Rectangle
}

func (player *game) silhouette(target *rt.Target) silhouette {
	asset, transform := player.appearance(target)
	if asset == nil || !transform.IsInvertible() {
		return silhouette{}
	}
	left, bottom, right, top := player.costumeBounds(target)
	area := image.Rect(
		int(math.Floor(clamp(left+stageWidth/2, 0, stageWidth))),
		int(math.Floor(clamp(stageHeight/2-top, 0, stageHeight))),
		int(math.Ceil(clamp(right+stageWidth/2, 0, stageWidth))),
		int(math.Ceil(clamp(stageHeight/2-bottom, 0, stageHeight))),
	)
	transform.Invert()
	return silhouette{pixels: asset.pixels, local: transform, area: area}
}

func (shape *silhouette) pixel(column, row int) color.Color {
	localX, localY := shape.local.Apply(float64(column)+0.5, float64(row)+0.5)
	bounds := shape.pixels.Bounds()
	if !(localX >= 0 && localX < float64(bounds.Dx()) && localY >= 0 && localY < float64(bounds.Dy())) {
		return color.Transparent
	}
	return shape.pixels.At(bounds.Min.X+int(localX), bounds.Min.Y+int(localY))
}

func (player *game) touchingTarget(first, second *rt.Target) bool {
	left, right := player.silhouette(first), player.silhouette(second)
	common := left.area.Intersect(right.area)
	for row := common.Min.Y; row < common.Max.Y; row++ {
		for column := common.Min.X; column < common.Max.X; column++ {
			if _, _, _, alpha := left.pixel(column, row).RGBA(); alpha != 0 {
				if _, _, _, other := right.pixel(column, row).RGBA(); other != 0 {
					return true
				}
			}
		}
	}
	return false
}

func (player *game) touchingColor(target *rt.Target, mask, value rt.Value, useMask bool) bool {
	self := player.silhouette(target)
	if self.area.Empty() {
		return false
	}
	player.drawScene(target)
	width := self.area.Dx()
	size := width * self.area.Dy() * 4
	if cap(player.samples) < size {
		player.samples = make([]byte, size)
	}
	pixels := player.samples[:size]
	player.stage.SubImage(self.area).(*ebiten.Image).ReadPixels(pixels)
	match := value.Color()
	source := mask.Color()
	for index := 0; index < len(pixels); index += 4 {
		if (pixels[index]^match.R)&0xf8 != 0 || (pixels[index+1]^match.G)&0xf8 != 0 || (pixels[index+2]^match.B)&0xf0 != 0 {
			continue
		}
		ink := self.pixel(self.area.Min.X+index/4%width, self.area.Min.Y+index/4/width)
		if _, _, _, alpha := ink.RGBA(); alpha == 0 {
			continue
		}
		if !useMask {
			return true
		}
		pixel := color.NRGBAModel.Convert(ink).(color.NRGBA)
		if ((pixel.R^source.R)|(pixel.G^source.G)|(pixel.B^source.B))&0xfc == 0 {
			return true
		}
	}
	return false
}
