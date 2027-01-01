package player

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"math"
	"path"
	"strings"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

type costumeImage struct {
	pixels  image.Image
	texture *ebiten.Image
	width   float64
	height  float64
}

func (player *game) costume(name string) *costumeImage {
	if name == "" {
		return nil
	}
	if cached, found := player.costumes[name]; found {
		return cached
	}
	loaded, err := loadCostume(player.assets, name)
	if err != nil {
		player.warn("load costume", name, err)
	}
	player.costumes[name] = loaded
	return loaded
}

func loadCostume(assets fs.FS, name string) (*costumeImage, error) {
	if assets == nil {
		return nil, fmt.Errorf("asset filesystem is unavailable")
	}
	data, err := fs.ReadFile(assets, name)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(path.Ext(name), ".svg") {
		return rasterizeSVG(data)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || max(config.Width, config.Height) > 4096 {
		return nil, fmt.Errorf("unsupported bitmap dimensions %d × %d", config.Width, config.Height)
	}
	bitmap, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := bitmap.Bounds()
	if bounds.Empty() {
		return nil, fmt.Errorf("empty bitmap")
	}
	return &costumeImage{pixels: bitmap, width: float64(bounds.Dx()), height: float64(bounds.Dy())}, nil
}

func rasterizeSVG(data []byte) (*costumeImage, error) {
	invalidWidth := []byte(` stroke-width="none"`)
	if bytes.Contains(data, invalidWidth) {
		data = bytes.ReplaceAll(data, invalidWidth, nil)
	}
	if bytes.Contains(data, []byte("<text")) {
		data = outlineSVGText(data)
	}
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	width, height := icon.ViewBox.W, icon.ViewBox.H
	if width == 0 && height == 0 && len(icon.SVGPaths) == 0 {
		return nil, nil
	}
	if width <= 0 || height <= 0 || !finite(width) || !finite(height) {
		return nil, fmt.Errorf("invalid SVG dimensions %g × %g", width, height)
	}
	resolution := min(2, 2048/max(width, height))
	pixelWidth, pixelHeight := max(1, int(math.Ceil(width*resolution))), max(1, int(math.Ceil(height*resolution)))
	bitmap := image.NewRGBA(image.Rect(0, 0, pixelWidth, pixelHeight))
	scanner := rasterx.NewScannerGV(pixelWidth, pixelHeight, bitmap, bitmap.Bounds())
	icon.SetTarget(0, 0, float64(pixelWidth), float64(pixelHeight))
	if bytes.Contains(data, []byte("<image")) {
		drawSVGUnderlays(bitmap, data, icon.Transform)
	}
	icon.Draw(rasterx.NewDasher(pixelWidth, pixelHeight, scanner), 1)
	return &costumeImage{pixels: bitmap, width: width, height: height}, nil
}

func (player *game) appearance(target *rt.Target) (*costumeImage, ebiten.GeoM) {
	var transform ebiten.GeoM
	if target == nil || target.Costume < 0 || target.Costume >= len(target.Costumes) {
		return nil, transform
	}
	costume := target.Costumes[target.Costume]
	asset := player.costume(costume.File)
	if asset == nil {
		return nil, transform
	}
	resolution := costume.Resolution
	if resolution <= 0 || !finite(resolution) {
		resolution = 1
	}
	if !finite(costume.CenterX) || !finite(costume.CenterY) {
		return nil, transform
	}
	bounds := asset.pixels.Bounds()
	transform.Scale(asset.width/float64(bounds.Dx()), asset.height/float64(bounds.Dy()))
	transform.Translate(-costume.CenterX, -costume.CenterY)
	if target.IsStage || target == player.world.Stage {
		if !finite(1 / resolution) {
			return nil, transform
		}
		transform.Scale(1/resolution, 1/resolution)
		transform.Translate(stageWidth/2, stageHeight/2)
		return asset, transform
	}
	if !finite(target.Size) || target.Size <= 0 || !finite(target.X) || !finite(target.Y) || !finite(target.Direction) {
		return nil, transform
	}
	scale := (target.Size / 100) / resolution
	if scale <= 0 || !finite(scale) {
		return nil, transform
	}
	direction := math.Remainder(target.Direction, 360)
	transform.Scale(scale, scale)
	switch target.RotationStyle {
	case "left-right":
		if direction < 0 {
			transform.Scale(-1, 1)
		}
	case "don't rotate":
	default:
		transform.Rotate((direction - 90) * math.Pi / 180)
	}
	transform.Translate(stageWidth/2+target.X, stageHeight/2-target.Y)
	return asset, transform
}

func (player *game) drawTarget(target *rt.Target) {
	if target == nil || (!(target.IsStage || target == player.world.Stage) && !target.Visible) {
		return
	}
	alpha := 1 - clamp(target.Ghost, 0, 100)/100
	if alpha <= 0 {
		return
	}
	asset, transform := player.appearance(target)
	if asset == nil {
		return
	}
	if asset.texture == nil {
		asset.texture = ebiten.NewImageFromImage(asset.pixels)
	}
	brightness := clamp(target.Brightness, -100, 100) / 100
	hue := math.Mod(target.Effects["color"], 200) / 200
	if !finite(hue) {
		hue = 0
	}
	if hue != 0 || brightness != 0 {
		options := ebiten.DrawRectShaderOptions{GeoM: transform}
		options.Images[0] = asset.texture
		options.ColorScale.Scale(float32(hue), float32(brightness), 1, float32(alpha))
		bounds := asset.texture.Bounds()
		player.stage.DrawRectShader(bounds.Dx(), bounds.Dy(), player.colorShader, &options)
		return
	}
	options := ebiten.DrawImageOptions{GeoM: transform, Filter: ebiten.FilterLinear}
	options.ColorScale.ScaleAlpha(float32(alpha))
	player.stage.DrawImage(asset.texture, &options)
}

func (player *game) hitTest(target *rt.Target, worldX, worldY float64) bool {
	if target == nil || (!target.IsStage && target != player.world.Stage && !target.Visible) || target.Ghost >= 100 {
		return false
	}
	asset, transform := player.appearance(target)
	if asset == nil || !transform.IsInvertible() {
		return false
	}
	transform.Invert()
	localX, localY := transform.Apply(worldX+stageWidth/2, stageHeight/2-worldY)
	bounds := asset.pixels.Bounds()
	if !(localX >= 0 && localY >= 0 && localX < float64(bounds.Dx()) && localY < float64(bounds.Dy())) {
		return false
	}
	_, _, _, alpha := asset.pixels.At(bounds.Min.X+int(localX), bounds.Min.Y+int(localY)).RGBA()
	return alpha != 0
}

func (player *game) costumeBounds(target *rt.Target) (left, bottom, right, top float64) {
	if target == nil {
		return 0, 0, 0, 0
	}
	asset, transform := player.appearance(target)
	if asset == nil {
		return target.X, target.Y, target.X, target.Y
	}
	bounds := asset.pixels.Bounds()
	width, height := float64(bounds.Dx()), float64(bounds.Dy())
	left, bottom = math.Inf(1), math.Inf(1)
	right, top = math.Inf(-1), math.Inf(-1)
	for _, corner := range [4][2]float64{{0, 0}, {width, 0}, {0, height}, {width, height}} {
		screenX, screenY := transform.Apply(corner[0], corner[1])
		worldX, worldY := screenX-stageWidth/2, stageHeight/2-screenY
		left, bottom = min(left, worldX), min(bottom, worldY)
		right, top = max(right, worldX), max(top, worldY)
	}
	return left, bottom, right, top
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func clamp(value, lower, upper float64) float64 {
	if math.IsNaN(value) {
		return min(max(0, lower), upper)
	}
	return min(max(value, lower), upper)
}
