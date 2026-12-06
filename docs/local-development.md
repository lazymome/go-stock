# 本地开发版与分析沙箱

> 2026-11-29 阶段调整：脚本分析暂缓，当前优先完善看盘及基础功能。默认构建不探测或调用沙箱，不展示安装入口，正常使用与开发无需 WSL2/Podman/MXC。下述安装、容器生命周期及设置入口描述保留为历史原型设计，不代表当前功能已开放。后续恢复条件见 `script-analysis-roadmap.md`。

应用不再包含远程发行版检查、下载替换、更新提权、应用账号、设备绑定、赞助授权和远程广场。桌面及 Web 助手的本地功能直接可用。第三方模型、行情、MCP 等服务仍使用用户自己配置的凭证。

现有数据库和本地提示词、技能保留。旧更新/赞助字段只为数据库兼容保留，保存及读取时不再启用；启动前端时清除旧广场 token、用户名和历史明文密码。社区上传已移除，Web 助手原分享按钮改为本地 Markdown 导出。

此次没有新增 Git 仓库管理、上游合并或应用内源码更新功能。

## Windows 首次准备（延期原型，当前无需执行）

1. 安装 WSL2。若系统尚未启用，以管理员身份执行 `wsl --install --no-distribution`，按系统提示完成重启。这是系统安装步骤，应用不会自动执行。
2. 从 Podman 官方安装页面安装 Windows 版本，重新打开终端并确认 `podman --version`。
3. 在普通用户终端创建本项目专用的本地机器连接：

   ```powershell
   podman machine init --rootful=false go-stock-analysis
   podman machine start go-stock-analysis
   podman --connection go-stock-analysis info --format json
   ```

   Windows 使用 WSL provider。应用只接受名为 `go-stock-analysis`、指向回环地址的 SSH 连接；不会使用用户默认的远程 Podman 服务。必须满足 rootless 与 cgroup v2，缺少条件则拒绝执行。不得为通过检查而关闭安全核验。

4. 在项目根目录执行 `powershell -File scripts/build-analysis-sandbox.ps1`。此步骤需要联网下载基础镜像和 Python 依赖。镜像标签为 `localhost/go-stock-analysis:1`；应用运行时固定 `--pull=never`。
5. 打开应用设置里的“分析沙箱”，点击“检查环境”。在这里导入要分析的数据，之后新任务可从 `/inputs/data` 读取它们。输出写到 `/workspace`，正常结束后可在设置页导出。

分析镜像预装 Python 3.12、NumPy 2.1.3、pandas 2.2.3、Matplotlib 3.9.2、openpyxl 3.1.5。Python 基础镜像仍跟随 3.12 Debian bookworm 标签；正式验收时应记录构建得到的镜像 ID。修改依赖后必须重新构建镜像并跑集成测试。

## 隔离边界

- 每次 DeepAgents 运行使用独立容器；主 Agent 和子 Agent 共用该任务的文件与 Shell 后端。正常问答不会提前创建容器。
- 宿主根目录、源码、数据库、模型密钥、用户目录及 Podman socket 不挂载。输入文件和技能通过后端复制为只读卷；临时工作区为 512 MiB tmpfs，`/tmp` 为 128 MiB tmpfs。
- 容器无网络、无端口、无代理继承；rootfs 只读、UID/GID 1000、capabilities 全部删除、no-new-privileges、默认 seccomp。2 CPU、2 GiB 内存、无额外 swap、128 个进程；同时最多一个分析沙箱。
- 后端先检查 Podman inspect，再运行受信任的镜像内检查，验证实际 UID、capabilities、seccomp、cgroup 限制、网络接口及只读挂载。失败即拒绝运行模型命令。
- 文件工具和执行命令全部进入同一隔离容器。文件代理仅接受 `/workspace` 与 `/inputs`，逐级用文件描述符和 `O_NOFOLLOW` 打开，拒绝符号链接、硬链接、设备和管道。导入导出最多 1000 文件、64 MiB；宿主保存使用 `os.Root` 和排他创建。
- 命令默认 60 秒，可设置为 1–300 秒；输出按字节读取并截断到 4 MiB，继续排空避免管道阻塞。取消或超时销毁整个容器；回收失败时保持执行名额占用，不能继续启动新任务，需在设置中重试清理。
- 正常结束导出普通文件后销毁容器。取消、超时和进程异常退出不保证保留工作区；导入数据仍在本地。启动后清理带本应用专用标签的遗留资源，不清理其他容器。
- 模型配置、行情、MCP、用户记忆等专用业务工具仍在应用进程内。本方案隔离通用文件与 Shell，不把所有外部 MCP 工具自动变为沙箱工具。

