package register

import "github.com/chhongzh/goscratch/codegen"

func init() {
	const importPath = "github.com/chhongzh/goscratch/plugins/dialog"
	for _, block := range []codegen.Native{
		{
			Opcode: "dialog_info", Procedure: "dialog info %s title %s", Func: "Info",
			Inputs: []string{"message", "title"}, Description: "显示系统提示框，关闭后继续脚本。",
		},
		{
			Opcode: "dialog_error", Procedure: "dialog error %s title %s", Func: "Error",
			Inputs: []string{"message", "title"}, Description: "显示系统错误框，关闭后继续脚本。",
		},
		{
			Opcode: "dialog_confirm", Procedure: "dialog confirm %s title %s", Func: "Confirm",
			Inputs: []string{"message", "title"}, Boolean: true, Description: "选择“是”时返回真，否则返回假。",
		},
		{
			Opcode: "dialog_open_file", Procedure: "dialog open file", Func: "OpenFile",
			Reporter: true, Description: "选择要打开的文件并返回路径，不读取文件。取消时返回空字符串。",
		},
		{
			Opcode: "dialog_save_file", Procedure: "dialog save file", Func: "SaveFile",
			Reporter: true, Description: "选择要保存的路径，不写入文件。取消时返回空字符串。",
		},
		{
			Opcode: "dialog_choose_folder", Procedure: "dialog choose folder", Func: "ChooseFolder",
			Reporter: true, Description: "选择文件夹并返回路径。取消时返回空字符串。",
		},
	} {
		block.Plugin, block.Import = "dialog", importPath
		codegen.Register(block)
	}
}
