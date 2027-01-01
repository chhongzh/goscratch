# Scratch 原生编译约定

参考 [TurboWarp 编译器](https://github.com/TurboWarp/scratch-vm/tree/50dadddcb9e7ec6cba17ca3a9e1b94f374f522fc/src/compiler) 的脚本分析、值类型和 warp 循环设计。积木 ID 只在构建期使用。程序里保留角色初始数据、事件入口和资源，不带 SB3、积木解释器或 JS 引擎。

## 构建边界

根包为 `github.com/chhongzh/goscratch`，CLI、codegen、runtime 共用同一个模块。`codegen` 用 Jennifer 生成 `package main` 的 `project.go`，提供 `func newProject() *rt.Project`，其中 `rt` 是 `runtime` 包的导入别名。`codegen.Compile(source fs.FS, options Options) (*Output, error)` 返回 `Output{Source []byte; Assets map[string][]byte}`。`source` 的根包含 `project.json` 及资源。编译器不处理路径、ZIP、进程或工作目录。资源仅复制一次，键为安全文件名。输入只当数据，非信任内容不作为 Go 标识符、导入或源码。对未知可达积木、悬空引用、环、损坏文件明确报错。

`build`、`build-wasm`、`run` 在临时目录创建 `go.mod`，生成 `project.go`、`main.go` 和 `assets/`，然后以 `GOWORK=off` 执行 `go mod tidy` 和 `go build`。`--runtime` 指定本地模块根目录或其中的 runtime 包，仅用于临时模块的 `replace`。入口用 `//go:embed assets` 和 `fs.Sub`，将去掉前缀的 FS 传入 `runtime/player.Run`。`run` 执行临时程序，退出时清理。`-v` 将步骤写入 stderr。

构建参数 `--title` 经 `codegen.Options.Title` 写入 `Project.Title`，不改动舞台名称。两种 HTML 输出都会对标题做 HTML 转义。生成的 `main.go` 在启动时解析成品参数 `--debug` 并设置 `Project.Debug`，默认关闭。

`build-wasm` 固定为 `js/wasm`，按构建时的 `go env GOROOT` 复制 `wasm_exec.js` 和许可证，`index.html` 使用相对路径加载同目录的 `main.wasm`。`build --wasm` 保留离线 HTML 与裸模块；离线 HTML 在 `file:` 下启用 Oto 的兼容音频后端。

`goscratch.toml` 只从当前目录读取。`init` 和默认配置使用同一模板。发布版运行时跟随 CLI 版本，不允许通过 spec 另选版本。`--export-only` 在 `go mod tidy` 后导出项目。生成的入口用 Cobra 解析成品命令，运行阶段用 zap 记录 JSON。

`build-stub` 和构建共用 spec 的可信注册包。在构建机上通过临时 Go 程序运行 `init()`，读取注册的签名。`codegen.WriteStub` 合并生成一个角色；唯一的私有标记变量和参数 ID 在导入时保持不变。先收集每个角色的定义，再按标记和签名导出 stub。调用先查本角色，再查已导入的 stub，永不搜索其他普通角色。编译时跳过 stub 的 mock，直接调用已注册的 Go 函数。标记是绑定协议，不是安全凭据。

插件接收 `context.Context`、`*runtime.Thread` 和输入值，命令返回 `error`，报告块返回 `(runtime.Value, error)` 或 `(bool, error)`。每个线程有独立的子上下文，等待 I/O 使用 `Thread.Await`。在协程内捕获非控制流 panic 和插件错误，保留出错时的角色、积木帧和 Go 栈，再由调度器统一取消脚本、网络和声音。故障面板不再推进项目。

云连接由构建配置显式启用。生成器将舞台云变量、云列表名称绑定到固定槽。`coder/websocket` 只在后台处理 JSON 和网络，游戏线程在 `Tick` 边界应用更新、检查变化和发送快照。连接随运行周期取消。`StorageID` 是独立的离线文本槽。

## 脚本 ABI

自定义积木按原型的参数 ID、名称和占位符确定签名。旧工程中无用的空输入可被忽略。TurboWarp 的 `procedures_call.mutation.return` 为 1 时是圆形，2 时为布尔形。`procedures_return` 生成普通 Go 返回，未返回时默认空文本。过程中的“停止这个脚本”只返回当前过程，事件入口中的同名积木结束该脚本。

同一 tick 内最多推进 64 轮新派发的脚本和已完成的广播等待。已让帧的循环不会在本帧再次执行。调试器使用同一游戏线程上的 `World.Stats` 和 `World.ScriptState` 读取状态，不向作品暴露调试 API。`Project.Debug` 只控制初始展开状态。调试器打开且暂停时全部脚本冻结，单步推进一次 `Tick`。

`runtime` 根包只含逻辑和状态，不导入 Ebitengine。下列是生成器、运行时、播放器之间的接口（同名字段分组描述）。

* `Project{Targets []*Target}`，舞台在下标 0。`Target{Name string; IsStage, Visible, Draggable bool; X,Y,Direction,Size,Volume float64; RotationStyle string; Costume,Layer int; Costumes []Costume; Sounds []Sound; Vars []Value; Lists []List; Scripts []Script; Speech string; Thinking bool}`。初始值由生成器填入。`Costume{Name,File string; CenterX,CenterY,Resolution float64}`；`Sound{Name,File string; Rate,SampleCount int}`。Costume 下标从 0 起。`List` 为 `[]Value` 的命名类型。
* `Script{Event,Arg string; Run func(*Thread)}`。Event 为 `flag`, `key`, `click`, `broadcast`, `backdrop`, `clone`，Arg 是按键名、广播名或背景名。`Thread{World *World; Self *Target}`，`World{Stage *Target; Targets []*Target; Answer string; MouseX,MouseY float64; MouseDown bool; Keys map[string]bool; Question string; Asking bool}`。生成器将全局和局部变量、列表 ID 分别解析成 `thread.World.Stage.Vars[i]` 和 `thread.Self.Vars[i]` 等固定下标。过程用普通 Go 函数，参数按值传递。
* `NewContext(ctx, project)`、`world.GreenFlag()`、`world.Tick() bool`（返回是否仍有活动脚本）、`world.KeyDown(key string)`、`world.Click(target *Target)`、`world.Submit(answer string)`、`world.Close()`。逻辑频率由 `vm.tick-rate` 配置，默认每秒 30 tick；`vm.max-fps` 独立控制绘制。画面按 Layer 升序绘制，坐标原点在中心，Y 轴向上。
* Thread 方法无返回值，除非标明：`Yield()` 强制挂起一帧，`Loop()` 普通循环让出，warp 中低频检查预算；`EnterWarp()`、`LeaveWarp()` 成对调用；`Wait(seconds float64)`、`Ask(string)`、`Say(message string, think bool)`、`SayFor(message string, seconds float64, think bool)`、`Broadcast(name string, wait bool)`、`Stop(mode string)`、`Clone(name string)`、`DeleteClone()`、`Play(name string, wait bool)`、`StopSounds()`。`Stop` 的参数使用 SB3 原字段值。
* Thread 运动、外观、侦测：`Move(float64)`、`Turn(float64)`、`Point(float64)`、`PointTowards(string)`、`GoTo(string)`、`Glide(seconds,x,y float64)`、`GlideTo(seconds float64,name string)`、`Bounce()`、`SwitchCostume(Value)`、`NextCostume()`、`Backdrop(Value,bool)`、`NextBackdrop()`、`Layer(front bool)`、`ShiftLayer(int)`、`Touching(string) bool`、`Distance(string) float64`、`Key(string) bool`、`Timer() float64`、`ResetTimer()`。其余直接读写字段。运行时和生成器可增补方法，但须同步。
* 标量 `Value` 采用带类型的值，构造 `Num(float64) Value`、`Str(string) Value`、`Bool(bool) Value`。方法 `Number() float64`、`String() string`、`Bool() bool`。包函数 `Compare(Value,Value) int`、`Mod(float64,float64) float64`、`Round(float64) float64`、`Random(Value,Value) float64`、`Math(string,float64) float64`、`Letter(float64,string) string`、`Length(string) int`、`Contains(string,string) bool`。`List` 方法 `Add(Value)`、`Delete(Value)`、`Insert(index,item Value)`、`Replace(index,item Value)`、`Item(Value) Value`、`Index(Value) int`（1 起，不存在为 0）、`String() string`，长度用 `len`。

## 快速路径与退回条件

`World` 按目标和事件派发脚本。启动和重启时统一派发 `flag` 事件，脚本数量不限。脚本是可挂起的普通 Go 函数，`iter.Pull` 保留调用栈，直到等待、让帧或被取消。`World` 只在脚本交还控制权后清理、重启或退出，避免重入当前协程。暂停时游戏帧计数冻结，控制角色用单独的时钟。

桌面播放器使用 Ebitengine 的 `SingleThread` 模式。`iter.Pull` 要求 `next` 和 `stop` 的 OS 线程锁状态与创建时一致。默认多线程模式在游戏协程里执行 `Update`，窗口关闭后却在锁定的主线程上执行 `World.Close`，此时取消仍在等待回答或计时的脚本会导致 Go 运行时崩溃。

`codegen/numeric_loop.go` 只优化 warp 中仅有变量赋值、数值加减乘除的定次循环。每批把变量槽载入 `float64` 局部量，结束时写回，然后检查原来的时间预算。批内没有事件、挂起、原生扩展或可观察的副作用。四则运算传播 NaN，若任一待写回值为 NaN，整批从未写回的旧槽位重跑普通转换路径，保留 Scratch 对 NaN 的强制转换。无法保证这些条件的循环始终走常规路径。

## 验收

用仓库的 greeting 验证真实问答、SVG、无外部资源启动。另用合成 SB3 覆盖并发、warp 自定义过程、作用域、非法输入、原生扩展。对同样输入和结果的计算脚本分别计时，隔离编译和进程启动，报告具体基准，不能将某个循环的成绩当成所有作品的速度。
