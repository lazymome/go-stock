# 开发与测试数据目录迁移实施计划

日期：2026-12-06

范围：Windows 本地开发、Go 测试、桌面 WebView 验收和历史测试数据。
目标：项目开发与测试产生的大文件稳定写入 D 盘，测试不得打开正式数据库，C 盘路径异常时尽早失败。

## 审计结论

Go 的主要缓存已经在 D 盘，当前值为 `GOPATH=D:\Go`、`GOMODCACHE=D:\Go\pkg\mod`、`GOCACHE=D:\GoCache`。npm 缓存位于 `D:\develop\nodejs\node_cache`。Go 的 `GOENV` 配置文件位于 C 盘 Roaming，但只有 91 字节，不是主要空间占用。

仍有以下 C 盘写入路径：

- 当前进程的 `TEMP` 和 `TMP` 都是 `C:\Users\zhe27\AppData\Local\Temp`，`GOTMPDIR` 未设置。Go 编译中间文件、Go `testing.T.TempDir()` 和 `os.TempDir()` 会受这些默认值影响。
- 多个测试使用 `os.TempDir()`，包括 `backend/agent/vision_deepagent_e2e_test.go`、`backend/data/kline_paging_diag_test.go`、`backend/data/policy_news_persist_test.go` 和带 `live` 标签的行情测试。
- `main.go` 把 Wails `WebviewUserDataPath` 设为空。当前 Wails 版本在空值时使用 `%APPDATA%\[BinaryName.exe]`。桌面 smoke 脚本只连接已启动的 WebView，没有负责设置隔离 profile。C 盘目前仍有三个验收 profile，合计 154,326,144 字节，约 147 MiB。
- `docs/test-data-storage.md` 规定了 D 盘路径，但仓库没有统一入口设置这些环境变量。`GO_STOCK_TEST_DATA_ROOT` 当前只写在文档中，没有代码或脚本读取，不能视为已生效的配置。
- `GO_STOCK_ROOT_DIR` 只控制应用数据根目录，不会重定向 Go 临时目录或 Wails profile。`backend/apppath/apppath.go` 在环境变量缺失时会尝试可执行文件目录、用户配置目录和系统临时目录。用 `go run` 启动时，可执行文件可能位于 Go 临时构建目录，因此开发启动也必须显式指定数据根目录。
- `stock-research` 的 Python 测试使用 `tempfile.TemporaryDirectory()`。Windows 下 Python 临时目录跟随 `TEMP`/`TMP`，从当前环境运行时也会在 C 盘创建测试数据。
- 测试隔离还存在数据库风险。根包 `app_test.go` 使用相对路径 `./data/stock.db`。`backend/data`、`backend/agent` 和 `backend/agent/tools` 的多个测试使用相对路径打开项目正式数据库。`backend/data/cleanup_stock_codes_test.go` 和 `backend/agent/agent_latency_test.go` 还会打开硬编码的 `D:/go-stock/data/stock.db`。`TEST_DB_SKIP_INIT=1` 只在部分测试中被检查，不能当作全仓测试的隔离机制。
- `D:\stock\data\stock.db` 当前约 5.2 MiB，WAL 为 0 字节，SHM 为 32 KiB。这是现有项目数据，应保持原位并保护其配套文件。测试不得再使用它作为测试库。

2026-12-06 复核时 C 盘可用约 18.62 GiB，D 盘可用约 150.5 GiB。`D:\stock-test-data` 当前只有 `runs` 目录，`tmp` 目录尚未建立。12 月 5 日清单中的若干 Temp 源路径本次已不存在，不能据此推断已完成迁移。应在实施时重新扫描。三个 C 盘 Roaming 验收 profile 仍存在。两个未列入测试清单的 `go-stock.exe`、`go-stock-local.exe` profile 仍有约 62 MiB，应先视为日常数据。C 盘另有约 718 MiB 的共享 `ms-playwright` 缓存，当前不能确认由本项目独占，未确认其他项目使用情况前不迁移或清理。

## 目标目录与路径职责

