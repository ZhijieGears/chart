# chart

服务端画图表：输入是一份带内联数据的 Vega-Lite 6 规格（折线、柱、饼即 arc、散点即 point、甘特即带 x 与 x2 的 bar、热力即 rect，以及 Vega-Lite 别的标记、图层、分面与拼接），输出 SVG 或 PNG，画法与规格的参照实现一致。操作 `render` 收一批图表与一组选项（`format`、`scale`、`locale`），按顺序给出每张的结果：画不了是正常的结果（`valid: false` 与 `problems`，每个问题带 JSON Pointer），错误只用于整个请求处理不了的情况。`problems` 的取值会增多，不认识的按“因别的原因没画”处理；Vega-Lite 与 Vega 画的时候给出的警告在 `warnings`。

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。改了契约后跑 `go generate ./gen/...`，再 `go mod tidy`：骨架没有操作，`gen/` 不引用 `github.com/go-faster/errors` 与 `github.com/go-faster/jx`，它们在 `go.mod` 里是 `// indirect`；第一个操作生成后 `gen/` 直接引用它们，`go mod tidy` 把它们改成直接依赖，不提交这一步 gearcheck 的整洁检查就失败。
- 各语言的实现都要通过的用例：`tests/cases/<操作>.json`，一个操作一个文件（`operation`、`cases`）。每个用例是一批里的一项：`params` 是整批共用的参数，`gear_test.go` 的 `batch` 写明哪几个字段组成请求里的一项（`a_text:a` 把用例的 `a_text` 放进那一项的 `a`；只写一个不带 `:` 的字段时，那一项就是这个字段的值本身），其余字段是这一项的结果；`batch` 的字段为空时，用例的 `request` 是整个请求，其余字段是整个响应。`note` 是用例的说明，不参与比较。用例里的数读成 `json.Number`，保留原文（`1.10` 不变成 `1.1`）原样发出；结果与用例按数值精确比、不按写法（`1.1` 等于 `1.10`，超出 float64 精度的整数也分得开）——读与比只在 `internal/casejson`，`gear_test.go` 与 `bench/` 都用它。同一组 `params` 的用例合成一批发出，超过契约里那个字段的 `maxItems` 时分成几批。
- Go：`github.com/ZhijieGears/chart`；`chart.New(数据目录, 配置)` 实现生成的 `gen.Handler`，`Open`、`Handler`、`Manifest` 与 `New` 的签名每个 Gear 都一样（没有数据的也收数据目录、不用它；gearcheck 核对），launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。操作的错误响应引用契约里的 `#/components/responses/Problem`，`Gear.NewError` 用 `gearkit.ProblemFor` 填它。
- 单独运行：`gear-chart serve --socket PATH` 或 `--port N`，有数据时加 `--data DIR`，有模型时加 `--models DIR`，配置用 `--config FILE`；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 每个期望值写明出处（launchpad `docs/platform/gears.md` 2.4 节）：每个用例的 `source` 是外部出处的网址（`https://…`：法规或官方的例题、官方计算器的输出、标准的测试向量），或 `reference`（`tests/make/` 的参照实现算出、或 `tests/sources/` 下存的参照输出，两者至少有一个）；实现回显的字段（例如所用规则的版本）列在文件的 `echo` 里，不参与比较；结果里嵌套的字段写成路径（`symbols.position`，经过列表时对每一项）。`TestCaseSources` 查每个用例都写了。
- 要靠构建标签才编进来的部分（默认不该编进来的：要专利许可的编解码，例如 image 的 `heic`；要 C 库的）：标签写进 `gear.yaml` 的 `build_tags`。用例里写 `without: {<标签>: {<字段>: <没编进它时的期望值>, …}}`，值为 `null` 的字段那时不出现；带这个标签编译的测试文件里写 `func init() { casejson.Built["<标签>"] = true }`。`gear_test.go` 与 `bench/cases` 读用例时按这次编进了哪些换上对应的期望值。gearcheck 核对代码里用到的标签（`//go:build` 与 `casejson.Built` 的键）正是 `build_tags` 声明的，并对每个标签多跑一轮 lint 与测试（devkit 的 README），Gear 自己不写再跑一遍测试的代码；标签要 C 库时，`ci.yml` 给 `go-gear.yml` 加 `apt-packages: <Ubuntu 包名>`。
- `tests/make/`：程序生成的用例的生成器与参照实现，一个 Go 的 `main` 包：`go run ./tests/make <目录>` 把它生成的文件按在 `tests/` 下的相对路径（`cases/<操作>.json`、`sources/…`）写进那个目录；`TestGeneratedCasesAreCurrent` 重新生成、逐字节比提交的文件，CI 里随测试一起跑；它不能导入被测的实现（模块里只许 `internal/casejson`），否则写进去的是实现回显。改了生成器后跑 `go run ./tests/make tests` 再提交。没有 `tests/make/` 时这项不跑。
- 加载单位（数据包、原始文件、模型与从代码或数据建出来的东西）在 `New` 里登记进 `gearkit.Units`，默认启动时加载，配置的 `lazy` 改成第一次用到时（只由项目选）。测试在启动时加载的方式下跑全部用例；懒加载只验证两件事（launchpad `docs/platform/performance.md` 第 2 节）：`gear_test.go` 的 `unitCase` 给每个单位指定一条用到它的用例（文件与 `note`），`TestLazyUnitsLoadOnFirstUse` 在全懒的 Gear 上跑它，再让 8 个请求同时第一次用到它；CI 带 `-race`（`ci.yml` 的 `race: true`）。数据包与原始文件的构建程序在 `data/`：`go run ./data/build`（用法见 gearkit 的 README）。
- 测试用发布了的数据包，不在每次运行时重建数据或重新生成表：要从代码或来源建出来的，缓存在临时目录之外、以输入的哈希为键；生成的文件是不是最新的，只在 `TestGeneratedCasesAreCurrent` 里比一次（calendar 的整套测试由此从 28.9 s 降到 1.8 s）。
- 比较分配次数的测试在 `-race` 下数不准（竞态检测时 `sync.Pool` 随机丢掉放回的对象）：这项比较放进一对文件，`//go:build !race` 的那份比，`//go:build race` 的那份只跳过这一项，其余照常跑。

