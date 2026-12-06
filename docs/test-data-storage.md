# 测试数据与构建缓存存储规范

Windows 本地开发和测试数据统一使用 D 盘。当前机器的 Go 和 npm 主缓存已在 D 盘，仍需通过项目启动器为每轮运行设置临时目录、测试数据库和 WebView profile。

## 目录职责

- 项目源码位于 `D:\stock`。
- Go 工具链和模块缓存使用 `D:\Go`、`D:\Go\pkg\mod`，Go 编译缓存使用 `D:\GoCache`。
- Go 的默认编译临时目录使用 `D:\stock-test-data\tmp\go`。项目启动器运行时会覆盖为本轮 `go-temp`。
- npm 缓存当前位于 `D:\develop\nodejs\node_cache`。
- 每次运行在 `D:\stock-test-data\runs\<run-id>` 创建独立的 `temp`、`go-temp`、`data`、`webview`、`bin`、`logs` 和 `reports` 目录。
- `D:\stock\outputs` 用于需要随项目查看的验收报告和证据。大体积临时 profile、测试数据库和临时二进制保存在运行目录。
- 正式数据库 `D:\stock\data\stock.db` 和正式日志不属于测试数据，不得由测试直接打开或清理。

## 运行测试

从仓库根目录使用 `scripts/run-tests.ps1`。每次执行会创建唯一 run ID，限定 Go/Python 临时目录和应用数据根目录，并在 `reports/run.json` 记录有效环境、盘符可用空间及生成的 SQLite 文件清单。脚本结束时恢复当前 PowerShell 进程原有环境变量。

启动器默认在 C 盘空闲空间低于 10 GiB 时发出预警，低于 5 GiB 时停止项目测试/构建。可通过 `-WarnCFreeGiB` 与 `-MinimumCFreeGiB` 调整。该阈值只约束项目启动器，不改变 Windows 全局临时目录。

```powershell
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./backend/db -RunPattern '^(TestConcurrentReadWrite|TestSqliteDSN|TestIsolateTestDatabasePath)$'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./backend/data -RunPattern '^TestNormalizeStockCode$'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode build
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode desktop
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode python
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode frontend
```

Go 模式必须显式指定 package。运行 `./...` 会执行仓库全部测试，其中部分测试会联网或依赖真实服务，因此应先确认目标测试范围。Go 文件数据库初始化在测试进程中要求 `GO_STOCK_TEST_MODE=1`、`GO_STOCK_TEST_RUN_DIR` 和 `GO_STOCK_PROJECT_ROOT`。任何指向运行目录以外的 SQLite 文件路径会被重定向到本轮 `data\packages\<package>\stock.db`。内存数据库保持原样。没有隔离环境时，文件数据库初始化会失败，避免访问正式库或旧目录。

Go 测试包通过 `internal/testenv` 在测试二进制启动时分配 D 盘运行目录，因此 GoLand 直接运行已接入该辅助包的测试时，`t.TempDir()`、`os.TempDir()` 和测试数据库也会使用隔离目录。优先通过项目启动器运行，可额外获得运行报告、C 盘空间阈值和更清晰的 run ID。持久 Go `GOTMPDIR` 也指向 D 盘，启动器运行时再覆盖为本轮 `go-temp`。

桌面开发进程可使用 `-Mode desktop`，启动器会在隔离环境中构建并启动 Wails 应用，退出后写入本轮运行记录。应用的 Wails 配置从 `GO_STOCK_WEBVIEW_USER_DATA_DIR` 读取 profile 路径。当前 CDP smoke 脚本仍要求连接一个已启动且可通过 CDP 访问的 WebView，自动化启动与 CDP 注入仍需单独完成。

## 禁止事项

- 不得把项目测试数据、Go 编译中间文件、截图、日志、浏览器 profile 或 SQLite 文件写入 C 盘 Temp、Roaming 或其他 C 盘目录。
- 不得使用 `D:\stock\data\stock.db` 或 `D:\go-stock\data\stock.db` 作为测试库。
- 不得通过设置 Windows 全局 `TEMP`、`TMP` 来替代项目启动器的隔离环境。
- 不得对整个 Temp、Roaming 或 LocalAppData 执行通配迁移或清理。迁移历史资料须逐项核对归属、文件清单和哈希。
- 不得只归档 SQLite 主库而遗漏同目录的 `-wal`、`-shm` 文件。

## 提交与迁移检查

确认 `go env GOPATH GOMODCACHE GOCACHE` 和 `npm config get cache` 都在 D 盘。通过启动器运行一项 Go 测试后，检查 `run.json` 中的 `TEMP`、`TMP`、`GOTMPDIR`、`GO_STOCK_ROOT_DIR`、`GO_STOCK_WEBVIEW_USER_DATA_DIR` 和 SQLite 文件路径。运行前后复核 C 盘可用空间，排查新建的 C 盘 profile 或临时目录。

历史目录迁移时先复制到 `D:\stock-test-data\archive`，比对文件数、长度和 SHA-256。仅在源目录无进程占用、内容仍与归档一致且目标范围经过核对后，才移除白名单内的测试源目录。正式数据库与归属未确认的日常 WebView profile 保持原位。
