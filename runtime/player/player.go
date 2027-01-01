package player

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"runtime"
	"slices"
	"strings"
	"time"

	rt "github.com/chhongzh/goscratch/runtime"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"go.uber.org/zap"
)

const (
	stageWidth  = rt.StageWidth
	stageHeight = rt.StageHeight
)

type game struct {
	logger        *zap.Logger
	fault         faultPanel
	frameInterval time.Duration
	ctx           context.Context
	nextFrame     time.Time
	world         *rt.World
	warn          warningHandler
	assets        fs.FS
	stage         *ebiten.Image
	samples       []byte
	penLayer      *ebiten.Image
	costumes      map[string]*costumeImage
	colorShader   *ebiten.Shader
	drawOrder     []*rt.Target
	lists         []listView
	variables     []variableView
	slider        *variableView
	pressedKeys   []ebiten.Key
	previousKeys  map[string]bool
	voices        soundBank
	controls      bool
	focus         int
	face          text.Face
	monitorFace   text.Face
	question      answerField
	debug         inspector
	stagePress    bool
	drag          *rt.Target
	dragOffsetX   float64
	dragOffsetY   float64
}

type warningHandler func(message, asset string, err error)

func Run(project *rt.Project, assets fs.FS) error {
	return RunContext(context.Background(), project, assets)
}

func RunContext(ctx context.Context, project *rt.Project, assets fs.FS) error {
	return run(ctx, project, assets, buildInfo("", ""))
}

func run(ctx context.Context, project *rt.Project, assets fs.FS, info programInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if project == nil {
		return fmt.Errorf("play project: nil project")
	}
	logger, err := zap.NewProduction(zap.Fields(zap.String("process", "goscratch")))
	if err != nil {
		return fmt.Errorf("initialize player logger: %w", err)
	}
	defer logger.Sync()
	logger.Info("powered by goscratch", zap.String("version", info.Engine), zap.String("sdk", info.SDK), zap.String("built", info.Built), zap.String("vcs", info.Revision))
	warn := func(message, asset string, err error) {
		logger.Warn(message, zap.String("asset", asset), zap.Error(err))
	}

	face, monitorFace, err := newFaces()
	if err != nil {
		return fmt.Errorf("load embedded fonts: %w", err)
	}
	colorShader, err := ebiten.NewShader([]byte(colorShaderSource))
	if err != nil {
		return fmt.Errorf("compile costume shader: %w", err)
	}
	world := rt.NewContext(ctx, project)
	world.OnCloudError = func(err error) { logger.Warn("cloud.disconnected", zap.Error(err)) }
	logger.Info("player.start", zap.String("platform", runtime.GOOS+"/"+runtime.GOARCH), zap.Bool("debug", project.Debug), zap.Bool("controls", project.Controls), zap.Int("tickRate", world.TickRate), zap.Int("maxFPS", project.MaxFPS))
	defer func() { logger.Info("player.exit", zap.Int64("frame", world.Stats().Frame)) }()
	player := &game{
		logger:       logger,
		ctx:          ctx,
		world:        world,
		warn:         warn,
		assets:       assets,
		stage:        ebiten.NewImage(stageWidth, stageHeight),
		costumes:     make(map[string]*costumeImage),
		colorShader:  colorShader,
		previousKeys: make(map[string]bool),
		voices:       soundBank{assets: assets, warn: warn},
		controls:     project.Controls,
		focus:        stageFocus,
		face:         face,
		monitorFace:  monitorFace,
	}
	defer player.question.field.Blur()
	player.debug.lockPlayback = !project.Controls
	defer player.voices.stop()
	defer world.Close()
	player.initPen()
	player.initLists()
	player.initVariables()
	world.HitTest = player.hitTest
	world.TouchingTarget = player.touchingTarget
	world.TouchingColor = player.touchingColor
	world.CostumeBounds = player.costumeBounds
	world.OnSound = player.voices.play
	world.OnStopSounds = player.voices.stop
	world.OnPause = player.voices.pause
	switch runtime.GOOS {
	case "linux", "windows", "darwin", "freebsd", "netbsd":
		world.OnTitle = func(title string) {
			ebiten.SetWindowTitle(title)
			logger.Debug("window.title", zap.String("title", title))
		}
		world.OnWindow = ebiten.SetWindowSize
		world.OnFullscreen = ebiten.SetFullscreen
	}
	for _, target := range project.Targets {
		if target != nil {
			for _, costume := range target.Costumes {
				player.costume(costume.File)
			}
		}
	}

	title := project.Title
	if title == "" {
		title = world.Stage.Name
		if title == "" || title == "Stage" {
			title = "Scratch"
		}
	}
	width, height := player.Layout(0, 0)
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle(title)
	ebiten.SetTPS(world.TickRate)
	ebiten.SetVsyncEnabled(project.MaxFPS == 0)
	if project.MaxFPS > 0 {
		player.frameInterval = time.Second / time.Duration(project.MaxFPS)
	}
	if project.Debug {
		player.toggleInspector()
	}
	world.GreenFlag()
	logger.Info("player.ready", zap.String("title", title), zap.Bool("inspector", player.debug.open), zap.Int("targets", len(world.Targets)), zap.Bool("vsync", ebiten.IsVsyncEnabled()))
	return ebiten.RunGameWithOptions(player, &ebiten.RunGameOptions{SingleThread: true})
}

