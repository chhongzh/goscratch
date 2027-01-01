package player

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

var (
	debugBase   = color.RGBA{28, 33, 40, 255}
	debugBar    = color.RGBA{38, 45, 55, 255}
	debugHover  = color.RGBA{50, 62, 75, 255}
	debugInk    = color.RGBA{241, 245, 249, 255}
	debugMuted  = color.RGBA{180, 194, 210, 255}
	debugAccent = color.RGBA{142, 218, 255, 255}
)

func (player *game) drawInspector(dst *ebiten.Image) {
	panel, world := &player.debug, player.world
	selected := panel.syncTarget(world)
	area := panel.area
	left, top, right := area.Min.X, area.Min.Y, area.Max.X
	stats := world.Stats()
	debugFill(dst, area, debugBase)
	meter := fmt.Sprintf("%.0f FPS    %.0f TPS    Frame %d", ebiten.ActualFPS(), ebiten.ActualTPS(), stats.Frame)
	player.debugLabel(dst, meter, left+10, top+7, area.Dx()-100, debugInk)
	state := "Running"
	labels := [...]string{"Pause", "Step", "Restart", "Close", "Sprites", "Variables", "Lists", "Scripts"}
	if world.Paused {
		state, labels[debugPause] = "Paused", "Resume"
	} else if world.Stopped {
		state = "Stopped"
	}
	player.debugLabel(dst, state, right-76, top+7, 74, debugAccent)
	mouse := image.Pt(ebiten.CursorPosition())
	for index, label := range labels {
		if panel.lockPlayback && index <= debugRestart {
			continue
		}
		bounds := panel.rect(index)
		fill, ink := debugBar, debugInk
		if !panel.enabled(index, world) {
			fill, ink = debugBase, debugMuted
		} else if mouse.In(bounds) {
			fill = debugHover
		}
		if index == panel.tab {
			fill, ink = debugBase, debugAccent
			debugFill(dst, bounds, debugAccent)
			bounds.Max.Y -= 3
		}
		debugFill(dst, bounds, fill)
		player.debugCenter(dst, label, bounds, ink)
	}
	targets := panel.rect(debugTargets)
	debugFill(dst, targets, debugBar)
	for row := 0; row < panel.rows() && panel.first+row < len(world.Targets); row++ {
		index := panel.first + row
		target := world.Targets[index]
		bounds := debugRowBounds(targets, row)
		ink, muted := debugInk, debugMuted
		if index == selected {
			debugFill(dst, bounds, debugAccent)
			ink, muted = debugBase, debugBase
		} else if mouse.In(bounds) {
			debugFill(dst, bounds, debugHover)
		}
		kind := "Sprite"
		switch {
		case target.IsStage:
			kind = "Backdrop"
		case target.IsClone():
			kind = "Clone #" + strconv.Itoa(index+1)
		}
		if !target.Visible && !target.IsStage {
			kind += " · hidden"
		}
		player.debugLabel(dst, debugName(target.Name, index), left+9, bounds.Min.Y+2, bounds.Dx()-16, ink)
		player.debugLabel(dst, kind, left+9, bounds.Min.Y+21, bounds.Dx()-16, muted)
	}
	if panel.tab == debugSprites {
		player.drawSpriteDetails(dst, mouse)
	} else {
		player.drawDebugRows(dst, mouse)
	}
	if panel.focused() && panel.enabled(panel.focus, world) {
		bounds := panel.rect(panel.focus).Inset(2)
		vector.StrokeRect(dst, float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Dx()), float32(bounds.Dy()), 2, debugInk, false)
	}
	footer := fmt.Sprintf("%d/%d   ·   %d sprites   ·   %d clones   ·   %d threads", selected+1, len(world.Targets), len(world.Targets)-stats.Clones-1, stats.Clones, stats.Threads)
	player.debugLabel(dst, footer, left+8, area.Max.Y-debugFooter+6, area.Dx()-16, debugMuted)
}

func (player *game) drawSpriteDetails(dst *ebiten.Image, mouse image.Point) {
	panel := &player.debug
	target := panel.target
	button := panel.rect(debugDetail)
	left, top, width := button.Min.X+10, panel.area.Min.Y+debugBody+7, button.Dx()-20
	name := target.CostumeName()
	if name == "" {
		name = "(unnamed)"
	}
	lines := []string{
		fmt.Sprintf("Costume %d/%d", target.Costume+1, len(target.Costumes)), name,
		fmt.Sprintf("X %.1f    Y %.1f", target.X, target.Y),
		fmt.Sprintf("Size %.1f%%    Dir %.1f°", target.Size, target.Direction),
		fmt.Sprintf("Layer %d    Ghost %.0f%%", target.Layer, target.Ghost),
		fmt.Sprintf("%d sounds    Vol %.0f%%", len(target.Sounds), target.Volume),
		fmt.Sprintf("%d variables    %d lists", len(target.Vars), len(target.Lists)),
	}
	if target.IsStage {
		lines[0] = fmt.Sprintf("Backdrop %d/%d", target.Costume+1, len(target.Costumes))
		lines[2] = fmt.Sprintf("Stage %d × %d", stageWidth, stageHeight)
		lines[3] = fmt.Sprintf("Mouse %.0f, %.0f", player.world.MouseX, player.world.MouseY)
		lines[4] = fmt.Sprintf("%d event scripts", len(target.Scripts))
	}
	if len(target.Costumes) == 0 {
		lines[0], lines[1] = "No costumes", ""
	} else if target.Costume < 0 || target.Costume >= len(target.Costumes) {
		lines[1] = "Invalid costume index"
	} else if file := target.Costumes[target.Costume].File; file != "" && player.costumes[file] == nil {
		lines[1] = "Empty or unreadable image"
	}
	gap := min(26, (button.Min.Y-top)/len(lines))
	for index, line := range lines {
		ink := debugInk
		if index == 0 {
			ink = debugMuted
		}
		player.debugLabel(dst, line, left, top+index*gap, width, ink)
	}
	if !target.IsStage {
		label := "Show sprite"
		if target.Visible {
			label = "Hide sprite"
		}
		fill := debugBar
		if mouse.In(button) {
			fill = debugHover
		}
		debugFill(dst, button, fill)
		player.debugCenter(dst, label, button, debugInk)
	}
}