- Go 工具链与缓存继续使用现有 `D:\Go`、`D:\Go\pkg\mod`、`D:\GoCache`，本计划不重复搬迁。
- npm 缓存继续使用 `D:\develop\nodejs\node_cache`。
- 每次运行的测试数据、临时文件、SQLite 数据库、WebView profile、测试二进制和日志使用 `D:\stock-test-data\runs\<run-id>` 下的独立目录。
- Python `tempfile` 和其他测试工具的临时目录也必须显式指向本轮目录。Playwright 若连接已启动的 WebView，应记录其不下载/启动本地浏览器的模式；若运行独立浏览器，则浏览器 profile 和缓存必须放在本轮目录。
- `D:\stock\outputs` 只保留明确需要随仓库查看的验收报告和小型证据。完整 WebView profile、临时依赖副本、测试二进制及运行数据库不再放入仓库输出目录。
- 正式数据库 `D:\stock\data\stock.db` 及 `D:\stock\logs` 保持现有位置。迁移测试目录时不搬动、覆盖、清理或压缩正式数据库。
- 不在通用生产代码中写死 D 盘盘符。D 盘策略由本机开发/测试入口设置，其他部署环境仍可使用自己的数据根。

建议每个 run 建立 `temp`、`go-temp`、`data`、`webview`、`bin`、`logs` 和 `reports` 子目录。`GO_STOCK_ROOT_DIR` 指向 run 根目录，由现有 `apppath` 结构在其中建立 `data` 和 `logs`。运行标识由启动器生成，避免并行测试共用数据库或 profile。

## 实施阶段

### 阶段 0：基线清点与保护正式数据

1. 重新扫描 C 盘 Temp、Roaming 和 Local 下与本项目有关的目录，记录绝对路径、文件数、逻辑大小、最后写入时间、进程占用和重解析点。
2. 对 `D:\stock\data\stock.db`、`-wal`、`-shm` 只读取文件元数据，记录基线大小和时间。不得用测试程序打开它来验证迁移方案。
3. 逐个确认历史验收 profile 属于测试运行。日常使用的 `go-stock.exe`、`go-stock-local.exe` profile 暂不归入测试白名单。
4. 将 12 月 5 日清单标记为历史快照，实施清单必须由本次扫描重新生成。

完成条件是有一份可复核的当前清单，且正式数据库已明确排除在迁移与清理范围之外。

### 阶段 1：建立项目级 D 盘运行入口

1. 新建 PowerShell 测试启动器，为每次运行生成唯一 run ID，并在执行命令前创建所有目标目录。
2. 启动器对子进程设置 `TEMP`、`TMP`、`GOTMPDIR`、`GO_STOCK_TEST_DATA_ROOT` 和 `GO_STOCK_ROOT_DIR`，并验证每个解析后的绝对路径位于 `D:\stock-test-data\runs\<run-id>` 下。`GO_STOCK_TEST_DATA_ROOT` 固定表示运行数据父目录，`GO_STOCK_ROOT_DIR` 表示当前唯一 run 根目录。启动器同时检查 `go env` 的缓存路径和 `npm config get cache`，防止缓存配置回退到 C 盘。
3. 编译、测试、桌面启动和 smoke 由启动器传入明确的输出路径。任何关键目录落在 C 盘、路径为空、路径不可写或解析出 D 盘范围时，启动器停止运行并说明实际路径。
4. 为 GoLand 的 Go Test / Run 配置增加同一组项目级环境变量，或要求从项目启动器运行。不要只依赖终端 profile，因为 IDE 可能在启动时继承另一份环境。
5. 不修改 Windows 全局 `TEMP`、`TMP`。这样避免把所有应用的临时文件策略一起改变。

完成条件是在命令输出与运行记录中同时看到 D 盘路径，Go 编译临时目录和测试临时目录都实际位于本轮 run 目录。

### 阶段 2：隔离全部 Go 测试数据库

1. 建立统一测试数据库辅助逻辑，为每个 Go 包和运行分配独立数据库路径，默认位于 run 的 `data` 或 `temp` 子目录。
2. 将 `app_test.go`、`backend/data`、`backend/agent`、`backend/agent/tools` 中的相对正式库路径替换为测试辅助逻辑或内存数据库。
3. 移除 `D:/go-stock/data/stock.db` 硬编码。测试在缺少测试数据库配置时应失败关闭，不能悄悄回退到正式库。
4. 将需要真实数据或外网的测试分为显式 integration/live 入口。测试启动器默认只执行可离线、可合成数据的测试集。
5. 为每个使用 SQLite 的测试处理连接关闭和 WAL checkpoint。并行测试使用不同数据库文件，运行结束后按保留策略归档或删除本轮测试库。
6. 只有在静态扫描确认不再有正式库相对路径、旧盘符硬编码和未隔离的 `db.Init` 后，才允许运行较广的 Go 测试集。

