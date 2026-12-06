# 本地自用改造验证记录

> 本文记录此前原型的验证结果。2026-11-29 已按阶段决策撤下默认沙箱接入；当前使用与开发无需安装运行时，后续计划见 `script-analysis-roadmap.md`。

日期：2026-11-29。工作目录：`D:\stock`。

## 已验证

- 桌面前端 Vite 生产构建成功；Web 助手通过 vue-tsc 和 Vite 构建。
- Windows Wails 构建成功，输出 `build/bin/go-stock-local.exe`；最终构建使用 Go 1.27.2、Wails 2.15.0。
- `backend/...`、Web 服务和主程序全部 Go 包的测试编译通过。
- 针对性回归测试 35 项通过（含子用例）、0 失败、1 跳过。覆盖第 64 只自选添加、旧配置失效、Web 回环访问限制、沙箱参数核验、缺少运行时拒绝执行、输出限额、退出码、超时/断开清理、连续命令保持任务、硬链接和目录联接拒绝、技能加载及 DeepAgents 视觉回归。
- Python 文件代理路径策略 2 项通过；Linux 文件描述符操作 3 项在 Windows 明确跳过，镜像构建时将运行全部用例。
- `git diff --check` 通过；更新器、广场代理、账号/赞助 Wails 接口、宿主 StreamingShell 生产代码均已移除。

证据保存在 `outputs/local-final-tests.jsonl`、`outputs/local-mode-tests.log`、`outputs/all-packages-compile.log`、`outputs/frontend-build.log`、`outputs/web-build.log`、`outputs/wails-final-build.log`。没有运行依赖真实行情、模型账户或真实交易数据库的全量集成测试。

## 尚未验收

本机未安装 WSL，Podman 不在 PATH，当前进程非管理员。`TestPodmanIsolation` 明确跳过，尚不能确认真实容器启动、分析镜像构建和 Linux 文件代理在这台机器上通过。没有把模拟 Podman CLI 的进程测试计为真实隔离验证。

完成 `local-development.md` 中的管理员 WSL 安装、Podman Machine 初始化和镜像构建后，运行真实集成测试。当前版本在环境缺失时停用通用文件和 Shell 工具，保留普通问答与行情工具，不会退回宿主 PowerShell。

未自动启动生成的桌面程序，避免读取现有业务配置并触发其后台任务。未提交或推送 Git 变更；原有 `outputs/security-audit-2026-11-28/` 内容保留。
