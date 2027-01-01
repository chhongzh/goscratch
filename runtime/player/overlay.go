package player

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/exp/textinput"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	stageFocus = iota - 1
	flagFocus
	pauseFocus
	stopFocus
	answerFocus
	sliderFocus
)

const (
	barHeight    = 48
	lineHeight   = 19
	questionTop  = stageHeight - 64
	answerTop    = stageHeight - 47
	answerRight  = stageWidth - 8
	submitLeft   = answerRight - 65
	answerBottom = stageHeight - 3
)

var (
	ink       = color.RGBA{R: 36, G: 48, B: 61, A: 255}
	mutedInk  = color.RGBA{R: 76, G: 91, B: 108, A: 255}
	lineColor = color.RGBA{R: 111, G: 127, B: 147, A: 255}
	focusBlue = color.RGBA{R: 37, G: 80, B: 161, A: 255}
	barColor  = color.RGBA{R: 241, G: 244, B: 249, A: 255}
	hoverFill = color.RGBA{R: 230, G: 238, B: 250, A: 255}
	flagGreen = color.RGBA{R: 28, G: 115, B: 53, A: 255}
	stopRed   = color.RGBA{R: 183, G: 42, B: 47, A: 255}
)

type answerField struct {
	field  textinput.Field
	active bool
	id     uint64
	failed bool
	runes  []rune
}

func (player *game) stageTop() int {
	if player.controls {
		return barHeight
	}
	return 0
}

func (player *game) setFocus(focus int) {
	player.focus = focus
	if focus == answerFocus {
		player.question.field.Focus()
	} else if player.question.field.IsFocused() {
		player.question.field.Blur()
	}
}

func playShortcut(key ebiten.Key) bool {
	return key == ebiten.KeyF5 || key == ebiten.KeyF6 || key == ebiten.KeyF7
}

func controlRect(button int) image.Rectangle {
	left := 8 + 118*button
	return image.Rect(left, 2, left+112, 46)
}

func enterPressed() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)
}

func (player *game) cycleFocus() {
	delta := 1
	if ebiten.IsKeyPressed(ebiten.KeyShift) {
		delta = -1
	}
	for next := player.focus; ; {
		next += delta
		if next >= sliderFocus+len(player.variables) {
			next = stageFocus
		} else if next < stageFocus {
			next = sliderFocus + len(player.variables) - 1
		}
		if next >= sliderFocus && !player.variables[next-sliderFocus].isSlider() {
			continue
		}
		if !player.controls && next >= flagFocus && next <= stopFocus {
			continue
		}
		if next == answerFocus && !player.question.active {
			continue
		}
		if (next == pauseFocus || next == stopFocus) && player.world.Stopped {
			continue
		}
		player.setFocus(next)
		return
	}
}

func (player *game) invokeControl(button int) {
	switch button {
	case flagFocus:
		player.world.GreenFlag()
		player.drag = nil
	case pauseFocus:
		if player.world.Paused {
			player.world.Resume()
		} else {
			player.world.Pause()
		}
	case stopFocus:
		player.world.StopAll()
		player.drag = nil
	}
}

func (player *game) updateControls(mouseX, mouseY int, pressed bool) bool {
	if !player.controls {
		if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
			player.cycleFocus()
		}
		if pressed && player.focus >= sliderFocus {
			player.setFocus(stageFocus)
		}
		return false
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyF5):
		player.invokeControl(flagFocus)
		return true
	case inpututil.IsKeyJustPressed(ebiten.KeyF6):
		player.invokeControl(pauseFocus)
		return true
	case inpututil.IsKeyJustPressed(ebiten.KeyF7):
		player.invokeControl(stopFocus)
		return true
	case inpututil.IsKeyJustPressed(ebiten.KeyTab):
		player.cycleFocus()
		return true
	}
	if pressed && mouseY >= 0 && mouseY < barHeight {
		for button := flagFocus; button <= stopFocus; button++ {
			if image.Pt(mouseX, mouseY).In(controlRect(button)) && (button == flagFocus || !player.world.Stopped) {
				player.setFocus(stageFocus)
				player.invokeControl(button)
				break
			}
		}
		return true
	}
	if player.focus >= flagFocus && player.focus <= stopFocus && (enterPressed() || inpututil.IsKeyJustPressed(ebiten.KeySpace)) {
		player.invokeControl(player.focus)
		if player.world.Stopped && player.focus != flagFocus {
			player.setFocus(flagFocus)
		}
		return true
	}
	if pressed && player.focus != answerFocus && mouseY >= barHeight {
		player.setFocus(stageFocus)
	}
	return false
}