func (player *game) Layout(width, height int) (int, int) {
	if player.world.Failure != nil {
		return min(1200, max(320, width)), min(1000, max(280, height))
	}
	return player.debug.layout(width, height, stageHeight+player.stageTop())
}

func (player *game) Update() error {
	defer player.world.Recover()
	if player.world.Exited || player.ctx.Err() != nil {
		return ebiten.Termination
	}
	if player.world.Failure != nil {
		return player.updateFailure()
	}
	mouseX, mouseY := ebiten.CursorPosition()
	pressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	captured, step := player.updateInspector(image.Pt(mouseX, mouseY), pressed)
	if captured {
		player.stagePress, player.world.MouseDown, player.drag = false, false, nil
		player.slider = nil
	} else {
		controlInput := player.updateControls(mouseX, mouseY, pressed)
		player.syncQuestion()
		answerInput := player.updateQuestion(mouseX, mouseY-player.stageTop(), pressed)
		variableInput := player.updateVariables(mouseX, mouseY-player.stageTop(), pressed && !answerInput && !controlInput)
		listInput := player.updateLists(mouseX, mouseY-player.stageTop())
		player.updatePointer(mouseX, mouseY-player.stageTop(), pressed, controlInput || answerInput || variableInput || listInput)
	}
	player.updateKeys(captured || player.question.field.IsFocused() || player.focus >= sliderFocus)
	player.voices.update()
	if step {
		player.world.Resume()
		player.world.Tick()
		player.world.Pause()
	} else if !player.debug.open || !player.world.Paused {
		player.world.Tick()
	}
	player.syncQuestion()
	if player.world.Stopped && (player.focus == pauseFocus || player.focus == stopFocus) {
		player.setFocus(flagFocus)
	}
	if player.world.Exited {
		return ebiten.Termination
	}
	return nil
}

func (player *game) drawScene(exclude *rt.Target) []*rt.Target {
	player.stage.Fill(color.White)
	if player.world.Stage != exclude {
		player.drawTarget(player.world.Stage)
	}
	player.drawPen()
	order := player.orderedSprites()
	for _, target := range order {
		if target != exclude {
			player.drawTarget(target)
		}
	}
	return order
}

func (player *game) Draw(screen *ebiten.Image) {
	defer player.world.Recover()
	if player.frameInterval > 0 {
		time.Sleep(time.Until(player.nextFrame))
		player.nextFrame = time.Now().Add(player.frameInterval)
	}
	if player.world.Failure != nil {
		player.drawFailure(screen)
		return
	}
	order := player.drawScene(nil)
	player.drawSpeech(order)
	player.drawLists()
	player.drawVariables()
	player.drawQuestion()
	var options ebiten.DrawImageOptions
	options.GeoM.Translate(0, float64(player.stageTop()))
	screen.DrawImage(player.stage, &options)
	if player.controls {
		player.drawControls(screen)
	}
	if player.debug.open && !player.debug.area.Empty() {
		player.drawInspector(screen)
	}
}

func (player *game) orderedSprites() []*rt.Target {
	player.drawOrder = player.drawOrder[:0]
	for _, target := range player.world.Targets {
		if target != nil && !target.IsStage && target != player.world.Stage {
			player.drawOrder = append(player.drawOrder, target)
		}
	}
	slices.SortStableFunc(player.drawOrder, func(first, second *rt.Target) int {
		if first.Layer < second.Layer {
			return -1
		}
		if first.Layer > second.Layer {
			return 1
		}
		return 0
	})
	return player.drawOrder
}

