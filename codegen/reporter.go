package codegen

import (
	"encoding/json"

	"github.com/dave/jennifer/jen"
)

var textMenu = map[string]string{
	"motion_goto_menu":             "TO",
	"motion_glideto_menu":          "TO",
	"motion_pointtowards_menu":     "TOWARDS",
	"looks_costume":                "COSTUME",
	"looks_backdrops":              "BACKDROP",
	"sound_sounds_menu":            "SOUND_MENU",
	"control_create_clone_of_menu": "CLONE_OPTION",
	"event_broadcast_menu":         "BROADCAST_OPTION",
	"sensing_touchingobjectmenu":   "TOUCHINGOBJECTMENU",
	"sensing_distancetomenu":       "DISTANCETOMENU",
	"sensing_keyoptions":           "KEY_OPTION",
	"sensing_of_object_menu":       "OBJECT",
	"pen_menu_colorParam":          "colorParam",
	"text":                         "TEXT",
	"colour_picker":                "COLOUR",
}

func (block node) reporter() expression {
	if block.Next != "" {
		block.fail("reporter has a next block")
		return literal("")
	}
	if fieldName, exists := textMenu[block.Opcode]; exists {
		return literal(block.field(fieldName))
	}
	inputNumber := func(key string) *jen.Statement {
		return block.input(key).number(block.build)
	}
	switch block.Opcode {
	case "procedures_call":
		return block.callProcedure(true)
	case "math_number", "math_integer", "math_positive_number", "math_whole_number", "math_angle":
		return block.scalarField("NUM")
	case "data_variable":
		return dynamic(block.slotField("VARIABLE"))
	case "data_listcontents":
		return textExpr(block.slotField("LIST").Dot("String").Call())
	case "data_itemoflist":
		return dynamic(block.slotField("LIST").Dot("Item").Call(block.input("INDEX").value()))
	case "data_itemnumoflist":
		return numberExpr(jen.Float64().Call(block.slotField("LIST").Dot("Index").Call(block.input("ITEM").value())), false)
	case "data_lengthoflist":
		return numberExpr(jen.Float64().Call(jen.Len(block.slotField("LIST"))), false)
	case "data_listcontainsitem":
		return boolExpr(block.slotField("LIST").Dot("Index").Call(block.input("ITEM").value()).Op("!=").Lit(0))
	case "argument_reporter_string_number", "argument_reporter_boolean":
		return block.parameter()
	case "operator_add":
		return block.arithmetic("+")
	case "operator_subtract":
		return block.arithmetic("-")
	case "operator_multiply":
		return block.arithmetic("*")
	case "operator_divide":
		return block.arithmetic("/")
	case "operator_mod":
		return numberExpr(runtimeCall("Mod", inputNumber("NUM1"), inputNumber("NUM2")), true)
	case "operator_random":
		return numberExpr(runtimeCall("Random", block.input("FROM").value(), block.input("TO").value()), true)
	case "operator_round":
		return numberExpr(runtimeCall("Round", inputNumber("NUM")), false)
	case "operator_mathop":
		return numberExpr(runtimeCall("Math", jen.Lit(block.field("OPERATOR")), inputNumber("NUM")), true)
	case "operator_gt":
		return block.comparison(">")
	case "operator_lt":
		return block.comparison("<")
	case "operator_equals":
		return block.comparison("==")
	case "operator_and":
		block.build.needsAnd = true
		return boolExpr(jen.Id("scratchAnd").Call(block.input("OPERAND1").boolean(), block.input("OPERAND2").boolean()))
	case "operator_or":
		block.build.needsOr = true
		return boolExpr(jen.Id("scratchOr").Call(block.input("OPERAND1").boolean(), block.input("OPERAND2").boolean()))
	case "operator_not":
		return boolExpr(jen.Op("!").Parens(block.input("OPERAND").boolean()))
	case "operator_join":
		return textExpr(jen.Parens(jen.Add(block.input("STRING1").text()).Op("+").Add(block.input("STRING2").text())))
	case "operator_letter_of":
		return textExpr(runtimeCall("Letter", inputNumber("LETTER"), block.input("STRING").text()))
	case "operator_length":
		return numberExpr(jen.Float64().Call(runtimeCall("Length", block.input("STRING").text())), false)
	case "operator_contains":
		return boolExpr(runtimeCall("Contains", block.input("STRING1").text(), block.input("STRING2").text()))
	case "motion_xposition":
		return numberExpr(selfField("X"), true)
	case "motion_yposition":
		return numberExpr(selfField("Y"), true)
	case "motion_direction":
		return numberExpr(selfField("Direction"), true)
	case "looks_size":
		return numberExpr(selfField("Size"), true)
	case "looks_costumenumbername":
		return block.costumeInfo(jen.Id("thread").Dot("Self"))
	case "looks_backdropnumbername":
		return block.costumeInfo(worldField("Stage"))
	case "sound_volume":
		return numberExpr(selfField("Volume"), true)
	case "sensing_answer":
		return textExpr(worldField("Answer"))
	case "sensing_username":
		return textExpr(worldField("Username"))
	case "sensing_mousex":
		return numberExpr(worldField("MouseX"), true)
	case "sensing_mousey":
		return numberExpr(worldField("MouseY"), true)
	case "sensing_mousedown":
		return boolExpr(worldField("MouseDown"))
	case "sensing_keypressed":
		return boolExpr(threadCall("Key", block.input("KEY_OPTION").text()))
	case "sensing_touchingobject":
		return boolExpr(threadCall("Touching", block.input("TOUCHINGOBJECTMENU").text()))
	case "sensing_touchingcolor":
		return boolExpr(threadCall("TouchingColor", block.input("COLOR").value()))
	case "sensing_coloristouchingcolor":
		return boolExpr(threadCall("ColorTouchingColor", block.input("COLOR").value(), block.input("COLOR2").value()))
	case "sensing_distanceto":
		return numberExpr(threadCall("Distance", block.input("DISTANCETOMENU").text()), true)
	case "sensing_timer":
		return numberExpr(threadCall("Timer"), false)
	case "sensing_current":
		return numberExpr(threadCall("Current", jen.Lit(block.field("CURRENTMENU"))), false)
	case "sensing_dayssince2000":
		return numberExpr(threadCall("DaysSince2000"), false)
	case "sensing_loudness":
		return numberExpr(threadCall("Loudness"), true)
	case "sensing_loud":
		return boolExpr(threadCall("Loudness").Op(">").Lit(10))
	case "sensing_of":
		return dynamic(threadCall("Property", jen.Lit(block.field("PROPERTY")), block.input("OBJECT").text()))
	default:
		if native, exists := block.build.natives[block.Opcode]; exists {
			if native.Boolean {
				return boolExpr(block.nativeCall(native))
			}
			if native.Reporter {
				return dynamic(block.nativeCall(native))
			}
		}
		block.fail("unsupported reporter opcode %q", block.Opcode)
		return literal("")
	}
}

