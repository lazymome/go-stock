# Windows 原生分析沙箱可行性评估

日期：2026-11-29。范围：D:\stock 中的 DeepAgents 分析执行后端。此次仅检查代码、只读查询本机 API 和阅读官方资料，未安装软件、修改系统权限或切换运行后端。

## 结论

后续已进行真实 MXC 原型测试，结果见 `windows-native-sandbox-validation-2026-11-29.md`：Python 分析及部分隔离有效，但资源和磁盘硬限额未通过，UI 兼容配置仍需验收；尚未接入应用。下文保留的是测试前的可行性判断。

本机可以进入 Windows 原生沙箱原型验证阶段。优先候选为 Microsoft MXC 的 `processcontainer` 后端（Windows PSEC/BaseContainer），配套独立 Windows Python 运行环境及 Job Object 资源约束。普通 Python 数据分析、PNG/XLSX 产物生成有合理实现路径，但尚未进行隔离内 Python 实测，不能称为已可生产替换。

与现有 Podman 方案并非完全等价：Linux sh 和技能脚本需要适配；512 MiB 工作区及 128 MiB 临时目录硬容量限制需要独立设计；原生方案共享宿主 Windows 内核，不具备当前 Linux VM 的内核边界。继续保留 Podman，不在原生后端失败时自动退回普通宿主 Python/Shell。

## 本机证据

- 注册表：EditionID=`CoreCountrySpecific`，DisplayVersion=`26H2`，CurrentBuild=`26300`，UBR=`9974`。ProductName 仍为 `Windows 10 Home China`，不据此推断真实内核版本；使用构建号及 API 查询共同判断。
- `processmodel.dll` 可加载，`CreateProcessSecurityEnvironment`、`CloseProcessSecurityEnvironment`、`QueryProcessSecurityEnvironmentSupport`、`IsProcessSecurityEnvironmentVersionSupported` 导出均存在。
- `QueryProcessSecurityEnvironmentSupport` 返回 HRESULT `0x0`，flags=`0xf`。此次不将该位掩码解释成所有策略必定可用。
- `IsProcessSecurityEnvironmentVersionSupported(1, ...)` 返回 HRESULT `0x0`，supported=true，minor=1。
- 微软 MXC OS support 文档列出 26H2 Process Isolation 最低构建 `26300.9550`；本机构建高于该门槛。
- 这些结果仅证明基础 API 可用。完整文件拒绝、断网、工作区权限、资源限制、Python DLL 加载仍需 request-aware probe 和真实隔离任务验收。

## 对项目需求的逐项判断

1. **CSV/Excel 分析、NumPy/pandas、Matplotlib、openpyxl：适合原生方案。** 应打包独立 Windows Python 和依赖，避免依赖用户现有 Python、全局 site-packages 或在线安装。需要验证原生扩展 DLL、字体、Matplotlib 缓存目录及 Excel 输出。
2. **输入只读、输出可写：原生策略有支持。** 将 Python/依赖、导入快照、技能设为只读，仅任务工作区和任务临时目录可写。不能授予整个 D:\stock 访问权。
3. **保护宿主文件：需要显式策略，不能只设工作目录。** MXC 文档说明 ALL_APPLICATION_PACKAGES 的既有 ACL 可能提供隐含访问。配置明确拒绝宿主代码、数据库、凭证和无关用户目录，并验证路径策略优先级、目录联接、硬链接、重解析点、UNC 路径及竞态。不能声称仅列出 readonlyPaths/readwritePaths 就自动隐藏全部宿主文件。
4. **禁网及禁本机服务访问：原生后端有支持。** 使用 egress deny、ingress deny、hostLoopback deny，不配置 proxy 或 peer exemption；测试 IPv4、IPv6、DNS、局域网及本机 Web 助手端口。缺少所需能力时拒绝启动。
5. **超时、取消及子进程清理：可以使用 Job Object 等系统机制实现。** 必须在不可信代码运行前加入受限 Job，防止 breakaway；设置进程数限制、KILL_ON_JOB_CLOSE，并验证应用崩溃和子进程场景。Job 本身不是文件/网络隔离边界。
6. **CPU、内存：Windows Job Object 提供限制机制。** CPU hard cap 按处理器周期比例控制；JobMemoryLimit 限制 committed virtual memory。它们与 Linux 的 2 CPU/cgroup 内存及 swap 设置口径不同，需要重新定义并验证产品限额，不能原样宣称完全等价。
7. **磁盘硬上限：当前存在实施缺口。** 现有 `/workspace` 是 512 MiB tmpfs，`/tmp` 是 128 MiB tmpfs。此次核验的 MXC 进程后端及 Job Object 资料不足以证明它们直接提供等价目录容量硬限额。目录定时统计后终止只能作为软保护，不能防止快速写满磁盘。若保持原要求，需另行验证有容量上限的存储方案及安装权限，否则保留容器后端。
8. **文件导入导出与输出截断：现有业务逻辑可部分复用。** 64 MiB/1000 文件和 4 MiB 文本输出限额在 Go 层已有实现；Windows 执行目录仍须重新验证安全读写和产物导出，不能仅复用 Linux helper.py。
9. **Linux Shell 和技能兼容：不能原样替换。** 当前 `/bin/sh`、`/workspace`、`/inputs`、O_NOFOLLOW、dir_fd、`/proc` 核验都是 Linux 假设。原生首版建议聚焦 Python 执行工具，明确拒绝 Linux 专用技能；通用 Shell 兼容属于额外范围。