func (player *game) drawControls(dst *ebiten.Image) {
	vector.FillRect(dst, 0, 0, stageWidth, barHeight, barColor, false)
	vector.FillRect(dst, 0, barHeight-1, stageWidth, 1, lineColor, false)
	mouseX, mouseY := ebiten.CursorPosition()
	labels := [3]string{"Start  F5", "Pause  F6", "Stop  F7"}
	status := "Running"
	if player.world.Paused {
		labels[pauseFocus] = "Resume  F6"
		status = "Paused"
	} else if player.world.Stopped {
		status = "Stopped"
	}
	for button, label := range labels {
		bounds := controlRect(button)
		left, top := float32(bounds.Min.X), float32(bounds.Min.Y)
		fore, fill := ink, color.Color(color.White)
		disabled := button != flagFocus && player.world.Stopped
		if disabled {
			fore, fill = mutedInk, barColor
		} else if image.Pt(mouseX, mouseY).In(bounds) {
			fill = hoverFill
		}
		stroke := lineColor
		if player.focus == button && !disabled {
			stroke = focusBlue
		}
		roundedBox(dst, left, top, float32(bounds.Dx()), float32(bounds.Dy()), 6, fill, stroke)
		if player.focus == button && !disabled {
			vector.StrokeRect(dst, left+3, top+3, float32(bounds.Dx()-6), float32(bounds.Dy()-6), 1, focusBlue, false)
		}
		player.drawControlIcon(dst, button, left+12, top+15, disabled)
		player.label(dst, label, float64(left+32), float64(top+12), fore)
	}
	player.label(dst, status, stageWidth-14-text.Advance(status, player.face), 14, mutedInk)
}

func (player *game) drawControlIcon(dst *ebiten.Image, button int, left, top float32, disabled bool) {
	switch button {
	case flagFocus:
		vector.FillRect(dst, left, top, 2, 15, flagGreen, false)
		fillPolygon(dst, flagGreen, left+2, top, left+14, top+2, left+11, top+5, left+14, top+8, left+2, top+8)
	case pauseFocus:
		shade := ink
		if disabled {
			shade = mutedInk
		}
		if player.world.Paused {
			fillPolygon(dst, shade, left+2, top, left+13, top+7, left+2, top+14)
		} else {
			vector.FillRect(dst, left+2, top+1, 3, 12, shade, false)
			vector.FillRect(dst, left+9, top+1, 3, 12, shade, false)
		}
	case stopFocus:
		shade := stopRed
		if disabled {
			shade = mutedInk
		}
		fillPolygon(dst, shade, left+4, top, left+10, top, left+14, top+4, left+14, top+10,
			left+10, top+14, left+4, top+14, left, top+10, left, top+4)
	}
}

func (player *game) syncQuestion() {
	question := &player.question
	if !player.world.Asking {
		if question.active {
			question.active = false
			if player.focus == answerFocus {
				player.setFocus(stageFocus)
			}
		}
		return
	}
	if !question.active || question.id != player.world.QuestionID {
		question.active, question.id = true, player.world.QuestionID
		question.field.SetTextAndSelection("", 0, 0)
		if !player.debug.focused() {
			player.setFocus(answerFocus)
		}
	}
}

