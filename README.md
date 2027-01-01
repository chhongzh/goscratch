# goscratch

把 TurboWarp / Scratch 3 的积木图编译为 Go 函数，再用 Go 工具链构建单文件程序。运行时只有编译过的脚本、初始数据和 `go:embed` 资源，没有积木解释器。支持 TurboWarp 自定义报告块，不加载 JS 插件。

## 项目工作流

在作品目录执行 `goscratch init game.sb3` 创建 [goscratch.toml](goscratch.example.toml)。只读当前工作目录的配置，所有相对路径也从这里算起。已有配置不会被覆盖。`input` 可以留空，每次传入 SB3 或解包目录；命令行输入优先。`goscratch game.sb3` 是 `goscratch build game.sb3` 的简写。

```bash
goscratch build-stub
```

```bash
goscratch run
```

```bash
goscratch build -v
```

```bash
goscratch build --export-only -o game-go
```

`--export-only` 只导出整理过依赖的 Go 项目，不链接可执行文件。默认目录是 `<作品名>-go`，可用 `build.export-dir` 或 `-o` 修改。导出后可进入目录执行 `go build .`。使用本地替换时仍要保留对应的模块目录。

### 编译配置

`init` 输出完整示例。配置文件是可信的构建输入，其中的本机插件和工具链可以执行原生代码。只在可信目录中构建，单独的 SB3 无权选择插件、SDK 或文件路径。

```toml
input = "game.sb3"
title = "我的游戏"
no-control-ui = true
storage = "my-game"

[vm]
tick-rate = 60
max-fps = 0

[build]
format = "native"
output = "game"
stub = "goscratch.sprite3"

[go]
ldflags = "-s -w"
```

- `vm.tick-rate` 默认为每秒 30 个逻辑帧，可设为 1 到 1000。等待、计时器和滑行按该频率换算。`vm.max-fps` 默认 0，跟随显示器同步；-1 取消同步且不限帧；正数限制绘制帧率，例如 144。实际速度受设备与浏览器限制。
- `build.format` 支持 `native`、`site`、`html`、`wasm`。`go.sdk` 指向包含 `bin/go` 的 SDK 根目录，留空才使用 PATH 上的 Go。`go.version` 设置生成的 go.mod 语言版本，与引擎版本无关。
- `go.goos`、`go.goarch` 指定目标平台；`go.flags`、`go.tidy-flags`、`go.ldflags` 和 `[go.env]` 配置编译参数和环境。默认 `-s -w` 去掉调试符号，设为空字符串可保留。Windows 默认链接图形子系统。
- 发布版 CLI 自动使用自身的 goscratch 模块版本，spec 不能指定引擎版本。开发本仓库时将 `build.runtime` 设为本地仓库根目录，避免从 Go 模块代理加载旧版 API。本地 Git 提交可通过成品 `info` 查询。

## 安装和运行

Go 1.27.1 或更高版本。仓库根目录就是 CLI 入口，可直接安装：

```bash
go install .
```

也可通过 Go 模块安装：

```bash
go install github.com/chhongzh/goscratch@latest
```

安装后可直接运行 `goscratch run game.sb3`。以下示例在仓库根目录使用 `--runtime ./runtime` 或 `--runtime .` 指向本地开发版本；也可将 `goscratch` 替换为 `go run .`，无需预先安装。

```bash
goscratch run testcases/greeting.sb3 --runtime ./runtime --title "问候"
```

`build` 和 `build-wasm` 默认成功时静默。使用 `-v` 或 `--verbose` 向标准错误打印构建步骤。

`build` 和 `run` 用 `--title` 设置初始窗口标题，不改变舞台名或输出文件名。未指定时使用自定义舞台名，舞台名为空或为 `Stage` 时显示 `Scratch`。控制角色仍可在运行中修改桌面窗口标题。`build-wasm` 和 `build --wasm` 生成的 HTML 用同一参数设置网页标题，默认为 `Scratch project`。

`run` 与 `build` 共用构建流程。`run` 只执行本机程序，返回后清理。输入也可以是以 `project.json` 为根的解包目录。`build` 默认生成与作品同名的程序（Windows 自动加入 `.exe`，`--wasm` 默认为 `.html`）。可用 `-o` 改名，输出目标必须不存在。

```bash
goscratch help build
```

```bash
goscratch build testcases/greeting.sb3 --runtime . --goos windows --goarch amd64 -o greeting.exe
```