## 怎样画

- **用参照实现本身画**：Vega-Lite 6.5.0 与 Vega 6.4.0 的 JavaScript（原始文件 `vega.js`，`data/recipes.go` 从 npm 的包钉住 sha256 构建，带 d3-format 与 d3-time-format 的地区定义）在 modernc.org/quickjs（QuickJS 翻译成的纯 Go，不开 cgo）里运行（`vegajs/`）；每个虚拟机同一时间只画一张图，引擎按 `GOMAXPROCS` 备一组，一批里的图表同时画。
- **文字按捆绑的字体量、按同样的字体画**：字体是四个原始文件（`liberation.tar`：Liberation Sans、Serif、Mono 2.1.5；`noto-sans-cjk-sc.tar`：Noto Sans CJK SC 2.004 常规体；`noto-sans-arabic.tar`、`noto-sans-hebrew.tar`：常规体与粗体），都是 OFL-1.1，许可证随包。sans-serif、serif、monospace 对应 Liberation 的三族；文字缺字时回退到有这个字、风格相同、字重最近的字体（`fonts/`）。量宽与画 PNG 都用 okage（usvg 与 resvg 0.49 的纯 Go 移植），与 vl-convert 用 usvg 量宽一致，所以 Vega 留的位置与画出的字一样宽；阿拉伯文与希伯来文由 okage 按 Unicode 双向算法与 OpenType 连写排。没有字体的字（泰文、天城文、表情符号等）报 `missing_glyph`。
- **同样的图表，同样的字节**：日期按写的样子读与显示，不随机器的时区（`vegajs/before.js` 把本地时间当作 UTC）；`Math.random` 每张图从同一个种子起；渐变与裁剪的编号每张图从头数。`TestTimeZoneOfTheMachineChangesNothing` 在东八区与西五区的进程里重跑参照测试，`TestSameChartSameBytes` 在同一批里重复画。
- **无障碍**：SVG 开头加 `title`（标题，没有就用描述，再没有就用标记类型并给警告）与 `desc`（描述）；标记与坐标轴带 Vega 自己的 ARIA 角色与标签。
- **不画的**：表达式（`calculate`、字符串的 `filter` 与 `test`、`expr`、`signal`、`labelExpr`）是 `expression`——要算的由调用方事先算好放进数据（launchpad `docs/platform/gears.md` 1.1 节）；从网址取数据或图片是 `remote`；链接、自定义格式类型、Vega（不是 Vega-Lite）规格是 `unsupported`；字体族里既没有捆绑的字体、也没有通用族是 `unknown_font`；Vega-Lite 或 Vega 拒绝的是 `invalid`；数据合计超过 100000 行（`ops.MaxRows`）或一张图要的内存超过 1 GiB 是 `too_large`；行数多的图画得慢，大数据先聚合或抽样再画。

## 用例怎样核对

- `tests/sources/charts.json` 列出 28 张要画的图表；`tests/sources/vl-convert-render.sh` 用 vl-convert 2.0.0-rc7（它带的也是 Vega 6.4.0）在 UTC、只装这个 Gear 的字体的环境里把它们画成 SVG 与 PNG，存进 `tests/sources/vl-convert-render.json`。`tests/make` 从这两份生成 `tests/cases/render.json` 的画出的用例（尺寸来自 vl-convert 的图），不画的用例写在生成器里，各引 Vega-Lite 文档里定义那个特性的页面。
- `TestRenderMatchesReference`：每张图的 SVG 去掉加的 `title` 与 `desc`、渐变与裁剪按出现的顺序重新编号后，与 vl-convert 的逐字节相同；PNG 与 vl-convert 的相比，差别超过通道四分之一的像素不超过 0.5%（vl-convert 2.0.0-rc7 用的 resvg 比 okage 移植的 0.49 新，边缘的抗锯齿略有不同，逐像素全算最多差 2.7%）。