func (player *game) updateQuestion(mouseX, mouseY int, pressed bool) bool {
	question := &player.question
	if !question.active {
		return false
	}
	inside := mouseX >= 0 && mouseX < stageWidth && mouseY >= questionTop && mouseY < stageHeight
	if pressed && inside {
		player.setFocus(answerFocus)
	}
	if !question.field.IsFocused() {
		return inside && pressed
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		player.setFocus(stageFocus)
		return true
	}
	wasComposing := question.field.UncommittedTextLengthInBytes() != 0
	var handled bool
	if !question.failed {
		caret := min(submitLeft-8, 17+int(text.Advance(question.field.Text(), player.face)))
		caretTop := player.stageTop() + answerTop + 10
		var err error
		handled, err = question.field.HandleInputWithBounds(image.Rect(caret, caretTop, caret+1, caretTop+lineHeight))
		if err != nil {
			player.warn("initialize answer text input", "", err)
			question.failed = true
		}
	}
	isComposing := question.field.UncommittedTextLengthInBytes() != 0
	submitBounds := image.Rect(submitLeft, answerTop, answerRight, answerBottom)
	if (pressed && image.Pt(mouseX, mouseY).In(submitBounds)) || (enterPressed() && !wasComposing && !isComposing) {
		answer := strings.Map(func(char rune) rune {
			if unicode.IsControl(char) {
				return -1
			}
			return char
		}, question.field.Text())
		player.world.Submit(answer)
		return true
	}
	if !handled && !isComposing {
		question.edit()
	}
	return pressed && inside
}

func (question *answerField) edit() {
	value := question.field.Text()
	start, end := question.field.Selection()
	if (ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)) && inpututil.IsKeyJustPressed(ebiten.KeyA) {
		question.field.SetSelection(0, len(value))
		return
	}
	if repeatKey(ebiten.KeyBackspace) && start > 0 && start == end {
		_, size := utf8.DecodeLastRuneInString(value[:start])
		start -= size
	}
	if repeatKey(ebiten.KeyDelete) && end < len(value) && start == end {
		_, size := utf8.DecodeRuneInString(value[end:])
		end += size
	}
	if repeatKey(ebiten.KeyBackspace) || repeatKey(ebiten.KeyDelete) {
		question.field.SetTextAndSelection(value[:start]+value[end:], start, start)
		return
	}
	switch {
	case repeatKey(ebiten.KeyArrowLeft):
		if start == end && start > 0 {
			_, size := utf8.DecodeLastRuneInString(value[:start])
			start -= size
		}
		question.field.SetSelection(start, start)
	case repeatKey(ebiten.KeyArrowRight):
		if start == end && end < len(value) {
			_, size := utf8.DecodeRuneInString(value[end:])
			end += size
		}
		question.field.SetSelection(end, end)
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		question.field.SetSelection(0, 0)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		question.field.SetSelection(len(value), len(value))
	default:
		question.runes = ebiten.AppendInputChars(question.runes[:0])
		if len(question.runes) != 0 {
			printed := strings.Map(func(char rune) rune {
				if !unicode.IsPrint(char) {
					return -1
				}
				return char
			}, string(question.runes))
			if printed != "" {
				caret := start + len(printed)
				question.field.SetTextAndSelection(value[:start]+printed+value[end:], caret, caret)
			}
		}
	}
}

func repeatKey(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	return duration == 1 || (duration >= 13 && (duration-13)%2 == 0)
}

func (player *game) drawQuestion() {
	if !player.question.active {
		return
	}
	stage := player.stage
	vector.FillRect(stage, 0, questionTop, stageWidth, stageHeight-questionTop, barColor, false)
	vector.FillRect(stage, 0, questionTop, stageWidth, 1, lineColor, false)
	caption := "Type an answer"
	if !visibleSpeaker(player.world.QuestionTarget) && player.world.Question != "" {
		caption = player.world.Question
	}
	player.label(stage, player.fitLine(caption, stageWidth-24), 12, questionTop, ink)
	stroke := lineColor
	if player.question.field.IsFocused() {
		stroke = focusBlue
	}
	roundedBox(stage, 8, answerTop, submitLeft-12, answerBottom-answerTop, 5, color.White, stroke)
	roundedBox(stage, submitLeft, answerTop, answerRight-submitLeft, answerBottom-answerTop, 5, focusBlue, focusBlue)
	player.label(stage, "Enter", submitLeft+15, answerTop+12, color.White)
	player.drawAnswerText()
}