func (block node) scalarField(key string) expression {
	var tuple []json.RawMessage
	if err := json.Unmarshal(block.Fields[key], &tuple); err != nil || len(tuple) < 1 || len(tuple) > 2 {
		block.fail("missing or invalid %s field", key)
		return literal("")
	}
	value, err := parseScalar(tuple[0])
	if err != nil {
		block.fail("invalid %s field: %v", key, err)
	}
	return literal(value)
}

func (block node) parameter() expression {
	name := block.field("VALUE")
	if block.procedure == nil {
		block.fail("argument reporter outside a procedure")
		return literal("")
	}
	index, exists := block.procedure.byName[name]
	if !exists {
		block.fail("unknown argument %q", name)
		return literal("")
	}
	boolean := block.Opcode == "argument_reporter_boolean"
	if block.procedure.args[index].boolean != boolean {
		block.fail("argument %q has the wrong reporter type", name)
	}
	result := jen.Id(argumentName(index))
	if boolean {
		return boolExpr(result)
	}
	return dynamic(result)
}

func (block node) costumeInfo(target *jen.Statement) expression {
	switch kind := block.field("NUMBER_NAME"); kind {
	case "number":
		return numberExpr(jen.Float64().Call(target.Dot("Costume").Op("+").Lit(1)), false)
	case "name":
		return textExpr(target.Dot("CostumeName").Call())
	default:
		block.fail("unsupported costume reporter option %q", kind)
		return literal("")
	}
}
