package player

import (
	"image"
	"image/color"
	"math"
	"strconv"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type listView struct {
	monitor *rt.ListMonitor
	items   *rt.List
	bounds  image.Rectangle
	rows    int
	offset  int
}

func (player *game) initLists() {
	for _, target := range player.world.Targets {
		for slot := range target.ListMonitors {
			if slot >= len(target.Lists) {
				break
			}
			monitor := &target.ListMonitors[slot]
			width, height := monitor.Width, monitor.Height
			if width <= 0 {
				width = 120
			}
			if height <= 0 {
				height = 160
			}
			size := image.Pt(int(clamp(width, 100, stageWidth)), int(clamp(height, 64, stageHeight)))
			origin := image.Pt(int(clamp(monitor.X, 0, float64(stageWidth-size.X))), int(clamp(monitor.Y, 0, float64(stageHeight-size.Y))))
			player.lists = append(player.lists, listView{
				monitor: monitor, items: &target.Lists[slot], bounds: image.Rectangle{Min: origin, Max: origin.Add(size)},
				rows: (size.Y - 44) / lineHeight,
			})
		}
	}
}

func (player *game) updateLists(mouseX, mouseY int) bool {
	for index := len(player.lists) - 1; index >= 0; index-- {
		view := &player.lists[index]
		if !view.monitor.Visible || !image.Pt(mouseX, mouseY).In(view.bounds) {
			continue
		}
		_, wheel := ebiten.Wheel()
		view.offset -= int(math.Round(wheel * 3))
		return true
	}
	return false
}

func (player *game) drawLists() {
	for index := range player.lists {
		view := &player.lists[index]
		if !view.monitor.Visible {
			continue
		}
		items := *view.items
		view.offset = max(0, min(view.offset, len(items)-view.rows))
		left, top := float64(view.bounds.Min.X), float64(view.bounds.Min.Y)
		width, height := float64(view.bounds.Dx()), float64(view.bounds.Dy())
		roundedBox(player.stage, float32(left), float32(top), float32(width), float32(height), 5, barColor, lineColor)
		player.label(player.stage, player.fitLine(view.monitor.Name, width-12), left+6, top+2, ink)
		vector.FillRect(player.stage, float32(left+3), float32(top+22), float32(width-6), float32(height-44), color.White, false)
		for row := 0; row < view.rows && view.offset+row < len(items); row++ {
			item := view.offset + row
			baseline := top + 22 + float64(row*lineHeight)
			player.label(player.stage, strconv.Itoa(item+1), left+5, baseline, mutedInk)
			player.label(player.stage, player.fitLine(items[item].String(), width-59), left+50, baseline, ink)
		}
		if len(items) > view.rows {
			thumb := max(8, (height-44)*float64(view.rows)/float64(len(items)))
			position := (height - 44 - thumb) * float64(view.offset) / float64(len(items)-view.rows)
			vector.FillRect(player.stage, float32(left+width-6), float32(top+22+position), 3, float32(thumb), mutedInk, false)
		}
		player.label(player.stage, "length: "+strconv.Itoa(len(items)), left+6, top+height-21, ink)
	}
}
