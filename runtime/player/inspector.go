package player

import (
	"image"
	"math"
	"runtime"
	"slices"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	debugPause = iota
	debugStep
	debugRestart
	debugClose
	debugSprites
	debugVariables
	debugLists
	debugScripts
	debugTargets
	debugDetail
)

const (
	debugWidth  = 440
	debugHeader = 34
	debugRow    = 44
	debugBody   = debugHeader + 2*debugRow
	debugFooter = 32
)

type inspector struct {
	lockPlayback                bool
	open                        bool
	area                        image.Rectangle
	restore, expanded           image.Point
	focus, tab                  int
	target                      *rt.Target
	first, offset, list, cursor int
	answerFocus                 bool
}

func (panel *inspector) layout(width, height, stageBottom int) (int, int) {
	if !panel.open {
		return stageWidth, stageBottom
	}
	switch {
	case width >= stageWidth+320 && width >= height*3/2:
		panel.area = image.Rect(stageWidth, 0, min(stageWidth+debugWidth, width), stageBottom)
	case width >= stageWidth && height >= stageBottom+360:
		panel.area = image.Rect(0, stageBottom, stageWidth, min(stageBottom+480, height))
	default:
		panel.area = image.Rect(0, 0, min(stageWidth, max(320, width)), min(720, max(360, height)))
	}
	return panel.area.Max.X, panel.area.Max.Y
}

func (panel *inspector) focused() bool { return panel.open && panel.focus >= 0 }

func inspectorKey(key ebiten.Key) bool {
	return key == ebiten.KeyF12 || runtime.GOOS == "js" && key == ebiten.KeyF2
}

func (player *game) toggleInspector() {
	panel := &player.debug
	panel.open = !panel.open
	if panel.open {
		panel.expanded = image.Point{}
		panel.answerFocus = player.question.field.IsFocused()
		player.setFocus(stageFocus)
		panel.focus = debugTargets
		if panel.tab == 0 {
			panel.tab = debugSprites
		}
		panel.syncTarget(player.world)
	} else {
		panel.area = image.Rectangle{}
		if player.world.Asking && (panel.answerFocus || player.focus == stageFocus) {
			player.setFocus(answerFocus)
		}
	}
	if player.world.OnWindow == nil || ebiten.IsFullscreen() || ebiten.IsWindowMaximized() {
		return
	}
	width, height := ebiten.WindowSize()
	if panel.open {
		panel.restore = image.Pt(width, height)
		available, _ := ebiten.Monitor().Size()
		if width < stageWidth+debugWidth && available >= stageWidth+debugWidth {
			panel.expanded = image.Pt(stageWidth+debugWidth, max(height, stageHeight+player.stageTop()))
			ebiten.SetWindowSize(panel.expanded.X, panel.expanded.Y)
		}
	} else if panel.expanded == image.Pt(width, height) {
		ebiten.SetWindowSize(panel.restore.X, panel.restore.Y)
		panel.expanded = image.Point{}
	}
}

func (panel *inspector) selectTarget(target *rt.Target) {
	panel.target, panel.offset, panel.list, panel.cursor = target, 0, -1, 0
}

func (panel *inspector) syncTarget(world *rt.World) int {
	index := slices.Index(world.Targets, panel.target)
	if index < 0 {
		panel.selectTarget(world.Stage)
		panel.first = 0
		index = 0
	}
	panel.first = max(0, min(panel.first, len(world.Targets)-panel.rows()))
	panel.offset = max(0, min(panel.offset, panel.count()-panel.detailRows()))
	if panel.tab == debugLists && panel.list < 0 {
		panel.cursor = max(panel.offset, min(panel.cursor, panel.offset+panel.rows()-1, panel.count()-1))
	}
	if panel.focused() && !panel.enabled(panel.focus, world) {
		panel.focus = debugTargets
	}
	return index
}

func (panel *inspector) count() int {
	switch panel.tab {
	case debugVariables:
		return len(panel.target.Vars)
	case debugLists:
		if panel.list >= 0 {
			return len(panel.target.Lists[panel.list])
		}
		return len(panel.target.Lists)
	case debugScripts:
		return len(panel.target.Scripts)
	}
	return 0
}

func (panel *inspector) rows() int {
	return max(1, (panel.area.Dy()-debugBody-debugFooter)/debugRow)
}

func (panel *inspector) detailRows() int {
	if panel.list >= 0 {
		return panel.rows() - 1
	}
	return panel.rows()
}

func (panel *inspector) split() int { return panel.area.Min.X + panel.area.Dx()*36/100 }

func (panel *inspector) rect(control int) image.Rectangle {
	area := panel.area
	bottom := area.Max.Y - debugFooter
	split := panel.split()
	switch control {
	case debugTargets:
		return image.Rect(area.Min.X, area.Min.Y+debugBody, split, bottom)
	case debugDetail:
		top := area.Min.Y + debugBody
		if panel.tab == debugSprites {
			top = bottom - debugRow
		}
		return image.Rect(split, top, area.Max.X, bottom)
	}
	top := area.Min.Y + debugHeader + control/4*debugRow
	column := control % 4
	return image.Rect(area.Min.X+area.Dx()*column/4, top, area.Min.X+area.Dx()*(column+1)/4, top+debugRow)
}

