# goscratch

把 Scratch 3 的积木图编译为 Go 函数，再用 Go 工具链构建单文件程序。构建期读取 `project.json`，运行时只有编译过的脚本、初始数据和 `go:embed` 资源。无需安装 Scratch、Node 或 JS 插件。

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
goscratch run testcases/greeting.sb3 --runtime ./runtime
```

`build` 和 `build-wasm` 默认成功时静默。使用 `-v` 或 `--verbose` 向标准错误打印构建步骤。`run` 直接转发作品的输入输出；无窗口模式逐行读取回答，台词写到标准输出。

```bash
goscratch run testcases/greeting.sb3 --runtime . --headless --single-entry
```

`run` 与 `build` 共用构建流程。`run` 只执行本机程序，返回后清理。输入也可以是以 `project.json` 为根的解包目录。`build` 默认生成与作品同名的程序（Windows 自动加入 `.exe`，`--wasm` 默认为 `.html`）。可用 `-o` 改名，输出目标必须不存在。

```bash
goscratch help build
```

```bash
goscratch build testcases/greeting.sb3 --runtime . --goos windows --goarch amd64 -o greeting.exe
```

```bash
goscratch build testcases/greeting.sb3 --runtime . --headless --goos linux --goarch arm64 -o greeting-linux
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

## 调试器

图形产物按 F12 打开或收起调试器。浏览器占用 F12 时可用 F2。`run`、`build` 和 `build-wasm` 的 `--debug` 让程序默认打开面板；已编译的程序也接受 `--debug` 和 `--debug=false`，不必重新编译。`--no-controls` 不移除调试器，`--headless` 不包含调试器。

```bash
goscratch run testcases/greeting.sb3 --runtime . --debug
```

