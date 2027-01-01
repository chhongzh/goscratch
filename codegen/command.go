package codegen

import (
	"strings"

	"github.com/dave/jennifer/jen"
)

func (context *scriptContext) stack(first string) []jen.Code {
	var body []jen.Code
	for id := first; id != "" && context.err == nil; {
		if context.err = context.build.ctx.Err(); context.err != nil {
			break
		}
		block := context.node(id)
		if block.Shadow {
			block.fail("shadow block used as a command")
			break
		}
		op := block.Opcode
		if op == "procedures_call" {
			op = block.Mutation.ProcCode
		}
		body = append(body, threadCall("At", jen.Lit(id), jen.Lit(op)), block.command())
		if block.Opcode == "procedures_return" {
			break
		}
		id = block.Next
	}
	return body
}

func (block node) substackID(key string) string {
	input := block.wires[key].value()
	if input.literal != nil {
		block.fail("substack %s must reference a command", key)
	}
	return input.block
}

func (block node) substack(key string) []jen.Code {
	return block.stack(block.substackID(key))
}

func (block node) command() jen.Code {
	number := func(key string) *jen.Statement { return block.input(key).number(block.build) }
	text := func(key string) *jen.Statement { return block.input(key).text() }
	value := func(key string) *jen.Statement { return block.input(key).value() }
	boolean := func(key string) *jen.Statement { return block.input(key).boolean() }
	switch block.Opcode {
	case "procedures_call":
		return block.callProcedure(false).code
	case "procedures_return":
		if block.procedure == nil {
			return jen.Return()
		}
		block.procedure.returns = true
		return jen.Return(value("VALUE"))
	case "data_setvariableto":
		return block.slotField("VARIABLE").Op("=").Add(value("VALUE"))
	case "data_changevariableby":
		return jen.Block(
			jen.Id("delta").Op(":=").Float64().Call(number("VALUE")),
			block.slotField("VARIABLE").Op("=").Add(runtimeCall("Num", block.slotField("VARIABLE").Dot("Number").Call().Op("+").Id("delta"))),
		)
	case "data_addtolist":
		return block.slotField("LIST").Dot("Add").Call(value("ITEM"))
	case "data_showvariable", "data_hidevariable":
		_, id, err := field(block.blockData, "VARIABLE")
		if err != nil {
			block.fail("%v", err)
		}
		return block.slot(id, "VarMonitors").Dot("Visible").Op("=").Lit(block.Opcode == "data_showvariable")
	case "data_showlist", "data_hidelist":
		_, id, err := field(block.blockData, "LIST")
		if err != nil {
			block.fail("%v", err)
		}
		return block.slot(id, "ListMonitors").Dot("Visible").Op("=").Lit(block.Opcode == "data_showlist")
	case "data_deleteoflist":
		return block.slotField("LIST").Dot("Delete").Call(value("INDEX"))
	case "data_deletealloflist":
		return block.slotField("LIST").Op("=").Nil()
	case "data_insertatlist":
		return block.slotField("LIST").Dot("Insert").Call(value("INDEX"), value("ITEM"))
	case "data_replaceitemoflist":
		return block.slotField("LIST").Dot("Replace").Call(value("INDEX"), value("ITEM"))
	case "control_if":
		return jen.If(boolean("CONDITION")).Block(block.substack("SUBSTACK")...)
	case "control_if_else":
		return jen.If(boolean("CONDITION")).Block(block.substack("SUBSTACK")...).Else().Block(block.substack("SUBSTACK2")...)
	case "control_forever":
		return jen.For().Block(append(block.substack("SUBSTACK"), threadCall("Loop"))...)
	case "control_repeat":
		times := number("TIMES")
		first := block.substackID("SUBSTACK")
		body := block.stack(first)
		if block.err == nil {
			if optimized := block.numericRepeat(times, first, body); optimized != nil {
				return optimized
			}
		}
		return jen.For(
			jen.Id("remaining").Op(":=").Add(runtimeCall("Round", times)),
			jen.Id("remaining").Op(">").Lit(0),
			jen.Id("remaining").Op("--"),
		).Block(append(body, threadCall("Loop"))...)
	case "control_repeat_until", "control_while":
		condition := boolean("CONDITION")
		if block.Opcode == "control_repeat_until" {
			condition = jen.Op("!").Parens(condition)
		}
		return jen.For(condition).Block(append(block.substack("SUBSTACK"), threadCall("Loop"))...)
	case "control_wait_until":
		return jen.For(jen.Op("!").Parens(boolean("CONDITION"))).Block(threadCall("Yield"))
	case "control_for_each":
		body := []jen.Code{block.slotField("VARIABLE").Op("=").Add(runtimeCall("Num", jen.Id("counter")))}
		body = append(body, block.substack("SUBSTACK")...)
		return jen.For(
			jen.List(jen.Id("counter"), jen.Id("bound")).Op(":=").List(jen.Float64().Call(jen.Lit(1)), jen.Float64().Call(number("VALUE"))),
			jen.Id("counter").Op("<=").Id("bound"),
			jen.Id("counter").Op("++"),
		).Block(append(body, threadCall("Loop"))...)
	case "control_wait":
		return threadCall("Wait", number("DURATION"))
	case "control_stop":
		mode := block.field("STOP_OPTION")
		if mode == "this script" && block.procedure != nil {
			return jen.Return()
		}
		switch mode {
		case "all", "this script", "other scripts in sprite", "other scripts in stage":
			return threadCall("Stop", jen.Lit(mode))
		default:
			block.fail("unsupported stop option %q", mode)
			return jen.Empty()
		}
	case "control_create_clone_of":
		return threadCall("Clone", text("CLONE_OPTION"))
	case "control_delete_this_clone":
		return threadCall("DeleteClone")
	case "event_broadcast", "event_broadcastandwait":
		return threadCall("Broadcast", text("BROADCAST_INPUT"), jen.Lit(block.Opcode == "event_broadcastandwait"))
	case "motion_movesteps":
		return threadCall("Move", number("STEPS"))
	case "motion_turnright":
		return threadCall("Turn", number("DEGREES"))
	case "motion_turnleft":
		return threadCall("Turn", jen.Op("-").Parens(number("DEGREES")))
	case "motion_pointindirection":
		return threadCall("Point", number("DIRECTION"))
	case "motion_pointtowards":
		return threadCall("PointTowards", text("TOWARDS"))
	case "motion_goto":
		return threadCall("GoTo", text("TO"))
	case "motion_gotoxy":
		return threadCall("SetXY", number("X"), number("Y"))
	case "motion_glidesecstoxy":
		return threadCall("Glide", number("SECS"), number("X"), number("Y"))
	case "motion_glideto":
		return threadCall("GlideTo", number("SECS"), text("TO"))
	case "motion_changexby", "motion_changeyby", "motion_setx", "motion_sety":
		return block.positionCommand()
	case "motion_ifonedgebounce":
		return threadCall("Bounce")
	case "motion_setrotationstyle":
		style := block.field("STYLE")
		switch style {
		case "all around", "left-right", "don't rotate":
			return selfField("RotationStyle").Op("=").Lit(style)
		default:
			block.fail("unsupported rotation style %q", style)
			return jen.Empty()
		}
	case "looks_say", "looks_think":
		return threadCall("Say", text("MESSAGE"), jen.Lit(block.Opcode == "looks_think"))
	case "looks_sayforsecs", "looks_thinkforsecs":
		return threadCall("SayFor", text("MESSAGE"), number("SECS"), jen.Lit(block.Opcode == "looks_thinkforsecs"))
	case "looks_show", "looks_hide":
		return selfField("Visible").Op("=").Lit(block.Opcode == "looks_show")
	case "looks_switchcostumeto":
		return threadCall("SwitchCostume", value("COSTUME"))
	case "looks_nextcostume":
		return threadCall("NextCostume")
	case "looks_switchbackdropto", "looks_switchbackdroptoandwait":
		return threadCall("Backdrop", value("BACKDROP"), jen.Lit(block.Opcode == "looks_switchbackdroptoandwait"))
	case "looks_nextbackdrop":
		return threadCall("NextBackdrop")
	case "looks_changesizeby":
		return changeField("SetSize", "Size", number("CHANGE"))
	case "looks_setsizeto":
		return threadCall("SetSize", number("SIZE"))
	case "looks_gotofrontback":
		option := block.field("FRONT_BACK")
		if option != "front" && option != "back" {
			block.fail("unsupported layer option %q", option)
		}
		return threadCall("Layer", jen.Lit(option == "front"))
	case "looks_goforwardbackwardlayers":
		layers := number("NUM")
		switch option := block.field("FORWARD_BACKWARD"); option {
		case "backward":
			layers = jen.Op("-").Parens(layers)
		case "forward":
		default:
			block.fail("unsupported layer option %q", option)
		}
		bounded := jen.Qual("math", "Max").Call(jen.Lit(-1000000), jen.Qual("math", "Min").Call(jen.Lit(1000000), layers))
		return threadCall("ShiftLayer", jen.Int().Call(bounded))
	case "looks_changeeffectby", "looks_seteffectto":
		name := strings.ToLower(block.field("EFFECT"))
		switch name {
		case "color", "fisheye", "whirl", "pixelate", "mosaic", "brightness", "ghost":
		default:
			block.fail("unsupported graphic effect %q", name)
		}
		relative := block.Opcode == "looks_changeeffectby"
		key := "VALUE"
		if relative {
			key = "CHANGE"
		}
		return threadCall("Effect", jen.Lit(name), number(key), jen.Lit(relative))
	case "looks_cleargraphiceffects":
		return threadCall("ClearEffects")
	case "sound_play", "sound_playuntildone":
		return threadCall("Play", text("SOUND_MENU"), jen.Lit(block.Opcode == "sound_playuntildone"))
	case "sound_stopallsounds":
		return threadCall("StopSounds")
	case "sound_setvolumeto":
		return threadCall("SetVolume", number("VOLUME"))
	case "sound_changevolumeby":
		return changeField("SetVolume", "Volume", number("VOLUME"))
	case "sound_changeeffectby", "sound_seteffectto":
		name := strings.ToLower(block.field("EFFECT"))
		if name != "pitch" && name != "pan left/right" && name != "pan" {
			block.fail("unsupported sound effect %q", name)
		}
		return threadCall("SoundEffect", jen.Lit(name), number("VALUE"), jen.Lit(block.Opcode == "sound_changeeffectby"))
	case "sound_cleareffects":
		return threadCall("ClearSoundEffects")
	case "sensing_askandwait":
		return threadCall("Ask", text("QUESTION"))
	case "sensing_resettimer":
		return threadCall("ResetTimer")
	case "sensing_setdragmode":
		mode := block.field("DRAG_MODE")
		if mode != "draggable" && mode != "not draggable" {
			block.fail("unsupported drag mode %q", mode)
		}
		return selfField("Draggable").Op("=").Lit(mode == "draggable")
	default:
		if native, exists := block.build.natives[block.Opcode]; exists && !native.Reporter && !native.Boolean {
			return block.nativeCall(native)
		}
		block.fail("unsupported command opcode %q", block.Opcode)
		return jen.Empty()
	}
}

func changeField(method, name string, delta jen.Code) *jen.Statement {
	return jen.Block(
		jen.Id("delta").Op(":=").Float64().Call(delta),
		threadCall(method, selfField(name).Op("+").Id("delta")),
	)
}

func (block node) positionCommand() *jen.Statement {
	key := "X"
	changes := false
	switch block.Opcode {
	case "motion_changexby":
		key, changes = "DX", true
	case "motion_changeyby":
		key, changes = "DY", true
	case "motion_sety":
		key = "Y"
	}
	posX, posY := selfField("X"), selfField("Y")
	position := jen.Id("position")
	if key == "X" || key == "DX" {
		if changes {
			position = selfField("X").Op("+").Add(position)
		}
		posX = position
	} else {
		if changes {
			position = selfField("Y").Op("+").Add(position)
		}
		posY = position
	}
	return jen.Block(
		jen.Id("position").Op(":=").Float64().Call(block.input(key).number(block.build)),
		threadCall("SetXY", posX, posY),
	)
}