```bash
goscratch build testcases/greeting.sb3 --runtime . --goos linux --goarch arm64 -o greeting-linux
```

运行时由 Go 管理。每次构建创建临时 `go.mod`、生成程序和素材，随后执行 `go mod tidy`、`go build`。发布版 CLI 使用对应版本的模块；无版本的开发构建由 Go 查找最新版本。`--runtime` 只在临时模块内使用 `replace`，不复制运行时源码，也不改仓库的 `go.mod`。首次构建可能需要联网下载模块。**最终程序无需仓库、SB3 或单独的素材目录。**

## 透传 Go 参数

`build` 和 `run` 继承 `GOOS`、`GOARCH`、`GOFLAGS`、`CGO_ENABLED` 等环境变量。显式的 `--goos`、`--goarch` 优先。`run` 只执行与本机平台匹配的程序。使用环境变量交叉编译前，先在本机构建 CLI，避免 `go run` 把 CLI 自身也编译成目标平台的程序。

```bash
go build -o goscratch .
```

```bash
GOOS=windows GOARCH=amd64 ./goscratch build testcases/greeting.sb3 --runtime . -o hello.exe -- -ldflags '-s -w'
```

`--` 后面的构建参数交给 `go build`，例如 `-tags`、`-race`、`-v`、`-gcflags`。输出路径 `-o` 放在 `--` 前。`build-wasm` 和 `build --wasm` 固定为 `js/wasm`。`build` 后面使用 `-- go 命令` 可在执行完 `go mod tidy` 的临时模块中运行其他 Go 命令，此时不会额外构建作品。

```bash
goscratch build testcases/greeting.sb3 --runtime . -- go vet ./...
```

## 成品信息与调试器

成品使用 Cobra。`info` 显示构建时间、实际 Go SDK、平台、goscratch 版本或提交，以及可获取的项目 Git 提交。`--version` 简要显示运行时版本。构建时间在链接时以 UTC 写入，可用 `SOURCE_DATE_EPOCH` 固定；手动编译导出的源码未注入时间时显示 `unknown`。

```bash
./game info --json
```

正常启动向 stderr 输出 zap JSON，包括 `powered by goscratch`、`player.start`、`player.ready`，以及正常退出时的 `player.exit`。查看帮助和构建信息不会运行作品。

`--debug` 只传给编译出的可执行文件，启动时自动展开调试器。普通启动时面板关闭，随时按 F12 打开或收起。用 `run` 预览时也可以按 F12，浏览器占用 F12 时可用 F2。`--no-controls` 不影响调试器。

```bash
goscratch build testcases/greeting.sb3 --runtime . --title "问候" -o greeting
```

```bash
./greeting --debug
```

- FPS 和 TPS 是 Ebitengine 实际绘制和更新速率。Frame 是游戏逻辑帧，暂停后面板仍刷新，Step 每次只推进一个逻辑帧。Restart 重新触发绿旗。
- 选择舞台、角色或克隆后，Sprites 显示造型、位置、大小和图层，可切换角色显隐。Variables、Lists 和 Scripts 查看变量、列表内容及事件脚本状态。修改显隐仅影响当前实例，运行中的脚本可能立即改回。
- 用鼠标滚轮浏览，或用 Tab、Shift+Tab 移动焦点，再用方向键、翻页键、Home、End 和回车操作。Esc 返回列表或关闭面板。停靠时点击舞台可把输入交还给作品。

## WebAssembly

### 静态站点目录

```bash
goscratch build-wasm testcases/greeting.sb3 --runtime ./runtime -v -o dist/greeting
```

默认输出到 `<作品名>-web/`，`-o` 指定新目录。把整个目录部署到静态站点的根目录或子路径，用 HTTP/HTTPS 访问。服务端无需安装 Go 或 Node.js。

```text
dist/greeting/
  index.html    启动页
  main.wasm     程序和内嵌素材
  wasm_exec.js  构建工具链配套的加载器
  LICENSE       Go 许可证
```

建议服务器将 `.wasm` 作为 `application/wasm` 返回以启用流式编译。其他类型会自动回退到下载后编译。要直接双击打开，请改用单文件模式。

### 单文件和裸模块

```bash
goscratch build testcases/greeting.sb3 --runtime . --wasm -o greeting.html
```

