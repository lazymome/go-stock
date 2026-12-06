# 脚本分析暂缓与后续开发计划

决策日期：2026-11-29。当前优先级：完善看盘、自选、行情刷新、图表、基础设置和普通 AI 功能。脚本分析与执行沙箱暂不属于当前交付范围。

## 当前用户体验与开发边界

- 正常使用、开发与构建不要求安装 WSL2、Podman、MXC 或沙箱专用 Node/Python。
- 正常启动不检查或清理沙箱；退出、重启不调用沙箱回收。安装了 Podman 的机器也不会自动激活脚本分析。
- DeepAgents 不探测运行时、不注册通用文件和 Shell 工具，不再发送“未安装沙箱”告警。保留结构化行情工具、普通问答、技能文本、任务规划及委派。
- 不恢复此前删除的宿主 StreamingShell；暂停沙箱不等于放开宿主执行。
- 设置页暂不加载沙箱组件，不出现安装/检查环境入口。
- 默认 Wails 沙箱接口仅保留兼容签名：状态说明暂未开放；操作接口返回错误；列表为空。不会读取分析目录、启动运行时、弹出选择器或修改文件。
- 现有导入数据、输出、原型源码和实验依赖保留，不执行清理/重置。普通构建不会调用 MXC 验证脚本，也不会安装其依赖。

## 文件安排

- `backend/agent/agent.go`、`agent_api.go`：已撤下沙箱初始化、绑定、收尾和容器路径提示；技能路径恢复实际本地路径，仅用于读取技能文本。
- `app.go`、`update_helper_*.go`：已撤下启动清理、退出/重启回收。
- `frontend/src/components/settings.vue`：不再导入或挂载 SandboxSettings；组件本身留存并注明延期。
- `app_sandbox_disabled.go`：默认编译的无副作用兼容接口。
- `app_sandbox.go`：原接口实现由 `analysis_sandbox` build tag 隔离。该标签仅用于将来显式研究手动原型接口，**不是 Agent 启用开关**。正常开发不要添加该标签；重新集成前必须恢复并验证生命周期回收。
- `backend/sandbox/`、`backend/agent/tools/sandbox_backend.go`、`sandbox/helper.py`、`sandbox/Containerfile`、`scripts/build-analysis-sandbox.ps1`：保留后续开发原型，不进入正常执行链路。
- `sandbox/mxc-validation/`：独立实验与锁定依赖。其下载运行时、合成夹具、诊断材料位于 `outputs/mxc-validation/`，不参与正常构建。

## 后续阶段顺序

1. **基础看盘优先。** 完成工作台/旧业务导航、行情异常与缓存标识、图表周期和刷新、布局保存、自选操作及稳定性验收。该清单为开发优先级，不意味着本次已实现。
2. **明确脚本分析场景。** 再确认 CSV/Excel 分析、回测、图表生成和脚本技能是否需要，以及用户愿意接受的安装成本与资源预算。
3. **恢复隔离方案选型。** WSL2 是全机可共用的运行能力，项目可使用专用 Podman Machine。拟议按需启动，任务结束销毁容器、保留镜像，空闲后只停止项目专用环境；不得由应用随意执行 `wsl --shutdown` 干扰其他软件。这些按需启停机制目前未实现。
4. **原生 MXC 作为候选升级。** 真实测试确认核心计算可行，但 CPU/内存/进程数及磁盘硬限额未满足，UI 兼容策略和其他安全边界尚未完成验证。保留选择，不承诺替代 Podman。
5. **通过完整验收后再接入。** 包括文件/网络/回环/IPC、子进程、超时/崩溃、CPU/内存/进程数、磁盘、导入导出、句柄与链接竞态。运行时不可用时只停用脚本能力，基础业务继续工作。

## 既有证据

- `windows-native-sandbox-assessment-2026-11-29.md`：原生方案评估。
- `windows-native-sandbox-validation-2026-11-29.md`：真实 MXC 验证及未通过项。
- `local-development.md`：已标注为延期原型的 Podman 安装和隔离设计资料。
- `local-development-verification.md`：历史原型测试记录，不能视为当前版本已开放脚本分析。

恢复开发时，应先更新本文阶段决策，再修改默认编译/运行路径；不因旧配置、机器上已有运行时或单次试验成功自动开放执行功能。

## 本次撤下接入的验证

- 默认 `go list` 使用 `app_sandbox_disabled.go`，不包含原型 `app_sandbox.go`。
- `TestDeferredSandboxAPIsAreInert` 通过：未初始化的 App 也可返回停用状态；操作均拒绝，无 Wails 弹窗、文件读写和运行时探测。
- `TestDeepAgentVisionEndToEnd`、`TestTolerantSkillBackendSkipsBadFrontmatter` 通过；增加检查确认模型请求不包含 execute/ls/read_file/write_file/edit_file/glob/grep，规划工具 write_todos 保留。
- `analysis_sandbox` 原型标签仅编译检查通过，没有执行其手动 API。
- 前端生产构建通过（约 3 分钟），保留现有循环分包及大包警告。未启动真实桌面 GUI 或调用外部模型/行情服务。
- 首次技能测试被 Codex 对系统 Temp 上级目录的访问限制阻挡；将本次测试的 TEMP/TMP/GOTMPDIR 指向项目 `outputs/test-temp/sandbox-deferred` 后通过，没有修改生产权限逻辑。
- 日志：`outputs/sandbox-deferred-go-tests.log`、`outputs/sandbox-deferred-frontend-build.log`；`git diff --check` 通过。