func (panel *inspector) enabled(control int, world *rt.World) bool {
	if panel.lockPlayback && control >= debugPause && control <= debugRestart {
		return false
	}
	switch control {
	case debugPause:
		return !world.Stopped
	case debugStep:
		return world.Paused
	case debugDetail:
		return panel.tab != debugSprites || !panel.target.IsStage
	default:
		return true
	}
}

func (player *game) updateInspector(point image.Point, pressed bool) (captured, step bool) {
	panel := &player.debug
	world := player.world
	if inpututil.IsKeyJustPressed(ebiten.KeyF12) || inspectorKey(ebiten.KeyF2) && inpututil.IsKeyJustPressed(ebiten.KeyF2) {
		player.toggleInspector()
		return true, false
	}
	if !panel.open {
		return false, false
	}
	selected := panel.syncTarget(world)
	inside := point.In(panel.area)
	if pressed && !inside && panel.area.Min != (image.Point{}) {
		panel.focus = -1
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if panel.list >= 0 && panel.focused() {
			panel.cursor, panel.offset, panel.list = panel.list, panel.list, -1
		} else {
			player.toggleInspector()
		}
		return true, false
	}
	if !inside && !panel.focused() {
		return false, false
	}
	control := -1
	for index := debugPause; index <= debugDetail; index++ {
		if point.In(panel.rect(index)) {
			control = index
			break
		}
	}
	if pressed && inside {
		player.setFocus(stageFocus)
		if control >= 0 && panel.enabled(control, world) {
			panel.focus = control
			row := (point.Y - panel.rect(control).Min.Y) / debugRow
			if control == debugTargets {
				if row < panel.rows() && panel.first+row < len(world.Targets) {
					panel.selectTarget(world.Targets[panel.first+row])
				}
			} else if row < panel.rows() {
				step = player.debugAction(control, row)
			}
		}
	}
	_, wheel := ebiten.Wheel()
	if wheel != 0 && (control == debugTargets || control == debugDetail) {
		panel.scroll(control, -int(math.Copysign(math.Ceil(math.Abs(wheel)), wheel)), world)
	}
	if !panel.focused() {
		return true, step
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		delta := 1
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			delta = -1
		}
		for {
			panel.focus = (panel.focus + delta + debugDetail + 1) % (debugDetail + 1)
			if panel.enabled(panel.focus, world) {
				break
			}
		}
	}
	if !pressed && (enterPressed() || inpututil.IsKeyJustPressed(ebiten.KeySpace)) && panel.enabled(panel.focus, world) {
		row := 0
		if panel.focus == debugDetail && panel.tab == debugLists && panel.list < 0 {
			row = panel.cursor - panel.offset
		}
		step = player.debugAction(panel.focus, row)
	}
	delta := 0
	switch {
	case repeatKey(ebiten.KeyArrowDown):
		delta = 1
	case repeatKey(ebiten.KeyArrowUp):
		delta = -1
	case repeatKey(ebiten.KeyPageDown):
		delta = panel.detailRows()
	case repeatKey(ebiten.KeyPageUp):
		delta = -panel.detailRows()
	case repeatKey(ebiten.KeyHome):
		delta = -len(world.Targets) - panel.count()
	case repeatKey(ebiten.KeyEnd):
		delta = len(world.Targets) + panel.count()
	}
	if delta != 0 {
		if panel.focus == debugDetail && panel.tab == debugLists && panel.list < 0 {
			panel.cursor = max(0, min(panel.cursor+delta, panel.count()-1))
			panel.offset = min(panel.cursor, max(panel.offset, panel.cursor-panel.rows()+1))
		} else if panel.focus == debugDetail && panel.tab != debugSprites {
			panel.scroll(debugDetail, delta, world)
		} else {
			panel.focus = debugTargets
			selected = min(max(selected+delta, 0), len(world.Targets)-1)
			panel.selectTarget(world.Targets[selected])
			panel.first = min(selected, max(panel.first, selected-panel.rows()+1))
		}
	}
	return true, step
}

func (panel *inspector) scroll(control, delta int, world *rt.World) {
	if control == debugTargets {
		panel.first += delta
	} else {
		panel.offset += delta
	}
	panel.syncTarget(world)
}

func (player *game) debugAction(control, row int) bool {
	panel := &player.debug
	switch control {
	case debugPause:
		player.invokeControl(pauseFocus)
	case debugStep:
		return player.world.Paused
	case debugRestart:
		player.invokeControl(flagFocus)
	case debugClose:
		player.toggleInspector()
	case debugSprites, debugVariables, debugLists, debugScripts:
		panel.tab, panel.offset, panel.list, panel.cursor = control, 0, -1, 0
	case debugTargets:
		if panel.enabled(debugDetail, player.world) {
			panel.focus = debugDetail
		}
	case debugDetail:
		switch panel.tab {
		case debugSprites:
			panel.target.Visible = !panel.target.Visible
		case debugLists:
			if panel.list >= 0 {
				if row == 0 {
					panel.cursor, panel.offset, panel.list = panel.list, panel.list, -1
				}
			} else if panel.offset+row < len(panel.target.Lists) {
				panel.list, panel.offset = panel.offset+row, 0
			}
		}
	}
	return false
}