func (player *game) drawAnswerText() {
	field := &player.question.field
	value := field.TextForRendering()
	start, end := field.Selection()
	uncommitted := field.UncommittedTextLengthInBytes()
	if uncommitted > 0 {
		_, caret, _ := field.CompositionSelection()
		start, end = start+caret, start+caret
	}
	start, end = min(start, len(value)), min(end, len(value))
	caretX := text.Advance(value[:start], player.face)
	available := float64(submitLeft - 28)
	offset := max(caretX-available, 0)
	clip := player.stage.SubImage(image.Rect(14, answerTop+2, submitLeft-9, answerBottom-2)).(*ebiten.Image)
	left, top := 16-offset, float64(answerTop+12)
	if field.IsFocused() && start != end {
		selectWidth := text.Advance(value[:end], player.face) - caretX
		vector.FillRect(clip, float32(left+caretX), float32(top), float32(selectWidth), lineHeight, hoverFill, false)
	}
	player.label(clip, value, left, top, ink)
	if field.IsFocused() && start == end {
		vector.FillRect(clip, float32(left+caretX), float32(top+2), 1, lineHeight-3, focusBlue, false)
	}
}

func visibleSpeaker(target *rt.Target) bool {
	return target != nil && !target.IsStage && target.Visible && target.Ghost < 100
}

func (player *game) drawSpeech(order []*rt.Target) {
	if stage := player.world.Stage; stage != nil && stage.Speech != "" {
		player.drawBubble(stage.Speech, stageWidth/2, 8, false, stage.Thinking, player.question.active)
	}
	for _, target := range order {
		if !visibleSpeaker(target) {
			continue
		}
		message, thinking := target.Speech, target.Thinking
		if player.question.active && player.world.QuestionTarget == target {
			message, thinking = player.world.Question, false
		}
		if message == "" {
			continue
		}
		centerX, top := stageWidth/2+target.X, stageHeight/2-target.Y
		left, _, right, upper := player.costumeBounds(target)
		if right > left {
			centerX = stageWidth/2 + (left+right)/2
			top = stageHeight/2 - upper
		}
		player.drawBubble(message, centerX, top, true, thinking, player.question.active)
	}
}

func (player *game) drawBubble(message string, anchorX, anchorY float64, tail, thinking, asking bool) {
	const padding = 9
	lines := player.wrapBubble(message)
	var width float64
	for _, line := range lines {
		width = max(width, text.Advance(line, player.face))
	}
	width = max(width+padding*2, 46)
	height := float64(len(lines)*lineHeight + padding*2)
	bottom := float64(stageHeight - 6)
	if asking {
		bottom = questionTop - 6
	}
	top := anchorY
	if tail {
		top -= height + 10
	}
	top = clamp(top, 5, bottom-height-6)
	left := clamp(anchorX, 6, stageWidth-width-6)
	if tail {
		tailX := float32(clamp(anchorX, left+12, left+width-12))
		tailY := float32(top + height)
		if thinking {
			vector.FillCircle(player.stage, tailX, tailY+5, 4, lineColor, true)
			vector.FillCircle(player.stage, tailX, tailY+5, 3, color.White, true)
			vector.FillCircle(player.stage, tailX-5, tailY+11, 2, color.White, true)
		} else {
			fillPolygon(player.stage, lineColor, tailX-8, tailY-3, tailX+5, tailY-3, tailX-4, tailY+9)
			fillPolygon(player.stage, color.White, tailX-6, tailY-3, tailX+3, tailY-3, tailX-4, tailY+6)
		}
	}
	roundedBox(player.stage, float32(left), float32(top), float32(width), float32(height), 9, color.White, lineColor)
	for index, line := range lines {
		player.label(player.stage, line, left+padding, top+padding+float64(index*lineHeight), ink)
	}
}

