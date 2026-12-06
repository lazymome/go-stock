# MXC 原生沙箱实测结果

> 阶段决策：脚本分析已暂缓，先完善看盘和基础功能。本文仅保留实测证据；恢复开发条件见 `script-analysis-roadmap.md`。

日期：2026-11-29（Asia/Shanghai）。本机 Windows 26300.9974。实际调用 MXC 1.1.0 的原生 `processcontainer`，不是模拟 CLI，也没有使用 WSL、Podman 或普通 Python 回退。

## 接入决定

**暂不接入应用。** 用户要求“验证通过后再接入”，当前完整门槛未通过。

已经证明核心 Python 分析和部分隔离、回收行为在这台机器上可用。但固定版本 SDK 加当前策略还不能满足项目现有的 CPU、内存、进程数和磁盘容量约束，科学库兼容配置也不等价于完全禁止 Win32k。应用生产代码没有改为 MXC 后端，现有 Podman 与缺少运行时的拒绝执行行为保留。

## 环境与运行方式

- MXC SDK 1.1.0：npm 官方 registry，固定版本与 package-lock.json，禁用安装脚本；MXC x64 执行器 Authenticode Valid，签名 Microsoft Corporation。
- Node 24.21.0：便携版本，官方 SHA256 校验。包元数据的最低 Node >=24 不足以保证流式 API 可用；实际 SDK 检查要求 24.21.0+（24.x）或 26.8.0+。
- Python 3.12.10 embedded x64：官方下载，Python Software Foundation 有效签名。独立 site-packages，不使用用户 Python 包和环境变量。
- numpy 2.1.3、pandas 2.2.3、matplotlib 3.9.2、openpyxl 3.1.5；传递依赖另有版本锁定记录。
- 运行时和夹具只放在 `outputs/mxc-validation/`；未更换系统 Node/Python，未安装 WSL/Podman。
- 原型执行通过 Codex 正常审批在其外层限制之外运行，子任务仍受 MXC 原生策略约束。测试只用合成文件，不读取真实密钥、股票数据库或个人文档。

## 策略

拒绝 C:\、D:\，仅允许读取指定 Python、测试程序、输入及必要 Windows 系统库目录；只有夹具工作区和临时目录可写。使用外网/私网默认拒绝、hostLoopback 拒绝，无代理和网络能力例外。环境变量使用显式清单，并用合成父进程环境标记验证不继承。

request-aware probe 返回 base-container，无告警、无需 DACL augmentation。仅 probe 成功没有算作执行验证通过。

## 实测汇总

### 严格配置

`ui.disable=true`，14 项：10 通过、3 失败、1 未验证。

- 基础 Python 能启动；pandas 引入 ctypes 时，`_ctypes` 的 DLL 初始化失败。
- 阻断模式诊断记录 `ConvertToGui` 拒绝；微软文档说明 `ui.disable=true` 对应 Win32k system-call disable。
- 同一科学计算栈在普通进程和下述兼容配置中正常工作，不能将此失败归因于 Python 包未安装。
- 资源查询本身也因 ctypes 不可导入而未完成，因此此配置不用于推断所有 Job 限制值。

### 兼容性对照配置

`ui.disable=false`，明确声明 `isolation=container`、clipboard=none、injection=false、desktopSystemControl=false、systemSettings=none、ime=false。该配置保留 USER 句柄/原子等限制的策略意图，但允许 Win32k 初始化，**不是完全禁 UI，更不等同独立桌面或虚拟机**。

14 项：11 通过、2 失败、1 未验证。

通过的 11 项：

