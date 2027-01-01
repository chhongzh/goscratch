package player

import (
	"math"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (player *game) initPen() {
	player.world.OnClearPen = func() {
		if player.penLayer != nil {
			player.penLayer.Clear()
		}
	}
	player.world.OnStamp = func(target *rt.Target) {
		stamp := *target
		stamp.Visible = true
		stage := player.stage
		player.stage = player.ink()
		player.drawTarget(&stamp)
		player.stage = stage
	}
	player.world.OnPen = player.stroke
}

func (player *game) ink() *ebiten.Image {
	if player.penLayer == nil {
		player.penLayer = ebiten.NewImage(stageWidth, stageHeight)
	}
	return player.penLayer
}

func (player *game) drawPen() {
	if player.penLayer != nil {
		player.stage.DrawImage(player.penLayer, nil)
	}
}

func (player *game) stroke(fromX, fromY, toX, toY float64, pen rt.PenState) {
	if pen.Color.A == 0 || !(max(math.Abs(fromX), math.Abs(fromY), math.Abs(toX), math.Abs(toY)) < math.MaxFloat32) {
		return
	}
	startX, startY := float32(stageWidth/2+fromX), float32(stageHeight/2-fromY)
	endX, endY := float32(stageWidth/2+toX), float32(stageHeight/2-toY)
	width := float32(pen.Size)
	if startX == endX && startY == endY {
		vector.FillCircle(player.ink(), startX, startY, width/2, pen.Color, true)
		return
	}
	var path vector.Path
	path.MoveTo(startX, startY)
	path.LineTo(endX, endY)
	stroke := vector.StrokeOptions{Width: width, LineCap: vector.LineCapRound}
	options := vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(pen.Color)
	vector.StrokePath(player.ink(), &path, &stroke, &options)
}