func (player *game) wrapBubble(message string) []string {
	const width, maxLines = 205, 5
	var lines []string
	for len(lines) < maxLines && message != "" {
		if len(lines) == maxLines-1 {
			lines = append(lines, player.fitLine(message, width))
			break
		}
		line, rest := player.splitLine(message, width)
		lines = append(lines, line)
		message = rest
	}
	return lines
}

func (player *game) fitLine(message string, width float64) string {
	line, rest := player.splitLine(message, width)
	if rest == "" {
		return line
	}
	line, _ = player.splitLine(line, width-text.Advance("…", player.face))
	return line + "…"
}

func (player *game) splitLine(message string, width float64) (line, rest string) {
	last, space := 0, -1
	for index, char := range message {
		if char == '\n' {
			return strings.TrimSpace(message[:index]), message[index+1:]
		}
		_, size := utf8.DecodeRuneInString(message[index:])
		end := index + size
		if last > 0 && text.Advance(message[:end], player.face) > width {
			if space > 0 {
				last = space
			}
			return strings.TrimSpace(message[:last]), strings.TrimLeftFunc(message[last:], unicode.IsSpace)
		}
		if unicode.IsSpace(char) {
			space = index
		}
		last = end
	}
	return strings.TrimSpace(message), ""
}

func (player *game) label(dst *ebiten.Image, label string, left, top float64, shade color.Color) {
	var options text.DrawOptions
	options.GeoM.Translate(math.Round(left), math.Round(top))
	options.ColorScale.ScaleWithColor(shade)
	options.LineSpacing = lineHeight
	text.Draw(dst, label, player.face, &options)
}

func roundedBox(dst *ebiten.Image, left, top, width, height, radius float32, fill color.Color, stroke color.Color) {
	var shape vector.Path
	right, bottom := left+width, top+height
	shape.MoveTo(left+radius, top)
	shape.LineTo(right-radius, top)
	shape.ArcTo(right, top, right, top+radius, radius)
	shape.LineTo(right, bottom-radius)
	shape.ArcTo(right, bottom, right-radius, bottom, radius)
	shape.LineTo(left+radius, bottom)
	shape.ArcTo(left, bottom, left, bottom-radius, radius)
	shape.LineTo(left, top+radius)
	shape.ArcTo(left, top, left+radius, top, radius)
	shape.Close()
	var options vector.DrawPathOptions
	options.AntiAlias = true
	options.ColorScale.ScaleWithColor(fill)
	vector.FillPath(dst, &shape, nil, &options)
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(stroke)
	vector.StrokePath(dst, &shape, &vector.StrokeOptions{Width: 1}, &options)
}

func fillPolygon(dst *ebiten.Image, fill color.Color, points ...float32) {
	var shape vector.Path
	shape.MoveTo(points[0], points[1])
	for index := 2; index+1 < len(points); index += 2 {
		shape.LineTo(points[index], points[index+1])
	}
	shape.Close()
	var options vector.DrawPathOptions
	options.AntiAlias = true
	options.ColorScale.ScaleWithColor(fill)
	vector.FillPath(dst, &shape, nil, &options)
}

//go:embed fonts/NotoSansSC-Regular.otf fonts/OFL.txt
var fontAssets embed.FS

func newFaces() (text.Face, text.Face, error) {
	font, err := fontAssets.Open("fonts/NotoSansSC-Regular.otf")
	if err != nil {
		return nil, nil, err
	}
	fallback, err := text.NewGoTextFaceSource(font)
	if err != nil {
		return nil, nil, err
	}
	makeFace := func(ttf []byte, size float64) (text.Face, error) {
		primary, err := text.NewGoTextFaceSource(bytes.NewReader(ttf))
		if err != nil {
			return nil, err
		}
		return text.NewMultiFace(&text.GoTextFace{Source: primary, Size: size}, &text.GoTextFace{Source: fallback, Size: size})
	}
	regular, err := makeFace(goregular.TTF, 14)
	if err != nil {
		return nil, nil, err
	}
	monitor, err := makeFace(gobold.TTF, 12)
	return regular, monitor, err
}