## 候选方案选择

- **推荐验证：MXC ProcessContainer。** 官方提供 Rust/.NET/Node SDK 和 JSON executor；Go 项目可优先采用小型受信任 runner，通过受控管道交互。由应用固定策略，模型只能提供分析代码和输入参数，不能修改隔离开关或选择后端。锁定已验证版本，不根据 main 分支文档直接假定已发布包具备全部特性。
- **不选 Windows Sandbox 桌面功能作为本机默认后端。** 微软明确不支持 Windows Home，且这是另一种 VM 方案，不能与 MXC processcontainer 混淆。
- **旧 Windows 的 AppContainer/受限令牌手工方案不作为首版。** 本机已经具备 PSEC 基础条件；自行组合 ACL、令牌、防火墙会扩大维护和验收范围。旧 Windows 10 设备不能据本机结果认定支持，继续使用已验证的其他后端或关闭脚本能力。

## 最小验证范围与切换条件

先增加独立实验 runner，不接入默认 Agent 执行路径。使用合成数据，验证 CSV→pandas→PNG/XLSX；随后核验文件拒绝、只读输入、环境变量/句柄不泄漏、断网及 loopback 拒绝、子进程不越界、超时/崩溃回收、内存/CPU限制、大输出、链接与竞态、磁盘保护。对 SDK 所选版本执行完整策略 probe。

原型通过后再把 `Runtime.Start` 当前返回的具体 `*Session` 抽象为任务接口，将 Podman 与 Windows 原生实现隔离开；增加平台化 helper 和提示词。原生不满足策略时保持不可用状态，不降低权限要求来启动。

本轮没有给出安装后磁盘占用数字：依赖包及运行时尚未打包测量。原生进程后端本身无需运行 Linux VM，但实际空间和内存成本仍包括 Python、数值库、字体与任务数据。

## 官方依据（本次实际读取）

以下为读取日期 2026-11-29 的上游 main 分支文档或 Microsoft Learn 文档；不是项目已锁定的发行版规格。

```text
Microsoft MXC 概述、SDK/Executor：
https://raw.githubusercontent.com/microsoft/mxc/main/README.md
Windows 构建支持：
https://raw.githubusercontent.com/microsoft/mxc/main/docs/backends/process-container/os-version-support.md
文件权限及隐含 ACL：
https://raw.githubusercontent.com/microsoft/mxc/main/docs/backends/process-container/filesystem.md
外网、私网与 hostLoopback 隔离：
https://raw.githubusercontent.com/microsoft/mxc/main/docs/backends/process-container/networking.md
策略及后端支持：
https://raw.githubusercontent.com/microsoft/mxc/main/docs/schema.md
Job Object 子进程及回收：
https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects
内存限额：
https://learn.microsoft.com/en-us/windows/win32/api/winnt/ns-winnt-jobobject_extended_limit_information
CPU 限额：
https://learn.microsoft.com/en-us/windows/win32/api/winnt/ns-winnt-jobobject_cpu_rate_control_information
Windows Sandbox 版本要求：
https://learn.microsoft.com/en-us/windows/security/application-security/application-isolation/windows-sandbox/
PSEC 能力查询：
https://learn.microsoft.com/en-us/windows/win32/api/processmodel/nf-processmodel-queryprocesssecurityenvironmentsupport
```

项目依据：`backend/sandbox/runtime.go`、`backend/sandbox/runtime_test.go`、`backend/agent/tools/sandbox_backend.go`、`sandbox/helper.py`、`sandbox/Containerfile`。