功能目录分给这个 Gear 的功能：

- 服务端渲染图表成 SVG、PNG：折线、柱、饼、散点、甘特、热力

每个功能做到了哪一步、依据哪些标准与法规、五类候选找到了什么、比过哪些、选了哪个：[`candidates.yaml`](candidates.yaml)（写法见 devkit 的 README）。

## 候选与选择

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`；报“可以测了”之前跑 `gearbench -check <部分名>…`。`bench/` 的分工：

- `bench/cases`：每个部分的用例，`Sources[<部分名>] = cases.Source{…}`：`File` 是 `tests/cases/` 下的文件，`Select` 从中挑；要靠程序生成的（太大不便提交，或由参数造出来）写 `Generate`，接在选出的之后，只用生成的时不写 `File`。
- `bench/adapt/<候选>`：每个候选怎样调，`Prepare(用例) 输入` 与 `Run(输入) 结果`。把用例变成候选要的输入（编码、组请求、建对象）都放在 `Prepare` 里：每个用例只做一次、在计时之外，计时的只有 `Run`；不要在 `Run` 里再按用例内容找缓存。
- `bench/compare/parts.go`：每个部分的 `Part`，列出候选（`Name`、`Footprint`、它的 `Prepare` 与 `Run`；没通过适配、不计时的候选不写 `Footprint`，只跑正确性测试，`bench/list` 照样列出它、程序名留空）；结果不能按 JSON 原样比的（像素、有损编码）写 `Check`，代替原样比较。
- `bench/footprint/<程序>/main.go`：只有一行 `measure.Run(<部分名>, <候选>.Prepare, <候选>.Run)`，`baseline` 是 `measure.Run("", nil, nil)`；经 cgo 在 C 的堆上分配的候选用 `cheap.RunC`（`bench/footprint/measure/cheap`，把 glibc `mallinfo2` 量到的 C 堆的增长加进读数，只有它要 C 编译器；没有这种候选的 Gear 删掉 `cheap/`，别的不用改）。`measure` 带着每个程序共有的部分（Gear 的 `gen`、读用例），所以 `baseline` 不会比候选重；测试守着每个程序都从 `measure` 起。
- `bench/load`：量加载（`gearbench -load`）：装上已发布的数据包，项目提供的表（`gear.yaml` 的 `provided`）从 `tests/data/<表>.csv` 的样例行建出来。
- 别的语言按原生方式量的候选列在 `bench/native.yaml`。

现在的状态：svg 选定、png 在量 resvg 的交付形态。数字与每个落选的理由在 `candidates.yaml`；读数是 2026-12-08 在 a15e920 上两轮的（`bench/results/`），别的程序占 0.64–0.87 核。

- svg：自己写（Vega 在 modernc.org/quickjs 里）每张图 30.0–30.8 ms、常驻 32 MB，比 goja、sobek（约 44 ms、50 MB）与 qjs（QuickJS-NG 在 wazero 里，约 65 ms）都快。vl-convert 原生快 6 倍（4.5–5.1 ms），但它的速度来自 V8 的 JIT：WebAssembly 里跑不了 JIT，进程内要 cgo，单独的服务要多一个 169 MB 的进程；每张图 30 ms 在一个请求里足够，所以 Gear 自己跑 Vega。换 Vega、QuickJS 或 goja 的大版本时复测。
- png：resvg 0.51.0 原生每张 2.37–2.48 ms，okage 4.4–4.6 ms，所以量 resvg 的交付形态 `resvg@wasm`：`data/resvg` 的胶水（`src/lib.rs`）按 `data/recipes.go` 的配方 `resvg` 用 Rust 1.99.1 编成 wasm32-wasip1（可复现，两次构建 sha256 相同），由 wazero v1.12.0 跑、字体装在实例里。它不比 okage 慢就选它（先发原始文件 `resvg.wasm`，再合并），否则留 okage。
- 测试与测量程序：`bench/adapt/own`、`bench/adapt/goja`、`bench/adapt/sobek`、`bench/adapt/okage`、`bench/adapt/resvgwasm`，原生的 `bench/vl-convert-native`（Python，`uv`）与 `bench/resvg-native`（Rust）；两个原生程序用 `bench/fonts.sh` 从 gearkit 的缓存解出同样的字体；resvg 的程序把字体读进堆里，与 Gear 一样，常驻内存的读数才算上字体（fontdb 默认按内存映射读文件，计数的分配器看不到）。qjs 量过之后离开了 `bench/`：v0.0.6 在 wazero v1.12.0 下实例化失败，而 launchpad 的进程里只有一个 wazero 版本。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