func (player *game) updatePointer(mouseX, mouseY int, pressed, consumed bool) {
	world := player.world
	inside := image.Pt(mouseX, mouseY).In(image.Rect(0, 0, stageWidth, stageHeight))
	world.MouseX = float64(min(max(mouseX, 0), stageWidth)) - stageWidth/2
	world.MouseY = stageHeight/2 - float64(min(max(mouseY, 0), stageHeight))
	if pressed {
		player.stagePress = inside && !consumed
	}
	world.MouseDown = player.stagePress && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	if !world.MouseDown {
		player.stagePress = false
		player.drag = nil
	}
	if player.drag != nil {
		if !slices.Contains(world.Targets, player.drag) {
			player.drag = nil
		} else {
			player.drag.X = world.MouseX + player.dragOffsetX
			player.drag.Y = world.MouseY + player.dragOffsetY
		}
	}
	if !pressed || !player.stagePress {
		return
	}
	order := player.orderedSprites()
	for index := len(order) - 1; index >= 0; index-- {
		target := order[index]
		if !player.hitTest(target, world.MouseX, world.MouseY) {
			continue
		}
		if target.Draggable {
			player.drag = target
			player.dragOffsetX = target.X - world.MouseX
			player.dragOffsetY = target.Y - world.MouseY
		}
		world.Click(target)
		return
	}
	if world.Stage != nil {
		world.Click(world.Stage)
	}
}

func (player *game) updateKeys(consumed bool) {
	world := player.world
	clear(world.Keys)
	player.pressedKeys = inpututil.AppendPressedKeys(player.pressedKeys[:0])
	for _, key := range player.pressedKeys {
		name := scratchKey(key)
		if name == "" {
			continue
		}
		if !consumed && !player.interfaceKey(key) {
			if !world.Keys[name] && !player.previousKeys[name] {
				world.KeyDown(name)
			}
			world.Keys[name] = true
		}
	}
	clear(player.previousKeys)
	for _, key := range player.pressedKeys {
		name := scratchKey(key)
		if name != "" {
			player.previousKeys[name] = true
		}
	}
}

func (player *game) interfaceKey(key ebiten.Key) bool {
	if inspectorKey(key) {
		return true
	}
	if key == ebiten.KeyTab && (player.controls || player.question.active) {
		return true
	}
	if !player.controls {
		return false
	}
	if playShortcut(key) {
		return true
	}
	return player.focus >= flagFocus && player.focus <= stopFocus &&
		(key == ebiten.KeySpace || key == ebiten.KeyEnter || key == ebiten.KeyNumpadEnter)
}

func scratchKey(key ebiten.Key) string {
	switch key {
	case ebiten.KeyArrowUp:
		return "up arrow"
	case ebiten.KeyArrowDown:
		return "down arrow"
	case ebiten.KeyArrowLeft:
		return "left arrow"
	case ebiten.KeyArrowRight:
		return "right arrow"
	case ebiten.KeySpace:
		return "space"
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		return "enter"
	case ebiten.KeyBackquote:
		return "`"
	case ebiten.KeyBackslash:
		return "\\"
	case ebiten.KeyBracketLeft:
		return "["
	case ebiten.KeyBracketRight:
		return "]"
	case ebiten.KeyComma:
		return ","
	case ebiten.KeyEqual, ebiten.KeyNumpadEqual:
		return "="
	case ebiten.KeyMinus, ebiten.KeyNumpadSubtract:
		return "-"
	case ebiten.KeyNumpadAdd:
		return "+"
	case ebiten.KeyNumpadMultiply:
		return "*"
	case ebiten.KeyPeriod, ebiten.KeyNumpadDecimal:
		return "."
	case ebiten.KeyQuote:
		return "'"
	case ebiten.KeySemicolon:
		return ";"
	case ebiten.KeySlash, ebiten.KeyNumpadDivide:
		return "/"
	}
	if key >= ebiten.KeyDigit0 && key <= ebiten.KeyDigit9 {
		return string(rune('0' + key - ebiten.KeyDigit0))
	}
	if key >= ebiten.KeyNumpad0 && key <= ebiten.KeyNumpad9 {
		return string(rune('0' + key - ebiten.KeyNumpad0))
	}
	if key >= ebiten.KeyA && key <= ebiten.KeyZ {
		return string(rune('a' + key - ebiten.KeyA))
	}
	return strings.ToLower(key.String())
}