```bash
goscratch build testcases/greeting.sb3 --runtime . -o greeting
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

图形版和 WASM 内嵌 Go Regular、Go Bold 和 [Noto Sans SC Regular](https://github.com/notofonts/noto-cjk/tree/main/Sans/SubsetOTF/SC)，用于界面、监视器、SVG 文字与中文符号回退。不读取系统字体。Noto 字体按 [SIL OFL 1.1](runtime/player/fonts/OFL.txt) 分发。`--headless` 不链接字体资源。

## 让作品自己控制播放

`--single-entry` 要求整个作品恰有一个“当绿旗被点击”脚本，编译为 `entrypoint`，由启动流程直接调度。其他按键、点击、广播等事件仍然有效。不指定时，绿旗可同时启动多段脚本。

`--no-controls` 移除内置工具条及其快捷键，保留舞台、问答和自动绿旗。默认播放条用 F5 重新开始、F6 暂停或继续、F7 停止，也可用 Tab 和 Enter 操作。`--headless` 才是彻底不链接图形播放器。

仓库里的 [controls.sprite3](testcases/controls.sprite3) 仍沿用下文的旧名称。新调用 `codegen.WriteStub` 生成的角色名为 `goscratch Controls`，积木及变量前缀为 `goscratch`。两版共用内部标识和存档位置，已有作品无需重新导入。

在 Scratch 的角色菜单上传这个 `.sprite3`，选中导入的 `Scratch Go Controls` 角色。在该角色的“自制积木”里，给按键或点击脚本接上 `scratch-go pause`、`scratch-go resume`、`scratch-go start`、`scratch-go stop` 或 `scratch-go exit`。默认造型透明，做屏幕按钮时换成自己的造型。不要把 `start` 接到绿旗下，否则会反复重启。

这些定义在编辑器里是空的。保存 SB3 后，用本工具构建才会调用 Go。暂停冻结普通脚本，控制角色仍可处理恢复操作。停止取消脚本，控制角色仍可用按键或点击重新开始。退出会结束播放器。无窗口模式在脚本运行完或停止时退出，没有 GUI 输入事件。

角色可以改名；保留私有变量 `scratch-go controller ID`、它的值和空积木定义。复制这组积木到普通角色、重复导入控制角色或改写保留定义会触发编译错误。克隆不能执行特权控制。标记用于区分调用角色，不能证明 SB3 来源可信。

### 宿主能力

控制角色还有两项私有变量，`scratch-go status` 保存最近一次宿主操作的状态，`scratch-go result` 保存返回文本。平台查询和读档后，先把结果复制到自己的变量，再发起其他宿主操作。

| 自制积木 | 作用 |
| --- | --- |
| `scratch-go platform` | 返回 `windows/amd64`、`darwin/arm64`、`js/wasm` 等平台标识 |
| `scratch-go title %s` | 设置桌面窗口标题，不超过 512 字节，不能含控制字符 |
| `scratch-go window %s %s` | 设置桌面窗口宽高，范围 160×120 至 4096×4096，舞台坐标不变 |
| `scratch-go fullscreen %b` | 布尔值切换桌面全屏 |
| `scratch-go save %s`、`scratch-go load` | 写入或读取一个最多 64 KiB 的 UTF-8 文本存档 |

构建者用 `--storage my-game` 启用存档。ID 使用小写英文字母、数字、下划线和短横线，首字符为字母或数字，最长 48 个字符。不同作品不要复用 ID。同一 ID 对应桌面用户配置目录 `scratch-go/save-<id>.txt` 或网页同源 `localStorage` 的 `scratch-go:save:<id>`。作品不能选择存档路径。浏览器隐私设置和本地文件策略可能阻止存储。

状态为 `ok`、`disabled`（未启用存档）、`missing`（还没有存档）、`unsupported`（当前后端没有该窗口能力）、`invalid`（窗口参数不合法）或 `error`（存档操作失败）。

## 原生包和编译 API

`codegen.Compile(source fs.FS, options codegen.Options)` 不打开路径，不运行 Go 工具链。传入 `*zip.Reader`、`os.Root.FS()`、`embed.FS` 或其他以 `project.json` 为根的文件系统即可。返回值 `Source` 是 Go 源码，`Assets` 是资源名到字节的映射。库调用要显示工具条时设置 `Controls: true`。

构建者选定的 Go 包在 `init` 中注册积木，CLI 主程序通过匿名导入启用。参见 [画笔注册](codegen/pen/register.go) 和 [画笔实现](runtime/pen/pen.go)。`Inputs` 的顺序决定参数顺序，首个参数始终是 `*runtime.Thread`。运算积木设置 `Reporter: true` 并返回 `runtime.Value`，命令积木忽略返回值。生成器直接调用导出的函数，不在运行时查注册表。外部实现包必须可由 Go 解析。SB3 无法指定导入、安装插件或执行 JS。

已覆盖常用事件、控制流、自定义积木与 warp、克隆、变量和列表、运动、造型、问答、运算、声音与画笔，并非所有 Scratch 和 TurboWarp 积木。图形模式支持变量与列表监视器的显示和隐藏、列表滚动，以及变量的普通、大字和滑块模式。滑块支持拖动、方向键和 Home/End。离线用户名默认为空，不读取系统账户。暂不提供浏览器插件、云变量联网、摄像头、麦克风采集或硬件后端。

桌面与 WASM 共用 Ebitengine 着色器，按角色或克隆分别应用颜色、亮度和虚像。SVG 使用 oksvg，支持将 `text`、`tspan` 转成字形轮廓，保留常用的变换、描边和渐变。内嵌的 base64 PNG 和 JPEG 作为底图绘制，不加载外部 URL。任意位图与矢量交错叠放、完整 CSS 排版和部分 Scratch 特效仍未支持。声音支持 MP3、单或双声道 8/16 位 PCM WAV，以及单声道 4 位 IMA ADPCM WAV。具体接口见 [编译与调度约定](ARCHITECTURE.md)。

## 性能复现

```bash
node bench/compare.mjs
```

基准用生成的 warp 自定义积木和 Node.js 的等价循环求倒数平方和。每轮都校验输出，排除编译和进程启动时间。Go 一侧包含脚本调度。JS 分别用对象字段（`nodeSlotsNs`）和局部数值（`nodeLocalsNs`）。脚本只用于测量，发布程序不包含 JS。它不测绘制、声音、用户输入或整套 TurboWarp VM。
