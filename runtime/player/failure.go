package player

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"go.uber.org/zap"
)

type faultPanel struct {
	logged              bool
	width, offset, rows int
	lines               []string
	goStart             int
}

func (player *game) updateFailure() error {
	panel := &player.fault
	if !panel.logged {
		panel.logged = true
		player.question.field.Blur()
		player.logger.Error("player.stopped", zap.Any("failure", player.world.Failure))
	}
	_, wheel := ebiten.Wheel()
	panel.offset -= int(wheel * 3)
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		return ebiten.Termination
	case repeatKey(ebiten.KeyDown):
		panel.offset++
	case repeatKey(ebiten.KeyUp):
		panel.offset--
	case repeatKey(ebiten.KeyPageDown):
		panel.offset += panel.rows
	case repeatKey(ebiten.KeyPageUp):
		panel.offset -= panel.rows
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		panel.offset = 0
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		panel.offset = len(panel.lines)
	}
	panel.offset = max(0, min(panel.offset, len(panel.lines)-panel.rows))
	return nil
}

func (player *game) wrapFailure(width int) {
	panel, failure := &player.fault, player.world.Failure
	panel.width, panel.offset, panel.lines = width, 0, nil
	appendText := func(value string) {
		for value != "" && len(panel.lines) < 512 {
			line, rest := player.splitLine(value, float64(width-40))
			panel.lines = append(panel.lines, line)
			value = rest
		}
	}
	appendText(failure.Message)
	panel.lines = append(panel.lines, "")
	for _, frame := range slices.Backward(failure.Frames) {
		if len(panel.lines) >= 240 {
			panel.lines = append(panel.lines, "…")
			break
		}
		if frame.Operation != "" {
			appendText(fmt.Sprintf("at %s   [%s]", frame.Operation, frame.Block))
		}
		if frame.Procedure != "" {
			appendText("in " + frame.Procedure)
		}
	}
	panel.goStart = len(panel.lines)
	panel.lines = append(panel.lines, "", "Go stack")
	appendText(strings.ReplaceAll(failure.Stack, "\t", "  "))
}

func (player *game) drawFailure(screen *ebiten.Image) {
	panel, failure := &player.fault, player.world.Failure
	width, height := screen.Bounds().Dx(), screen.Bounds().Dy()
	if panel.width != width {
		player.wrapFailure(width)
	}
	panel.rows = max(1, (height-108)/20)
	panel.offset = max(0, min(panel.offset, len(panel.lines)-panel.rows))
	red := color.RGBA{255, 122, 126, 255}
	ink := color.RGBA{247, 247, 248, 255}
	muted := color.RGBA{188, 192, 207, 255}
	screen.Fill(color.RGBA{25, 26, 31, 255})
	debugFill(screen, image.Rect(0, 0, width, 4), red)
	player.label(screen, failure.Kind+"   /   All scripts stopped", 18, 15, red)
	where := failure.Target
	if failure.Event != "" {
		where += "   /   " + failure.Event
	}
	player.label(screen, player.fitLine(where, float64(width-36)), 18, 39, ink)
	debugFill(screen, image.Rect(18, 65, width-18, 66), color.RGBA{77, 78, 84, 255})
	for row := 0; row < panel.rows && panel.offset+row < len(panel.lines); row++ {
		index := panel.offset + row
		shade := ink
		if index >= panel.goStart {
			shade = muted
		} else if strings.HasPrefix(panel.lines[index], "at ") {
			shade = red
		}
		player.label(screen, panel.lines[index], 18, float64(75+row*20), shade)
	}
	footer := fmt.Sprintf("Scroll: Up / Down     Esc: Exit     %d / %d", min(panel.offset+panel.rows, len(panel.lines)), len(panel.lines))
	player.label(screen, player.fitLine(footer, float64(width-28)), 18, float64(height-26), muted)
}
