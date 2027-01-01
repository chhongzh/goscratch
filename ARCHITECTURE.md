# Scratch 原生编译约定

参考 [TurboWarp 编译器](https://github.com/TurboWarp/scratch-vm/tree/50dadddcb9e7ec6cba17ca3a9e1b94f374f522fc/src/compiler) 的脚本分析、值类型和 warp 循环设计。积木 ID 只在构建期使用。程序里保留角色初始数据、事件入口和资源，不带 SB3、积木解释器或 JS 引擎。

## 构建边界

根包为 `github.com/chhongzh/goscratch`，CLI、codegen、runtime 共用同一个模块。`codegen` 用 Jennifer 生成 `package main` 的 `project.go`，提供 `func newProject() *rt.Project`，其中 `rt` 是 `runtime` 包的导入别名。`codegen.Compile(source fs.FS, options Options) (*Output, error)` 返回 `Output{Source []byte; Assets map[string][]byte}`。`source` 的根包含 `project.json` 及资源。编译器不处理路径、ZIP、进程或工作目录。资源仅复制一次，键为安全文件名。输入只当数据，非信任内容不作为 Go 标识符、导入或源码。对未知可达积木、悬空引用、环、损坏文件明确报错。

`build`、`build-wasm`、`run` 在临时目录创建 `go.mod`，生成 `project.go`、`main.go` 和 `assets/`，然后以 `GOWORK=off` 执行 `go mod tidy` 和 `go build`。`--runtime` 指定本地模块根目录或其中的 runtime 包，仅用于临时模块的 `replace`。入口用 `//go:embed assets` 和 `fs.Sub`，将去掉前缀的 FS 传入 `runtime/player.Run` 或 `runtime/console.Run`。`run` 执行临时程序，退出时清理。`-v` 将步骤写入 stderr。

`build-wasm` 固定为 `js/wasm`，按构建时的 `go env GOROOT` 复制 `wasm_exec.js` 和许可证，`index.html` 使用相对路径加载同目录的 `main.wasm`。`build --wasm` 保留离线 HTML 与裸模块；离线 HTML 在 `file:` 下启用 Oto 的兼容音频后端。

`SingleEntry` 要求且只允许一个绿旗脚本，保留其余事件。`Controls` 只控制播放器工具栏。库函数 `codegen.WriteStub` 导出 `.sprite3`，用角色私有变量 ID 标记控制角色，因为 Scratch 保存时不保留角色的运行期 ID。控制角色可以改名，不能复制。生成器将已声明的保留自定义积木替换成固定的线程方法，执行时再次排除克隆。暂停时仍调度控制角色以响应恢复操作。标记可由 SB3 作者自行构造，只用于角色分流。`StorageID` 来自编译选项，默认不开放持久化，作品不能选择任意文件。结果和状态的变量按 ID 解析为从 1 开始的槽，0 表示旧版角色没有该变量。

Go 扩展以静态链接为准。受信任的编译工具导入注册包，调用 `codegen.Register(codegen.Native{Opcode, Import, Func string; Inputs []string; Reporter bool})`，按声明的入参顺序，生成对 Go 导出函数 `func(*rt.Thread, ...rt.Value) rt.Value` 的直接调用。命令积木忽略返回值。Go 模块路径、函数名只来自注册者。无 JS 回退。

## 脚本 ABI

自定义积木按原型的参数 ID、名称和占位符确定签名。旧工程可能在删除参数后留下多余的默认值或空的影子输入，编译器跳过这些残留项，仍拒绝未知实参。过程中的“停止这个脚本”只返回当前过程，事件入口中的同名积木结束该脚本。

同一 tick 内最多推进 64 轮新派发的脚本和已完成的广播等待。已让帧的循环不会在本帧再次执行。调试器使用同一游戏线程上的 `World.Stats` 和 `World.ScriptState` 读取状态，不向作品暴露调试 API。`Project.Debug` 只控制初始展开状态。调试器打开且暂停时全部脚本冻结，单步推进一次 `Tick`。

`runtime` 根包只含逻辑和状态，不导入 Ebitengine。下列是生成器、运行时、播放器之间的接口（同名字段分组描述）。

* `Project{Targets []*Target}`，舞台在下标 0。`Target{Name string; IsStage, Visible, Draggable bool; X,Y,Direction,Size,Volume float64; RotationStyle string; Costume,Layer int; Costumes []Costume; Sounds []Sound; Vars []Value; Lists []List; Scripts []Script; Speech string; Thinking bool}`。初始值由生成器填入。`Costume{Name,File string; CenterX,CenterY,Resolution float64}`；`Sound{Name,File string; Rate,SampleCount int}`。Costume 下标从 0 起。`List` 为 `[]Value` 的命名类型。
* `Script{Event,Arg string; Run func(*Thread)}`。Event 为 `flag`, `key`, `click`, `broadcast`, `backdrop`, `clone`，Arg 是按键名、广播名或背景名。`Thread{World *World; Self *Target}`，`World{Stage *Target; Targets []*Target; Answer string; MouseX,MouseY float64; MouseDown bool; Keys map[string]bool; Question string; Asking bool}`。生成器将全局和局部变量、列表 ID 分别解析成 `thread.World.Stage.Vars[i]` 和 `thread.Self.Vars[i]` 等固定下标。过程用普通 Go 函数，参数按值传递。
* `New(project *Project) *World`，`world.GreenFlag()`、`world.Tick() bool`（返回是否仍有活动脚本）、`world.KeyDown(key string)`、`world.Click(target *Target)`、`world.Submit(answer string)`、`world.Close()`；每秒 30 tick。`world.OnSay func(*Target,string,bool)`、`world.OnSound func(*Target,Sound) func() bool`（返回是否仍在播放）、`world.OnStopSounds func()`、`world.HitTest func(*Target,float64,float64) bool`，后端设置可选钩子。画面按 Layer 升序绘制，坐标原点在中心，Y 轴向上。
* Thread 方法无返回值，除非标明：`Yield()` 强制挂起一帧，`Loop()` 普通循环让出，warp 中低频检查预算；`EnterWarp()`、`LeaveWarp()` 成对调用；`Wait(seconds float64)`、`Ask(string)`、`Say(message string, think bool)`、`SayFor(message string, seconds float64, think bool)`、`Broadcast(name string, wait bool)`、`Stop(mode string)`、`Clone(name string)`、`DeleteClone()`、`Play(name string, wait bool)`、`StopSounds()`。`Stop` 的参数使用 SB3 原字段值。
* Thread 运动、外观、侦测：`Move(float64)`、`Turn(float64)`、`Point(float64)`、`PointTowards(string)`、`GoTo(string)`、`Glide(seconds,x,y float64)`、`GlideTo(seconds float64,name string)`、`Bounce()`、`SwitchCostume(Value)`、`NextCostume()`、`Backdrop(Value,bool)`、`NextBackdrop()`、`Layer(front bool)`、`ShiftLayer(int)`、`Touching(string) bool`、`Distance(string) float64`、`Key(string) bool`、`Timer() float64`、`ResetTimer()`。其余直接读写字段。运行时和生成器可增补方法，但须同步。
* 标量 `Value` 采用带类型的值，构造 `Num(float64) Value`、`Str(string) Value`、`Bool(bool) Value`。方法 `Number() float64`、`String() string`、`Bool() bool`。包函数 `Compare(Value,Value) int`、`Mod(float64,float64) float64`、`Round(float64) float64`、`Random(Value,Value) float64`、`Math(string,float64) float64`、`Letter(float64,string) string`、`Length(string) int`、`Contains(string,string) bool`。`List` 方法 `Add(Value)`、`Delete(Value)`、`Insert(index,item Value)`、`Replace(index,item Value)`、`Item(Value) Value`、`Index(Value) int`（1 起，不存在为 0）、`String() string`，长度用 `len`。

## 快速路径与退回条件

`Project.Entry` 与 `EntryTarget` 用于单入口。普通事件由世界对象按目标和事件派发。脚本是可挂起的普通 Go 函数，`iter.Pull` 保留调用栈，直到等待、让帧或被取消。`World` 只在脚本交还控制权后清理、重启或退出，避免重入当前协程。暂停时游戏帧计数冻结，控制角色用单独的时钟。

桌面播放器使用 Ebitengine 的 `SingleThread` 模式。`iter.Pull` 要求 `next` 和 `stop` 的 OS 线程锁状态与创建时一致。默认多线程模式在游戏协程里执行 `Update`，窗口关闭后却在锁定的主线程上执行 `World.Close`，此时取消仍在等待回答或计时的脚本会导致 Go 运行时崩溃。

`codegen/numeric_loop.go` 只优化 warp 中仅有变量赋值、数值加减乘除的定次循环。每批把变量槽载入 `float64` 局部量，结束时写回，然后检查原来的时间预算。批内没有事件、挂起、原生扩展或可观察的副作用。四则运算传播 NaN，若任一待写回值为 NaN，整批从未写回的旧槽位重跑普通转换路径，保留 Scratch 对 NaN 的强制转换。无法保证这些条件的循环始终走常规路径。

## 验收

用仓库的 greeting 验证真实问答、SVG、无外部资源启动。另用合成 SB3 覆盖并发、warp 自定义过程、作用域、非法输入、原生扩展。对同样输入和结果的计算脚本分别计时，隔离编译和进程启动，报告具体基准，不能将某个循环的成绩当成所有作品的速度。