1. 完整策略 probe：base-container。
2. 科学分析：读取合成 CSV，pandas 求和=30，NumPy 均值=15；生成 PNG（16818 字节）和 XLSX（4936 字节），openpyxl 回读单元格正确。
3. 文件边界：指定输入可读、工作区可写；外部哨兵读写、只读输入修改、目录联接跳转读写、从禁止目录建立硬链接均被权限错误拒绝；合成父进程环境标记未泄漏。
4. 子进程文件边界：普通 subprocess 创建的 Python 子进程保留同样约束。
5. 网络样本：外网 IPv4 TCP 443、本机 IPv4/IPv6 TCP 监听器均返回 WinError 10013。两个本机监听器在测试前经宿主连接验证可达。
6. 超时：SDK 报 timedOut，心跳停止，本次测试创建的父子 PID 均退出。
7. 主动取消：kill 后心跳停止，父子 PID 均退出。
8. 执行器崩溃：主动终止独立 Node broker 后，其 MXC Python 父子进程均退出。
9. 输出处理：5 MiB 输出全部排空，只保留 4 MiB；此限制由测试 broker 实现，不是 MXC 自带上限。
10. 退出码：子任务 exit(7) 原样返回 7。
11. 宿主合成夹具完整性：输入/哨兵内容保持原样，没有写出意外标记。

失败的 2 项：

- **资源约束。** 兼容配置内 Job 查询返回 flags=8192（KILL_ON_JOB_CLOSE），activeProcessLimit=0、JobMemoryLimit=0、CPU flags/rate=0。查询所见 Job 未配置项目要求的 128 进程、2 GiB 内存和 CPU 限制；SDK ProcessContainer 请求也未提供当前原型已使用的这些限制设置。没有进行无限进程或内存压测。若增加外层 Job，必须在任何不可信代码开始前生效，并实测嵌套 Job 的最终约束，而不是事后按 PID 限制。
- **磁盘硬容量。** 工作区实际写入 513 MiB，超过现有 512 MiB 上限；临时区实际写入 129 MiB，超过 128 MiB 上限，均成功。两文件测试后已删除。测试总写入严格有界，并事先确认足够剩余空间，未尝试写满磁盘。

未验证的 1 项：

- IPv6 外网连接返回 WinError 10051（无路由）。这不是策略阻断证据，没有计为通过。

## 其他发现及验收范围

- MXC 会把 TEMP 重写到指定 LOCALAPPDATA 下的 `Packages/sandbox.{...}/AC/Temp`；执行器需要准备该目录。路径不存在或权限拒绝不等于磁盘配额生效。
- 内部 Job 的 UI flags 查询为 0，但不能仅凭单个 Job 查询推断整个 PSEC/UI 隔离层完全无约束。当前测试未实际验证屏幕读取、外部窗口、剪贴板和输入注入，不能宣称兼容 UI 策略已通过安全验收。
- 已覆盖目录联接和创建越界硬链接，但没有穷尽符号链接竞态、预存硬链接、UNC、命名管道/共享内存等 IPC、DNS/UDP、句柄泄漏及所有 Windows 攻击面。
- 本测试集针对原型能力和项目约束，不是生产安全认证。没有因部分测试成功而生成可被应用直接采用的后端。

## 后续必要工作

1. 受信任启动器：在任务运行前施加 CPU/内存/进程数 Job 限制，保证不能 breakaway；为 SDK/启动器本身保留明确资源预算。
2. 有界工作存储：验证 Windows 上具有硬容量限制的任务卷/等价方案及其所需权限。目录定时统计不接受为现有 tmpfs 硬限额的等价替代。
3. Python/UI：验证兼容 UI 模式的实际隔离，或准备不需要相关 Win32k 初始化的运行栈。不能仅为了 import 成功而宣称全 UI 禁用仍有效。
4. 补齐上面的 IPv6、IPC、竞态与句柄测试，再抽象 `Runtime.Start` 的任务接口接入 Go。

## 可复现材料

- 源码与运行说明：`sandbox/mxc-validation/README.md`、`probe.mjs`、`validate.mjs`、`workload.py`、`crash-controller.mjs`。
- 锁定依赖：`sandbox/mxc-validation/package-lock.json`、`requirements.lock.txt`。
- 严格策略：`outputs/mxc-validation/probe.json`、`validation.json`。
- 兼容性对照：`outputs/mxc-validation/probe-ui-compatible.json`、`validation-ui-compatible.json`。
- 下载校验：`outputs/mxc-validation/downloads.json`。
- 原始诊断日志含本机 SID，已 gitignore；不得把 `validation-initial.json` 的早期排错结果作为最终验收记录。
