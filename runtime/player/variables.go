package player

import (
	"image"
	"image/color"
	"math"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const sliderInset = 12

var (
	monitorFill  = color.RGBA{230, 240, 255, 255}
	monitorInk   = color.RGBA{87, 94, 117, 255}
	monitorValue = color.RGBA{186, 80, 0, 255}
	monitorTrack = color.RGBA{0, 110, 223, 255}
)

type variableView struct {
	monitor *rt.VariableMonitor
	value   *rt.Value
	name    string
	bounds  image.Rectangle
}

func (player *game) initVariables() {
	for _, target := range player.world.Targets {
		for slot := range target.VarMonitors {
			if slot >= len(target.Vars) || slot >= len(target.VarNames) {
				break
			}
			monitor := &target.VarMonitors[slot]
			name := target.VarNames[slot]
			if !target.IsStage {
				name = target.Name + ": " + name
			}
			name = player.fitLine(name, 75)
			size := image.Pt(136, 24)
			switch monitor.Mode {
			case "slider":
				size.Y = 44
			case "large":
				size = image.Pt(96, 34)
			}
			origin := image.Pt(int(clamp(monitor.X, 0, float64(stageWidth-size.X))), int(clamp(monitor.Y, 0, float64(stageHeight-size.Y))))
			player.variables = append(player.variables, variableView{monitor, &target.Vars[slot], name, image.Rectangle{Min: origin, Max: origin.Add(size)}})
		}
	}
}

func (view *variableView) isSlider() bool {
	return view.monitor.Visible && view.monitor.Mode == "slider"
}

func (view *variableView) setValue(value float64) {
	low, high := view.monitor.Min, view.monitor.Max
	if view.monitor.Discrete {
		value = rt.Round(value)
	} else {
		value = rt.Round(value*100) / 100
	}
	*view.value = rt.Num(clamp(value, min(low, high), max(low, high)))
}

func (player *game) updateVariables(mouseX, mouseY int, pressed bool) bool {
	if pressed {
		for index := len(player.variables) - 1; index >= 0; index-- {
			view := &player.variables[index]
			if !view.monitor.Visible || !image.Pt(mouseX, mouseY).In(view.bounds) {
				continue
			}
			if !view.isSlider() {
				return true
			}
			player.setFocus(sliderFocus + index)
			player.slider = view
			break
		}
	}
	if view := player.slider; view != nil {
		if !view.isSlider() || !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			player.slider = nil
		} else {
			ratio := clamp(float64(mouseX-view.bounds.Min.X-sliderInset)/float64(view.bounds.Dx()-2*sliderInset), 0, 1)
			view.setValue(view.monitor.Min + ratio*(view.monitor.Max-view.monitor.Min))
			return true
		}
	}
	if player.focus >= sliderFocus {
		view := &player.variables[player.focus-sliderFocus]
		step := math.Copysign(1, view.monitor.Max-view.monitor.Min)
		if !view.monitor.Discrete {
			step = (view.monitor.Max - view.monitor.Min) / 100
		}
		switch {
		case !view.isSlider() || inpututil.IsKeyJustPressed(ebiten.KeyEscape):
			player.setFocus(stageFocus)
		case repeatKey(ebiten.KeyArrowLeft) || repeatKey(ebiten.KeyArrowDown):
			view.setValue(view.value.Number() - step)
		case repeatKey(ebiten.KeyArrowRight) || repeatKey(ebiten.KeyArrowUp):
			view.setValue(view.value.Number() + step)
		case inpututil.IsKeyJustPressed(ebiten.KeyHome):
			view.setValue(view.monitor.Min)
		case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
			view.setValue(view.monitor.Max)
		}
	}
	return false
}

func (player *game) drawVariables() {
	for index := range player.variables {
		view := &player.variables[index]
		monitor := view.monitor
		if !monitor.Visible {
			continue
		}
		left, top := float32(view.bounds.Min.X), float32(view.bounds.Min.Y)
		width, height := float32(view.bounds.Dx()), float32(view.bounds.Dy())
		value := view.value.String()
		if monitor.Mode == "large" {
			roundedBox(player.stage, left, top, width, height, 5, focusBlue, focusBlue)
			value = player.fitLine(value, float64(width-12)/1.4)
			var options text.DrawOptions
			options.GeoM.Scale(1.4, 1.4)
			options.GeoM.Translate(float64(left+width/2)-text.Advance(value, player.face)*0.7, float64(top+3))
			text.Draw(player.stage, value, player.face, &options)
			continue
		}
		if view.isSlider() {
			height = 38
		}
		roundedBox(player.stage, left, top, width, height, 4, monitorFill, lineColor)
		baseline := top + (height-15)/2
		if view.isSlider() {
			baseline = top + 3
		}
		var options text.DrawOptions
		options.ColorScale.ScaleWithColor(monitorInk)
		options.GeoM.Translate(float64(left+8), float64(baseline))
		text.Draw(player.stage, view.name, player.monitorFace, &options)
		valueLeft := min(left+width-45, left+16+float32(math.Ceil(text.Advance(view.name, player.monitorFace))))
		value = player.fitLine(value, 39)
		roundedBox(player.stage, valueLeft, baseline+0.5, 40, 14, 4, monitorValue, monitorValue)
		options.ColorScale.Reset()
		options.GeoM.Reset()
		options.GeoM.Translate(math.Round(float64(valueLeft+20)-text.Advance(value, player.monitorFace)/2), float64(baseline))
		text.Draw(player.stage, value, player.monitorFace, &options)
		if view.isSlider() {
			ratio := clamp((view.value.Number()-monitor.Min)/(monitor.Max-monitor.Min), 0, 1)
			thumb := left + sliderInset + float32(ratio)*(width-2*sliderInset)
			roundedBox(player.stage, left+5, top+24, width-10, 7, 3.5, color.White, lineColor)
			roundedBox(player.stage, left+5, top+24, thumb-left-5, 7, 3.5, monitorTrack, monitorTrack)
			vector.FillCircle(player.stage, thumb, top+27.5, 7.5, monitorTrack, true)
			if player.focus == sliderFocus+index {
				vector.StrokeRect(player.stage, left+2, top+2, width-4, height-4, 2, focusBlue, false)
			}
		}
	}
}
