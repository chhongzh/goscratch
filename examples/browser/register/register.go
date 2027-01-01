package register

import "github.com/chhongzh/goscratch/codegen"

func init() {
	codegen.Register(codegen.Native{
		Plugin:      "browser",
		Opcode:      "browser_open",
		Procedure:   "browser open %s",
		Description: "在系统默认浏览器中打开 HTTP(S) 地址。仅在编译后的桌面程序中生效。",
		Inputs:      []string{"url"},
		Import:      "github.com/chhongzh/goscratch/examples/browser",
		Func:        "OpenURL",
	})
}