完成条件是运行测试时记录的数据库绝对路径全部位于本轮 D 盘 run 目录，且测试启动器能拒绝 `D:\stock\data\stock.db` 和 `D:\go-stock\data\stock.db`。

### 阶段 3：将桌面 smoke profile 与数据根绑定到本轮运行

1. 新增 `GO_STOCK_WEBVIEW_USER_DATA_DIR` 配置，并由桌面开发/验收入口将其设置为本轮 `webview` 目录。Wails `WebviewUserDataPath` 使用该显式路径。
2. 同一入口为桌面进程设置 `GO_STOCK_ROOT_DIR` 为本轮 run 根目录，使数据库和日志位于本轮 `data` 与 `logs`，不依赖可执行文件所在的临时目录。
3. 修改桌面 smoke 启动流程，使其负责启动隔离实例、等待 CDP、执行 smoke、停止实例并写入本轮 `reports`。独立运行 smoke 脚本时必须检查目标确为隔离的测试实例。
4. smoke 报告记录应用数据根、WebView profile、Go 临时目录和输出路径，并断言它们都在 D 盘本轮目录内。
5. 对日常运行 profile 的迁移单独处理。测试 profile 可以按本轮隔离目录重建，日常 profile 需要在应用关闭后备份、复制、校验，再切换路径。

完成条件是全新隔离实例的 SQLite、日志、WebView profile、截图和报告均位于同一 run 目录，且不创建新的 C 盘验收 profile。

### 阶段 4：迁移仍存在的历史测试资料

1. 阶段 0 清单通过人工归属核对后，逐项复制到 `D:\stock-test-data\archive\<日期>`，保留文件相对路径、属性和 SQLite 的 `.db`、`-wal`、`-shm` 整组。
2. 对普通文件使用长度与 SHA-256 清单逐项比对。对 SQLite 归档先保持字节不变，再从归档复制独立验证副本并做一致性检查。
3. 检查源数据在复制期间未变化，检查相关程序已退出。验证失败、文件被占用或目标已存在时，保留源数据并停止该项。
4. 只有复制、哈希、SQLite 副本校验和归属记录都通过后，才删除明确列入白名单的 C 盘测试副本。每次删除前再次验证解析后的源路径位于已批准的 Temp 或测试 profile 根目录。
5. 不对整个 Temp、Roaming、LocalAppData 执行通配迁移或清理。日常用户数据和不明归属资料保持原位。

完成条件是每个迁移项都有源、目标、字节数、哈希结果和处理状态，且 C 盘释放空间在迁移前后重新测量。

### 阶段 5：防回归、空间预算与文档更新

1. 在项目启动器中增加写入路径审计，报告 C/D 可用空间、关键目录大小和实际生效环境变量。
2. 对 C 盘临时目录设置可配置的预警与停止阈值。到达停止阈值时拒绝开始大体积构建和桌面验收，保留失败报告到 D 盘。
3. 为 D 盘每轮数据设置保留规则，只自动处理由启动器创建且已退出的 run 目录。保留最近成功运行、失败诊断材料和明确标记的验收证据。
4. 更新 `docs/test-data-storage.md` 和开发指南，区分全局缓存、Go 临时目录、测试数据库、Wails profile、正式数据库及验收输出，并只记录实际生效的入口。
5. 静态扫描持续检查测试中的绝对用户路径、`os.TempDir()`、`t.TempDir()` 的运行环境、`db.Init` 正式库路径和空的 WebView profile 配置。命中项需要归类或阻断，不能只靠文档提醒。

完成条件是清洁环境下按统一入口跑构建、离线测试和桌面 smoke 后，C 盘项目测试目录没有新增内容，所有大体积产物可由 run ID 追踪和按策略回收。

## 验收清单

- `go env GOPATH GOMODCACHE GOCACHE` 仍指向 D 盘，测试子进程的 `GOTMPDIR` 明确指向本轮 D 盘 run。
- 测试进程看到的 `TEMP`、`TMP`、`GO_STOCK_ROOT_DIR`、WebView profile、数据库、日志、二进制和报告均为规范化后的 D 盘绝对路径。
- 测试启动器拒绝连接项目正式数据库及旧的 `D:\go-stock` 数据库。
- 默认离线测试不联网、不访问用户生产数据。联网或真实 Wails 验收必须显式选择并有独立 run ID。
- GoLand 直接运行测试的配置与命令行启动器行为一致。
- 一轮完整测试后重新测量 C 盘空间和 C 盘项目相关目录，确认没有新增大型文件或验收 profile。
- 正式数据库与其 SQLite 配套文件未被测试、迁移和清理步骤触碰。
- 历史文件迁移有哈希与归属记录，源文件仅在逐项验证后删除。

