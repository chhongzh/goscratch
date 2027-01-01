package pen

import "github.com/chhongzh/goscratch/codegen"

func init() {
	register := func(opcode, function string, inputs ...string) {
		codegen.Register(codegen.Native{
			Opcode: "pen_" + opcode, Import: "github.com/chhongzh/goscratch/runtime/pen",
			Func: function, Inputs: inputs,
		})
	}
	register("clear", "Clear")
	register("stamp", "Stamp")
	register("penDown", "Down")
	register("penUp", "Up")
	register("setPenColorToColor", "SetColor", "COLOR")
	register("setPenColorParamTo", "SetParam", "COLOR_PARAM", "VALUE")
	register("changePenColorParamBy", "ChangeParam", "COLOR_PARAM", "VALUE")
	register("setPenSizeTo", "SetSize", "SIZE")
	register("changePenSizeBy", "ChangeSize", "SIZE")
}