运行状态保存在应用数据根下的 `sandbox/config.json`、`sandbox/imports/`；已导出产物在 `outputs/agent-sandbox/<任务名>/`。应用启动缺少沙箱时不注册通用文件/Shell 工具，继续提供问答和结构化行情工具，没有宿主 Shell 回退。

## 本地 Web 助手

默认监听 `127.0.0.1:18888`。`AI_ASSISTANT_WEB_ADDR` 只能设置为回环地址；非本机 Host、跨源 Origin、跨站请求和非 JSON 写请求被拒绝。取消 VIP 门控不等于向局域网开放。

## 构建与验收

项目依赖 Go 1.27.2 和 Wails v2.15.0。依次构建 Web 助手与桌面前端，再执行 Wails 构建。若工具链临时放在仓库内部的 `outputs/`，使用 `-skipembedcreate` 避免 Wails 遍历 Go SDK 的测试语料；项目已有 embed 文件。

```powershell
cd ai-assistant-web/frontend
npm install
npm run build
cd ../..
wails generate module
wails build -m -nosyncgomod -skipbindings -skipembedcreate -platform windows/amd64 -o go-stock-local.exe
```

可独立运行的检查：

```powershell
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./backend/sandbox -RunPattern '^(TestSafeTransfers|TestMissingRuntimeFailsClosed|TestInspectRejectsWeakenedIsolation|TestByteStreamLimitAndExitCode|TestSuccessfulCommandsKeepTaskAlive|TestTimeoutDestroysContainer|TestDisconnectedOutputDestroysContainer|TestSnapshotRejectsHardlink)$'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./ai-assistant-web -RunPattern '^(TestLocalAccess|TestLocalListenAddress)$'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./backend/agent/tools -RunPattern '^(TestSandboxBackendNeverFallsBack|TestLocalFilesystemRejectsLinkEscape)$'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./backend/agent -RunPattern '^(TestTolerantSkillBackendSkipsBadFrontmatter|TestDeepAgentVisionEndToEnd)$'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./backend/data -RunPattern '^TestLocalMode'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode python-sandbox
```

Python 的 descriptor-relative I/O 用例只在 Linux 执行，Windows 会明确跳过；镜像构建时会在 Linux 内执行全部 Python 用例。

Go 测试通过项目启动器运行。测试进程中 `db.Init` 会把运行目录以外的数据库路径重定向到当前 run 的隔离库，避免访问正式数据库或旧安装目录。开发 Web 前端固定为 `http://127.0.0.1:5173`，Vite 代理到本机 18888 端口。

真实 Podman 集成验收：

```powershell
$env:GO_STOCK_SANDBOX_INTEGRATION = '1'
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/run-tests.ps1 -Mode go -Package ./backend/sandbox -RunPattern '^TestPodmanIsolation$'
Remove-Item Env:GO_STOCK_SANDBOX_INTEGRATION
```

该测试验证 CSV 分析、PNG/XLSX 生成、只读输入、断网、无宿主挂载和恶意链接产物拒绝。未设置环境变量时明确标记 SKIP；不能把模拟 CLI 测试当作真实容器验收。

2026-11-29 本机检查：WSL 未安装，Podman 不在 PATH，当前进程非管理员。真实容器测试尚未完成，需在安装运行环境后执行上述验收命令。

## 选型参考

- Podman Machine：https://docs.podman.io/en/latest/markdown/podman-machine.1.html
- Podman 容器参数：https://docs.podman.io/en/latest/markdown/podman-run.1.html
- Podman inspect 实现：https://github.com/containers/podman/blob/main/libpod/container_inspect.go
- Anthropic sandbox-runtime：https://github.com/anthropic-experimental/sandbox-runtime
- Docker Sandboxes：https://docs.docker.com/ai/sandboxes/architecture/

本项目直接使用 Podman，参考上述方案的文件、网络、进程和生命周期边界，没有复制其他项目实现，也没有引入云端执行服务。普通容器仍共享虚拟机内核，不等同于每个任务独立 microVM。

## Windows 测试数据与缓存存储

项目运行的测试数据、SQLite 配套文件、截图、日志、临时文件和构建中间文件统一使用 D 盘。默认使用 `D:\stock-test-data` 保存测试结果，使用 `D:\Go` 和 `D:\GoCache` 保存 Go 工作目录与编译缓存。禁止使用 `C:\Users\<用户名>\AppData\Local\Temp`、`C:\Users\<用户名>\go` 或其他 C 盘目录作为项目测试数据位置。

新建测试脚本前请阅读 [测试数据与构建缓存存储规范](./test-data-storage.md)，并在入口处显式设置测试数据根目录和临时目录。

