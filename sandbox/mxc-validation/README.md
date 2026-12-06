# MXC 独立验证（不属于应用运行后端）

> 当前暂停此方向开发，优先完善看盘。不要在普通安装/构建流程运行本目录；后续恢复条件见 `docs/script-analysis-roadmap.md`。

仅运行本目录内可审查的合成测试。不要把模型生成的任意代码交给这个实验执行器：它尚未配置 CPU、内存、进程数、磁盘硬限额，也尚未完成 UI/IPC/竞态的完整验收。

## 当前验证环境

- Windows 构建 26300.9974，家庭版；PSEC/base-container。
- `@microsoft/mxc-sdk` 1.1.0；依赖锁定在 package-lock.json，npm 官方 registry，安装时禁用 scripts。
- 独立 Node 24.21.0：SDK 的 Windows native stdio 需要 24.21.0+（24.x）或 26.8.0+，仅满足包声明的 Node >=24 不够。
- 独立 Python 3.12.10 Windows embedded x64；`python312._pth` 内容为 `python312.zip`、`.`、`Lib/site-packages` 三行，不导入用户 site-packages。
- 四个主要库版本与现有 Linux 镜像相同，全部实际安装版本记录在 requirements.lock.txt。
- 便携运行时位于 `outputs/mxc-validation/runtime/`，没有更换系统 Node/Python。官方下载来源和校验值位于 `outputs/mxc-validation/downloads.json`。Node 对照官方 SHASUMS256 校验；Python 可执行文件和 MXC x64 执行器 Authenticode 校验为 Valid，签名分别为 Python Software Foundation 与 Microsoft Corporation。

## 重新准备依赖

先取得上述固定版本的官方便携 Node 和 Python，按 downloads.json 校验并放入对应 runtime/node、runtime/python 目录。将 embedded Python 的 `_pth` 配置为上述三行，然后从项目根执行：

```powershell
npm ci --prefix sandbox/mxc-validation --ignore-scripts --no-audit --no-fund --registry=https://registry.npmjs.org
python -m pip install --disable-pip-version-check --index-url https://pypi.org/simple --target outputs/mxc-validation/runtime/python/Lib/site-packages --python-version 3.12 --platform win_amd64 --implementation cp --abi cp312 --only-binary=:all: -r sandbox/mxc-validation/requirements.lock.txt
```

固定便携运行时的下载地址：

```text
https://nodejs.org/dist/v24.21.0/win-x64/node.exe
https://nodejs.org/dist/v24.21.0/SHASUMS256.txt
https://www.python.org/ftp/python/3.12.10/python-3.12.10-embed-amd64.zip
```

## 运行

在普通 Windows 用户进程中运行。Codex 自身的外层沙箱可能影响嵌套进程初始化；应通过其正常权限审批运行原型，不把嵌套限制报错当作 MXC 本机不支持。

```powershell
$mxcNode = Join-Path (Get-Location) 'outputs/mxc-validation/runtime/node/node.exe'
# 最严格的 UI 禁用策略：科学计算链路预期在 ctypes 导入处失败。
& $mxcNode sandbox/mxc-validation/probe.mjs
& $mxcNode sandbox/mxc-validation/validate.mjs
# 兼容性对照：允许 Win32k 初始化，仍声明容器级 USER 句柄/原子隔离、
# 禁剪贴板、禁输入注入、禁系统设置更改；不是等价的全 UI 禁用。
& $mxcNode sandbox/mxc-validation/probe.mjs --ctypes --ui-compatible
& $mxcNode sandbox/mxc-validation/validate.mjs --ui-compatible
```

需要诊断拒绝项时，probe 可加 `--capture`；只使用 `mode: block`，不会开启放行访问的 audit 模式。诊断日志可能包含本机 SID，因此已加入 gitignore。

脚本明确指定 `processcontainer`，不回退 AppContainer、WSL、普通 Python 或宿主 Shell。标准输入只有合成 CSV/哨兵文件；文件访问、链接测试只针对 fixtures。磁盘测试先检查至少 4 GiB 空闲，每个文件分别最多写入 513 MiB、129 MiB，最后删除；不会尝试填满磁盘。网络测试只连接本机合成监听器和公开 DNS 服务的 443 端口，不发送应用数据。

## 结果含义

- `probe.json` / `probe-ui-compatible.json`：启动和 request-aware probe。
- `validation.json` / `validation-ui-compatible.json`：每项结果、所用策略及接入门槛。
- `passed: null` 表示不能验证（例如 IPv6 外网无路由），不算成功。
- 文件拒绝要求权限错误（errno=13 或 WinError=5）；路径不存在不算隔离成功。
- 网络拒绝要求 WinError=10013；无路由/超时不算隔离成功。
- 4 MiB 输出上限由验证 broker 实现；不能归功于 MXC 自带限制。
- 子进程清理同时核对心跳停止与本次创建的父子 PID 已退出。
- 未通过项目既有资源边界时，进程以非零状态退出，`integrated` 始终为 false。

首轮开发时的 `validation-initial.json` 仅用于排错：当时 Node 版本不足、断言误将 CRT 的 errno=13 判为失败，且把 TEMP 路径写失败混同容量限制。最终结论只能使用修正后的两份 validation 报告。

本套测试不穷尽 IPC、USER/GDI、命名管道、路径竞态和所有原生漏洞，也不等于生产安全认证。通过部分测试不能跳过受信任资源限制执行器和有界存储的实现。