HTML 包含 WebAssembly 程序、素材和同版本 Go 的 `wasm_exec.js`，可离线打开。浏览器只通过这段启动代码装载 Go，不执行作品中的 JS 插件。需要自己集成播放器时，输出裸模块并在宿主网页提供匹配 Go 工具链的启动代码。

```bash
goscratch build testcases/greeting.sb3 --runtime . --wasm -o greeting.wasm
```

桌面版和 WASM 内嵌 Go Regular、Go Bold 和 [Noto Sans SC Regular](https://github.com/notofonts/noto-cjk/tree/main/Sans/SubsetOTF/SC)，用于界面、监视器、SVG 文字与中文符号回退。不读取系统字体。Noto 字体按 [SIL OFL 1.1](runtime/player/fonts/OFL.txt) 分发。

## 让作品自己控制播放

启动和重新点击绿旗时，播放器会触发舞台和所有角色上的每一段“当绿旗被点击”脚本。没有绿旗脚本的作品也可以用按键或点击事件启动。

`no-control-ui = true` 自动启动，移除内置播放条及其快捷键，同时隐藏调试器的暂停、单步、重启操作。作品仍可实现自己的播放控制。默认播放条用 F5 重新开始、F6 暂停或继续、F7 停止，也可用 Tab 和 Enter 操作。

`goscratch build-stub` 将内置能力与配置的插件合并为一个 `goscratch.sprite3`。仓库中的[旧版内置角色](testcases/goscratch.sprite3)仍可导入；要使用新版积木名，请重新生成。在 TurboWarp 导入一次，保留这个角色，把定义旁边的调用块拖到其他角色即可。展开定义上的注释可查看用途和参数。相同内容可以重复生成；已有不同内容的输出请先移走或用 `-o` 另选路径。

`goscratch pause`、`goscratch resume`、`goscratch start`、`goscratch stop` 和 `goscratch exit` 可接到按键或点击事件。不要把 `start` 接到绿旗下，否则会反复重启。内置控制角色的克隆不能执行宿主操作。

编辑器里的定义体是 mock，可自行修改。比如布尔报告块 `goscratch is compiled` 的默认 mock 返回假，编译后直接返回真。旧项目里的 `goscratch GetIsCompiled` 仍可编译。圆形和六边形报告块使用 TurboWarp 扩展，不要求原版 Scratch 编辑器兼容。

角色可以改名。保留标记变量及其值、积木签名和参数 ID。只有带标记的 stub 能跨角色调用。本角色的同名定义优先，其他普通自制积木仍然局限于本角色。旧版控制角色仍可识别。标记只用于绑定，不能证明 SB3 来源可信。

### 宿主能力

`goscratch status` 保存最近一次宿主操作的状态，`goscratch result` 保存返回文本。平台查询和读档也可直接用圆形报告块。

| 自制积木 | 作用 |
| --- | --- |
| `goscratch platform` | 返回 `windows/amd64`、`darwin/arm64`、`js/wasm` 等平台标识 |
| `goscratch title %s` | 设置桌面窗口标题，不超过 512 字节，不能含控制字符 |
| `goscratch window %s %s` | 设置桌面窗口宽高，范围 160×120 至 4096×4096，舞台坐标不变 |
| `goscratch fullscreen %b` | 布尔值切换桌面全屏 |
| `goscratch save %s`、`goscratch load` | 写入或读取一个最多 64 KiB 的 UTF-8 文本存档 |

存档默认关闭。构建时加 `--storage my-game`，控制角色就能用 `save` 覆盖这个 ID 对应的一份文本，下次启动时用 `load` 把它读到 `result`。例如，可以把最高分转成文本保存。播放器不会自动保存变量或游戏进度；没用到这两个积木就不需要这个参数。

ID 使用小写英文字母、数字、下划线和短横线，首字符为字母或数字，最长 48 个字符。不同作品不要复用 ID。同一 ID 对应桌面用户配置目录下的 `goscratch/save-<id>.txt` 或网页同源 `localStorage` 的 `goscratch:save:<id>`。旧命名空间的存档不会自动迁移。作品不能选择存档路径。浏览器隐私设置和本地文件策略可能阻止存储。

状态为 `ok`、`disabled`（未启用存档）、`missing`（还没有存档）、`unsupported`（当前后端没有该窗口能力）、`invalid`（窗口参数不合法）或 `error`（存档操作失败）。

## 云变量和云列表

默认不联网。要在多台设备间同步，请指定你管理的 WebSocket 服务。下面是客户端配置，goscratch 不附带托管服务，也不使用 Scratch 账户。

```toml
[cloud]
url = "wss://example.org/cloud"
project = "game-1"
user = "guest"
```

只同步舞台变量和列表。SB3 数据的第三项为 `true` 表示云数据；列表还可用 `☁ ` 开头的名字标记。名字必须唯一。地址、项目 ID 和公开用户名会编译进成品，不要放密码或令牌。`storage` 是单机文本存档，与云数据无关。

连接使用 `coder/websocket`，以换行分隔 JSON 文本。客户端先发送 `handshake`，服务器可用 `set` 下发初始值和后续变化。变量值是字符串，列表值是字符串数组，列表是 goscratch 扩展，需要服务端配合。每条消息最多 64 KiB，列表最多 4096 项。

```jsonl
{"method":"handshake","project_id":"game-1","user":"guest"}
{"method":"set","project_id":"game-1","name":"☁ score","value":"42"}
{"method":"set","project_id":"game-1","name":"☁ history","value":["20","42"]}
```

网络线程只收发消息，舞台在逻辑帧边界读写。断线后自动重连，停止和关闭时取消连接。这是当前值同步，不提供离线事务、身份验证或冲突合并。

## 原生包和编译 API

### 启用原生插件

仓库的 `plugins/` 目录提供两个可选模块，默认不启用。使用当前检出的源码编译 CLI（在仓库根目录执行 `go install .`），然后把所需的 `[[plugins]]` 段复制到**作品目录**的 `goscratch.toml`。以下路径假设 `goscratch.toml` 放在仓库根目录；如果作品在别处，把 `build.runtime` 和 `replace` 改为指向本地检出的相对路径或绝对路径。已有 `[build]` 段时，只加一行 `runtime`，不要重复声明表。

```toml
[build]
runtime = "."
```

#### 浏览器

[浏览器插件](plugins/browser/browser.go)用 `github.com/pkg/browser` 在系统默认浏览器打开 HTTP(S) 地址。只对可信作品启用，调用时不会弹出确认框。旧配置中的 `examples/browser`（包括模块、包和本地路径）改为 `plugins/browser`；积木名保持 `browser open %s`。

```toml
[[plugins]]
module = "github.com/chhongzh/goscratch/plugins/browser"
package = "github.com/chhongzh/goscratch/plugins/browser/register"
replace = "./plugins/browser"
```

#### 对话框

[对话框插件](plugins/dialog/dialog_native.go)用 `github.com/sqweek/dialog` 显示系统对话框。

```toml
[[plugins]]
module = "github.com/chhongzh/goscratch/plugins/dialog"
package = "github.com/chhongzh/goscratch/plugins/dialog/register"
replace = "./plugins/dialog"
```

| 积木 | 行为 |
| --- | --- |
| `dialog info %s title %s` | 显示提示框，第一个参数是正文，第二个参数是标题。 |
| `dialog error %s title %s` | 显示错误框，参数同提示框。 |
| `dialog confirm %s title %s` | 用户选“是”时返回真，否则返回假。 |
| `dialog open file` | 返回选中的文件路径，不读取文件。 |
| `dialog save file` | 返回选中的保存路径，不写入文件。 |
| `dialog choose folder` | 返回选中的文件夹路径。 |

文件和文件夹选择取消时返回空字符串。对话框关闭前会暂停游戏更新。Windows 不需要 CGO；macOS 和 Linux 需要 CGO，Linux 还需要 GTK 3、X11 开发库和 `pkg-config`。对话框和浏览器积木在 WASM 中不可用，调用时会报原生插件错误。

#### 生成积木

在作品目录运行：

```bash
goscratch build-stub
```

把生成的 `goscratch.sprite3` 导入 TurboWarp 并保留该角色，再从中复制所需的调用块。编辑器里的积木只是占位，打开浏览器和对话框要在编译后的桌面程序里测试。保存 SB3 后，在同一目录运行：

```bash
goscratch run /path/to/project.sb3
```

也可在单个插件目录使用自带的配置：[浏览器](plugins/browser/goscratch.toml)、[对话框](plugins/dialog/goscratch.toml)。

### 编写插件

在配置里加入可信模块。`package` 是包含注册函数的 Go 包，默认等于 `module`。本地插件用 `replace` 指向包含 go.mod 的目录；远程插件用 `version = "v1.0.0"` 固定插件版本。

```toml
[[plugins]]
module = "example.org/points"
package = "example.org/points/register"
replace = "./points"
```

`points/register/register.go` 在构建机运行：

```go
package register

import "github.com/chhongzh/goscratch/codegen"

func init() {
    codegen.Register(codegen.Native{
        Plugin: "points", Opcode: "points_positive", Procedure: "points positive %s",
        Description: "分数大于零时返回真。",
        Inputs: []string{"score"}, Import: "example.org/points", Func: "Positive", Boolean: true,
    })
}
```

`points/points.go` 按目标平台编译：

```go
package points

import (
    "context"
    rt "github.com/chhongzh/goscratch/runtime"
)

func Positive(ctx context.Context, thread *rt.Thread, score rt.Value) (bool, error) {
    return !thread.World.Stopped && score.Number() > 0, ctx.Err()
}
```

插件函数前两个参数是 `context.Context` 和 `*runtime.Thread`，其余参数按 `Inputs` 顺序传入 `runtime.Value`。命令返回 `error`，`Reporter: true` 返回 `(runtime.Value, error)`，`Boolean: true` 返回 `(bool, error)`。`Procedure` 以插件名加空格开头，`%s`、`%n`、`%b` 占位符与参数一一对应。`Description` 会写入定义块的注释。注册和实现分包可避免把编译器链接进成品。也可在同目录的 Go 工具文件中加入 `//go:generate goscratch build-stub`。

`thread.World` 和 `thread.Self` 分别是运行世界和实际调用角色。插件默认在游戏线程执行。阻塞 I/O 要通过 `thread.Await(func(ctx context.Context) error { ... })` 让出游戏线程，并将 `ctx` 传给实际 I/O。工作函数只处理独立数据，不在后台读写世界、角色或 Ebitengine。脚本取消、重启或关闭会取消上下文；忽略取消信号的 Go 代码无法被强制中断。

非取消的插件错误和脚本 panic 会停止所有脚本。错误面板列出角色、事件、自定义积木、出错操作、积木 ID 和 Go 栈；用滚轮或方向键滚动，Esc 退出。完整记录也写入 `player.stopped` JSON 日志。普通的“停止这个脚本”不会触发错误面板。

`codegen.CompileContext(ctx, source, options)` 接受以 `project.json` 为根的 `fs.FS`，不运行 Go 工具链。`Options.Natives` 传入插件签名。`Output.Source` 是 Go 源码，`Assets` 是素材表。两份生成的 Go 文件均带有 `DO NOT EDIT`、生成器版本、SDK 和 UTC 时间。`runtime.NewContext` 和 `player.RunContext` 接受父上下文。无上下文参数的旧入口仍可用。参见[画笔注册](codegen/pen/register.go)和[实现](runtime/pen/pen.go)。

已覆盖常用事件、控制流、自定义积木与 warp、克隆、变量和列表、运动、造型、问答、运算、声音与画笔，并非所有 Scratch 和 TurboWarp 积木。图形模式支持变量与列表监视器的显示和隐藏、列表滚动，以及变量的普通、大字和滑块模式。滑块支持拖动、方向键和 Home/End。离线用户名默认为空，不读取系统账户。暂不提供摄像头、麦克风采集或硬件后端。

桌面与 WASM 共用 Ebitengine 着色器，按角色或克隆分别应用颜色、亮度和虚像。SVG 使用 oksvg，支持将 `text`、`tspan` 转成字形轮廓，保留常用的变换、描边和渐变。内嵌的 base64 PNG 和 JPEG 作为底图绘制，不加载外部 URL。任意位图与矢量交错叠放、完整 CSS 排版和部分 Scratch 特效仍未支持。声音支持 MP3、单或双声道 8/16 位 PCM WAV，以及单声道 4 位 IMA ADPCM WAV。具体接口见 [编译与调度约定](ARCHITECTURE.md)。

## 性能复现

```bash
node bench/compare.mjs
```

基准用生成的 warp 自定义积木和 Node.js 的等价循环求倒数平方和。每轮都校验输出，排除编译和进程启动时间。Go 一侧包含脚本调度。JS 分别用对象字段（`nodeSlotsNs`）和局部数值（`nodeLocalsNs`）。脚本只用于测量，发布程序不包含 JS。它不测绘制、声音、用户输入或整套 TurboWarp VM。