## 执行顺序与风险控制

先落实阶段 1 和阶段 2，再进行任何会触发 `backend/data` 或 `backend/agent` 初始化的宽范围测试。阶段 3 完成前，不运行新的 Wails 桌面验收。阶段 4 与代码路径修复分开执行，先确保新运行不再写 C 盘，再迁移旧数据。阶段 5 在前述验收通过后收尾。

本计划基于仓库与当前环境路径审计编写。计划初稿阶段没有修改 Go 用户配置、Windows 用户环境变量、正式数据库或历史 profile。后续执行进度如下。

## 执行进度（2026-12-06）

- 已新增 `scripts/run-tests.ps1`，提供 Go 定向测试、Go `dev` 构建、隔离桌面启动、Python 测试和前端构建入口。每轮生成独立目录并写 `reports/run.json`，记录有效临时目录、数据根、WebView profile、C/D 可用空间和测试数据库文件。入口拒绝非 D 盘路径，并解析 D 盘内的 junction 后检查真实目标。C 盘低于默认 10 GiB 时预警，低于 5 GiB 时停止，阈值可通过参数调整。
- `backend/db.Init` 在 Go 测试进程中要求隔离运行环境。文件数据库路径位于本轮目录外时改写到按包区分的隔离数据库。测试结束由根包、`backend/data`、`backend/agent` 和 `backend/agent/tools` 的 `TestMain` checkpoint 并关闭当前 SQLite 连接。`internal/testenv` 为直接 GoLand/Go test 入口补充隔离环境，已通过不经启动器的 Go 测试验证。
- `main.go` 的 Wails `WebviewUserDataPath` 已读取 `GO_STOCK_WEBVIEW_USER_DATA_DIR`，桌面入口为每轮分配独立 profile。
- 已将 Go 用户配置中的 `GOTMPDIR` 持久设置为 `D:\stock-test-data\tmp\go`。项目启动器为每轮子进程覆盖成 run 专属 `go-temp`，Windows 全局 `TEMP`/`TMP` 未修改。Go 配置文件本身仍在 C 盘 Roaming，当前 126 字节。
- 已通过启动器验证数据库层、根包行情元数据、`backend/data` 纯函数、Agent checkpoint、Agent 工具意图测试和 Python 22 项测试。前端 Vite 生产构建通过。`go build -tags dev` 成功，二进制写入 D 盘本轮 `bin` 目录。
- `D:\stock\data\stock.db` 在上述验证前后保持 5,488,640 字节且原修改时间未变。`stock.db-wal` 为 0 字节，`stock.db-shm` 为 32,768 字节。
- 三个已确认的 C 盘验收 profile 已复制至 `D:\stock-test-data\archive\2026-12-06\roaming`，共 1,892 个文件、154,326,144 字节，逐文件 SHA-256 一致。C 盘源目录仍保留。
- 清理源目录时，执行审批层拒绝了针对三个明确验收 profile 目录的递归删除命令。源文件及已核验 D 盘归档均保留。CDP smoke 自动启动、Go 集成测试分类和 run 目录保留/清理策略仍待完成。
- 完整 Windows Wails 构建已通过，二进制 `build/bin/go-stock-local-20261206-215522820-7f2d66ed.exe`，本轮报告记录 `exitCode=0`，构建期间 C 盘可用空间为 18.49 GiB。构建未启动桌面进程，因此不计作 CDP smoke 验收。
- 全仓 Go 测试包扫描补出 `ai-assistant-web` 和 `backend/util` 两个缺少直接测试环境初始化的包，已新增 `testmain_test.go`。直接运行这两个包的测试均通过，扫描确认所有当前 Go 测试包均导入 `internal/testenv` 或由同目录 `TestMain` 引入。
- 本轮构建后再次核对正式库元数据，`D:\stock\data\stock.db` 仍为 5,488,640 字节，修改时间仍为 2026-12-06 16:50:41；WAL 为 0 字节，SHM 为 32,768 字节。
- 尚未完成的验收包括 CDP smoke 自动拉起与报告、Go 测试的 integration/live 分类、D 盘旧 run 的保留和回收规则，以及迁移副本对应的 C 盘源 profile 清理。源 profile 清理仍受自动审批拒绝，源文件保留。