func (player *game) drawDebugRows(dst *ebiten.Image, mouse image.Point) {
	panel := &player.debug
	area := panel.rect(debugDetail)
	count := panel.count()
	if panel.list >= 0 {
		bounds := debugRowBounds(area, 0)
		debugFill(dst, bounds, debugBar)
		player.debugLabel(dst, "Back: "+debugListName(panel.target, panel.list), bounds.Min.X+9, bounds.Min.Y+12, bounds.Dx()-18, debugAccent)
		area.Min.Y += debugRow
	}
	if count == 0 {
		message := map[int]string{debugVariables: "No variables", debugLists: "No lists", debugScripts: "No event scripts"}[panel.tab]
		if panel.list >= 0 {
			message = "Empty list"
		}
		player.debugCenter(dst, message, debugRowBounds(area, 0), debugMuted)
		return
	}
	for row := 0; row < panel.detailRows() && row+panel.offset < count; row++ {
		index := panel.offset + row
		bounds := debugRowBounds(area, row)
		name, value := player.debugItem(index)
		if panel.tab == debugLists && panel.list < 0 {
			if mouse.In(bounds) {
				debugFill(dst, bounds, debugHover)
			}
			if panel.focus == debugDetail && index == panel.cursor {
				vector.StrokeRect(dst, float32(bounds.Min.X+5), float32(bounds.Min.Y+2), float32(bounds.Dx()-14), debugRow-4, 1, debugAccent, false)
			}
		}
		player.debugLabel(dst, name, bounds.Min.X+10, bounds.Min.Y+2, bounds.Dx()-20, debugMuted)
		player.debugLabel(dst, value, bounds.Min.X+10, bounds.Min.Y+21, bounds.Dx()-20, debugInk)
	}
	if count > panel.detailRows() {
		height := area.Dy()
		thumb := max(8, height*panel.detailRows()/count)
		top := area.Min.Y + (height-thumb)*panel.offset/(count-panel.detailRows())
		debugFill(dst, image.Rect(area.Max.X-7, top, area.Max.X-4, top+thumb), debugMuted)
	}
}

func (player *game) debugItem(index int) (string, string) {
	panel := &player.debug
	target := panel.target
	switch panel.tab {
	case debugVariables:
		name := ""
		if index < len(target.VarNames) {
			name = target.VarNames[index]
		}
		return debugName(name, index), strconv.Quote(debugPrefix(target.Vars[index].String()))
	case debugLists:
		if panel.list >= 0 {
			return "Item " + strconv.Itoa(index+1), strconv.Quote(debugPrefix(target.Lists[panel.list][index].String()))
		}
		return debugListName(target, index), fmt.Sprintf("%d items", len(target.Lists[index]))
	default:
		script := target.Scripts[index]
		return script.Event + "  " + debugPrefix(script.Arg), player.world.ScriptState(target, index)
	}
}

func debugListName(target *rt.Target, index int) string {
	if index < len(target.ListMonitors) {
		return debugName(target.ListMonitors[index].Name, index)
	}
	return debugName("", index)
}

func debugName(name string, index int) string {
	if name == "" {
		return "#" + strconv.Itoa(index+1)
	}
	return debugPrefix(name)
}

func debugRowBounds(area image.Rectangle, row int) image.Rectangle {
	area.Min.Y += row * debugRow
	area.Max.Y = area.Min.Y + debugRow
	return area
}

func debugFill(dst *ebiten.Image, bounds image.Rectangle, shade color.RGBA) {
	vector.FillRect(dst, float32(bounds.Min.X), float32(bounds.Min.Y), float32(bounds.Dx()), float32(bounds.Dy()), shade, false)
}

func (player *game) debugCenter(dst *ebiten.Image, label string, bounds image.Rectangle, shade color.RGBA) {
	left := max(4, (bounds.Dx()-int(text.Advance(label, player.face)))/2)
	player.debugLabel(dst, label, bounds.Min.X+left, bounds.Min.Y+(bounds.Dy()-lineHeight)/2, bounds.Dx()-left-4, shade)
}

func debugPrefix(value string) string {
	if len(value) > 160 {
		end := 160
		for end > 0 && !utf8.RuneStart(value[end]) {
			end--
		}
		value = value[:end] + "…"
	}
	return value
}

func (player *game) debugLabel(dst *ebiten.Image, value string, left, top, width int, shade color.RGBA) {
	value = strings.Map(func(char rune) rune {
		if char < 32 {
			return ' '
		}
		return char
	}, debugPrefix(value))
	if text.Advance(value, player.face) > float64(width) {
		value = player.fitLine(value, float64(width))
	}
	player.label(dst, value, float64(left), float64(top), shade)
}
