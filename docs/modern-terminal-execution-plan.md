# 现代看盘终端基础重构与可扩展工作台实施计划

日期：2026-12-04  
适用仓库：`D:\stock` (`go-stock`)  
决策基线：**全部按选项 A 执行**（统一 `TerminalShell` 主壳层 · 优先聚焦 A 股基础看盘闭环 · 复用 `StockLightweightKlineChart` 并独立建设真实分时组件 · 现阶段自定义边界定位于面板组合、分组联动、布局持久化与指标/关注配置）。

---

## 0. 目标与边界

### 0.1 阶段目标
1. **构建普通看盘软件的完整 A 股基础闭环**：全局搜索切股、自选分组列表、真实分时图、多周期 K 线（含常用指标与画线）、个股盘口详情、指数与市场云图联动。
2. **搭建便于后续扩展自定义功能的平台底座**：面板注册表（Panel Registry）、统一面板头（PaneHeader）、分组联动总线（`useSymbolLinkStore`）、统一前端行情服务与代码标准化工具。
3. **收口前端壳层割裂**：将 `TerminalShell` 作为主界面壳层，统一顶部状态与入口；逐步将 `MarketTerminalView` 的能力拆解并融入工作台面板体系，保留原有旧业务路由的兼容访问能力。

### 0.2 非目标（本计划阶段暂不做）
- 不替换 Vue 3 / Wails / Naive UI / Dockview / Lightweight Charts / ECharts 技术栈。
- 不在本阶段重写 `StockLightweightKlineChart.vue` 的 299KB 内部渲染与指标计算内核，仅通过 props/事件/暴露方法做外部集成。
- 不在本阶段引入复杂自定义公式语言解释器、脚本策略回测引擎或重型沙箱执行（延续 `app_sandbox_disabled.go` 的延期决策）。
- 不在本阶段做港美股/加密货币合约页面的全面终端化改造，仅保留现有路由入口不破坏可用性。

---

## 1. 现状关键文件路径清单

### 1.1 前端壳层、路由与状态
- `frontend/src/App.vue`：根壳层、`TERMINAL_ROUTES` 判断、传统水平导航与全局信号/AI 浮窗。
- `frontend/src/router/router.js`：路由定义（当前默认 `/` 重定向至 `/workspace`）。
- `frontend/src/components/TerminalShell.vue`：现代化左侧窄导航 + 顶部 `MarketPulseStrip` 状态条。
- `frontend/src/stores/workspace.js`：`useWorkspaceStore`（当前预设、全局标的）、`useSymbolLinkStore`（分组联动 store，尚未全面接入面板）。

### 1.2 现有工作台与终端视图
- `frontend/src/views/WorkspaceView.vue`：Dockview 多面板工作台（全景/多周期/比较/复盘预设），存在 `watch-tab` 占位和 `watch` 重复云图问题。
- `frontend/src/views/MarketTerminalView.vue`：独立单股终端（左侧画线/测量工具条 + K 线 + 右侧自选/盘口详情），目前绕开 `TerminalShell`。
- `frontend/src/views/StockQuoteView.vue`：单股详情页。
- `frontend/src/components/workspace/MarketCloudMap.vue`：ECharts Treemap 市场云图。
- `frontend/src/components/workspace/MarketPulseStrip.vue`：指数行情与两市量能条。
- `frontend/src/components/workspace/MultiSymbolCompare.vue`：多标的归一化比较。

### 1.3 可复用核心资产与后端 Wails 接口
- K 线内核：`frontend/src/components/StockLightweightKlineChart.vue`
- 原自选/分时参考实现：`frontend/src/components/stock.vue`
- Wails 绑定（`frontend/wailsjs/go/main/App.d.ts`）：
  - 代码搜索：`GetStockList(key)`
  - 自选与分组：`GetGroupList()`、`GetFollowList(groupId)`、`GetFollowStockInfos(groupId)`、`Follow(stockCode)`、`UnFollow(stockCode)`、`AddStockGroup(groupId, stockCode)`
  - 实时报价：`GetStockRealTimePrice(stockCode)`、`GetStocksRealtimeQuotes(stockCodes)`
  - 真实分时：`GetStockMinutePriceLineData(stockCode, stockName)`、`GetTdxMinuteTimeData(stockCode)`
  - 多周期 K 线：`GetStockKLineWithFallback(stockCode, stockName, klt, limit, adjustFlag)`、`GetStockKLinePageWithFallback(...)`
  - 大盘与云图：`GetIndexQuotes()`、`GetMarketTurnoverStats()`、`GetMarketCloudSnapshot(scope)`

---

## 2. 分阶段实施计划

### Phase 0：基线验证与基础设施收口（建议优先执行）

**目标**：建立统一的标的编码标准、前端行情数据访问层和可验证的基线环境。

#### 任务 0.1：建立代码标准化与市场识别工具
- **新建**：`frontend/src/utils/symbol.js`
- **内容**：
  - 统一处理 `600519`、`600519.SH`、`sh600519`、`000001.SZ`、`830799.BJ` 等格式转换：
    - `normalizePureCode(code)` → 6 位纯数字（如 `600519`）
    - `toExchangeSuffix(code)` → `600519.SH` / `000001.SZ` / `830799.BJ`（用于 `GetStockRealTimePrice`、盘口展示）
    - `toPrefixedCode(code)` → `sh600519` / `sz000001` / `bj830799`（用于 K 线/分时等接口兼容）
    - `inferMarket(code)` → `'SH' | 'SZ' | 'BJ'`
  - 逐步替换 `WorkspaceView.vue`、`MarketTerminalView.vue`、`MarketCloudMap.vue`、`MultiSymbolCompare.vue` 中各自散落的正则逻辑。

#### 任务 0.2：建立统一前端行情与自选服务层
- **新建**：`frontend/src/services/marketService.js`
- **内容**：
  - 封装对 Wails 后端的调用（`getQuote`、`getMinuteLine`、`getKline`、`searchStocks`、`getWatchlist`、`getGroups`、`followStock`、`unfollowStock`）。
  - 统一处理：请求防竞态（token/最新请求覆盖）、短期请求去重/节流、错误归一化（区分 Wails 未就绪/网络失败/空数据）、交易时间状态辅助。

#### 任务 0.3：本地基线验证
- 确认当前环境可执行：
  - `go test ./backend/data/...`（如当前 shell 无 Go，记录并在具备 Go 的终端验证）
  - `cd frontend && npm run build`

---

### Phase 1：统一终端壳层与全局交互骨架

**目标**：消除三套导航割裂，让整个应用呈现一致的现代桌面终端体验。

#### 任务 1.1：收敛主壳层到 `TerminalShell.vue`
- **修改**：`frontend/src/App.vue`、`frontend/src/components/TerminalShell.vue`、`frontend/src/router/router.js`
- **内容**：
  1. 扩充 `TERMINAL_ROUTES`（纳入 `workspace`、`compare`、`marketTerminal`、`stockQuote` 以及后续核心看盘页），使看盘主链路统一运行在 `TerminalShell` 下。
  2. 在 `TerminalShell` 顶部状态栏（`status-strip`）增加**全局搜索入口（支持 `Ctrl+K` / `/` 快捷键触发）**，搜索结果可直接：
     - 切换当前工作台联动标的自选/全局组；
     - 一键跳转单股终端或加入自选。
  3. 左侧窄导航（`activity-rail`）精简并明确核心分组：
     - 核心看盘：`工作台 (workspace)`、`单股终端 (marketTerminal)`、`多票比较 (compare)`、`市场全景 (market)`、`自选管理 (stock)`
     - 辅助工具：底部保留 `AI 助手 (agent)`、`信号监控`、`设置 (settings)` 以及“更多传统功能”折叠入口（保留 `home`、`research`、`dailyReview` 等旧路由可达，不丢失现有功能）。

#### 任务 1.2：收编 `MarketTerminalView.vue` 的壳层
- **修改**：`frontend/src/views/MarketTerminalView.vue`
- **内容**：
  - 去掉其与 `TerminalShell` 重复的外部导航跳转逻辑，保留其**专属的左侧图表画线/测量工具条**作为单股视图内部工具条，使其自然嵌入 `TerminalShell` 的主内容区。
  - 将 `MarketTerminalView` 右侧的自选表和个股信息面板拆分为可复用组件（见 Phase 2），避免单文件继续膨胀。

---

### Phase 2：补齐“普通看盘软件”基础功能闭环

**目标**：让工作台不再有占位符，真分时、自选、盘口、K 线、云图全面可用且可联动。

#### 任务 2.1：独立建设真实分时图组件 `IntradayChart.vue`
- **新建**：`frontend/src/components/workspace/IntradayChart.vue`
- **内容**：
  - 使用 Lightweight Charts 5（或与 `StockLightweightKlineChart` 一致的主题色板）绘制标准 A 股分时图：
    - 价格分时曲线 + 均价线（黄色/橙色）
    - 昨收基准虚线（`preClose`）
    - 底部成交量柱状图（按涨跌着色）
    - 涨跌幅百分比参考与十字线 Tooltip（时间、价格、均价、涨跌幅、成交量）
  - 数据来源：优先调用 `GetStockMinutePriceLineData(code, name)`（必要时辅以 `GetTdxMinuteTimeData(code)`），不以 1 分钟 K 线冒充分时。
  - 缺数据/盘前未开盘时明确展示状态提示（如“等待开盘数据”或“分时数据暂不可用”），不造假数据。

#### 任务 2.2：拆分标准自选列表面板 `WatchlistPanel.vue`
- **新建**：`frontend/src/components/workspace/WatchlistPanel.vue`
- **内容**：
  - 支持自选分组 Tab 切换（`GetGroupList` + `GetFollowList` / `GetFollowStockInfos`）。
  - 展示列：代码/名称、最新价、涨跌幅%、（可选紧凑列：涨跌额/换手率），支持按涨跌幅/价格点击表头排序。
  - 交互：
    - 单击行：向所属联动组（`useSymbolLinkStore`）发布选中标的；
    - 右键菜单 / 快捷按钮：移出自选、切换分组、在单股终端中打开；
    - 顶部快捷搜索/添加自选。
  - **替换** `WorkspaceView.vue` 中现有的 `watch-placeholder` 和重复的云图。

#### 任务 2.3：拆分个股盘口与基础信息面板 `StockDetailPanel.vue`
- **新建**：`frontend/src/components/workspace/StockDetailPanel.vue`
- **内容**：
  - 抽取自 `MarketTerminalView.vue` 右侧下半部分并增强：
  - 最新价、涨跌额、涨跌幅、今开、昨收、最高、最低、成交量、成交额、振幅、换手率/市盈率（若接口返回）。
  - 预留快捷操作按钮：加/删自选、跳转深度研报/资金流、一键唤起 AI 诊股。

#### 任务 2.4：全面打通分组联动（`useSymbolLinkStore`）
- **修改**：`frontend/src/stores/workspace.js`、`WorkspaceView.vue`、`MarketCloudMap.vue`、`WatchlistPanel.vue`、`StockDetailPanel.vue`
- **内容**：
  - 明确每个面板实例持有自己的 `linkGroup`（`global` / `red` / `blue` / `green` / `amber` / `none`），默认 `global`。
  - 任意面板（自选表、市场云图、搜索框）选股时，调用 `linkStore.publish(panelGroup, quote, paneId)`；
  - 同组内的 K 线面板、分时面板、盘口面板监听对应组别的变化自动切换标的，不同组互不干扰，`none` 为独立锁定标的。

---

### Phase 3：建设“易于自定义扩展”的工作台平台层

**目标**：将工作台从“硬编码预设模板”升级为“面板注册表驱动”，为后续自定义看盘功能铺平道路。

#### 任务 3.1：建立面板注册表（Panel Registry）
- **新建**：`frontend/src/config/panelRegistry.js`
- **内容**：
  - 定义标准 Panel 元数据格式：
    ```js
    {
      type: 'intraday' | 'kline' | 'watchlist' | 'quoteDetail' | 'marketPulse' | 'marketCloud' | 'compare' | ...,
      title: '面板名称',
      category: '基础行情' | '市场广度' | '分析工具' | '自定义',
      defaultParams: { period: '101', linkGroup: 'global', ... },
      allowMultiple: true,
      description: '一句话说明'
    }
    ```
  - 所有面板通过注册表在 `WorkspaceView.vue` 中动态映射渲染，不再依赖 `id.includes('pulse')` 这类脆弱的字符串匹配。

#### 任务 3.2：统一面板头组件 `PaneHeader.vue` 与“+ 添加面板”抽屉
- **新建**：`frontend/src/components/workspace/PaneHeader.vue`、`frontend/src/components/workspace/PanelCatalogModal.vue`
- **内容**：
  - 每个工作台面板顶部使用统一 `PaneHeader`（或对接 Dockview 自定义 Tab/Header）：
    - 联动组色点切换（点击切换红/蓝/绿/黄/全局/独立）
    - 面板专属快捷控件插槽（如 K 线周期下拉、分时/K 线切换）
    - 锁定标的、最大化/还原、关闭按钮
  - 工作台工具栏增加 **`+ 添加面板`** 按钮，打开面板目录，用户可随时把任意已注册面板添加到当前布局并拖拽停靠。
  - 增加 **`恢复默认布局`** 与 **`删除自定义布局`** 功能，确保布局 JSON 升级时带版本号（`schemaVersion`），旧布局损坏可安全回退到默认预设。

#### 任务 3.3：增强现有云图与多股比较体验
- **修改**：`frontend/src/components/workspace/MarketCloudMap.vue`、`frontend/src/components/workspace/MultiSymbolCompare.vue`
- **内容**：
  - **市场云图**：增加右键菜单（加入自选、在单股终端打开）、双击行业下钻、面包屑返回优化。
  - **多标的比较**：在多个 K 线卡片之间接入轻量级时间轴/十字线同步总线（基于 `visibleLogicalRange` / `crosshairMove` 事件节流同步）。

#### 任务 3.4：个人看盘偏好设置持久化
- **新建**：`frontend/src/stores/preferences.js`（或扩展 `workspace.js`）
- **内容**：
  - 统一保存用户默认习惯：涨跌颜色习惯（红涨绿跌 / 绿涨红跌，A 股默认红涨绿跌）、默认 K 线周期、默认复权方式（前复权 `qfq`）、常用指标组合、盘中刷新频率（如 5s / 15s / 60s / 手动）。

---

### Phase 4：接入特色功能与自定义模块扩展（基础稳固后按需推进）

**目标**：利用 Phase 3 搭好的 Panel Registry，低成本接入项目现有特色功能与你自己的自定义功能。

1. **现有资产面板化**（按需挑几个最常用的封装注册）：
   - `SignalMonitorWidget`（买卖点信号监控列表，点击信号联动切图）
   - `TdxUnusualWidget`（异动电报/资金异动流）
   - `SectorFundFlowWidget`（板块资金流向与成分股联动）
   - `AiQuickDiagWidget`（针对当前联动标的的一键 AI 简评面板）
2. **个人自定义看盘功能扩展位**：
   - 你后续新增任何自定义功能（如：自定义选股因子表、个人打板/低吸监控看板、自定义复盘清单等），只需：
     1. 在 `frontend/src/components/workspace/custom/` 下编写标准 Vue 组件（接收 `paneId`、`params`、`darkTheme`）；
     2. 在 `panelRegistry.js` 注册一行元数据；
     3. 即可直接在工作台中拖拽、分屏、分组联动和保存布局。

---

## 3. 多子代理并行编排与依赖矩阵

为避免多代理并行改同一批文件产生冲突，按 **“契约先定 → 互不重叠的独立文件并行（Disjoint Write Sets） → 主代理集成验证”** 的原则重排执行结构。

### 3.1 核心防冲突规则（所有子代理必须遵守）
1. **写集隔离（Disjoint Write Sets）**：同一波次（Wave）内，每个子代理只修改分配给自己的文件，**严禁跨边界修改** `App.vue`、`router.js`、`WorkspaceView.vue`、`stores/workspace.js` 等共享集成文件。
2. **契约先行（Contract-First）**：`symbol.js`、`marketService.js`、`workspace.js`（联动组事件规范）、`panelRegistry.js` 的导出签名由主代理（或前置波次）先行落盘锁定，后续并行子代理只消费契约，不擅自更改接口签名。
3. **集成收口**：每个波次结束后，由主代理统一做接线（wiring）和 `npm run build` / 验证，确认无误再进入下一波次。

---

### 3.2 波次编排图（Waves）

#### Wave 0：主代理前置契约锁定（串行，短平快）
- **主代理独占文件**：
  - `frontend/src/utils/symbol.js`（任务 0.1）
  - `frontend/src/services/marketService.js`（任务 0.2）
  - `frontend/src/stores/workspace.js`（补充/明确 `useSymbolLinkStore`、`PanelProps` 约定）
  - `frontend/src/stores/preferences.js`（任务 3.4：偏好设置 store 骨架）
- **产出**：所有后续并行子代理可直接 import 的稳定 API 契约与标准 Props 约定（`paneId`、`params`、`linkGroup`、`darkTheme`），并运行基线验证（任务 0.3）。

---

#### Wave 1：基础看盘组件 & 壳层底座（4 路完全并行）
Wave 0 完成后，以下 4 个子代理的写入文件**零重叠**，可同时派发：

| 子代理 | 负责任务 | 独占写集（Write Set） | 依赖契约 |
| :--- | :--- | :--- | :--- |
| **Agent A（壳层与全局搜索）** | 任务 1.1（核心壳层） | `frontend/src/components/TerminalShell.vue`<br>`frontend/src/components/workspace/GlobalSymbolSearch.vue`（新建） | `symbol.js`、`marketService.js`、`workspace.js` |
| **Agent B（真实分时图）** | 任务 2.1 | `frontend/src/components/workspace/IntradayChart.vue` | `symbol.js`、`marketService.js` |
| **Agent C（自选列表面板）** | 任务 2.2 | `frontend/src/components/workspace/WatchlistPanel.vue` | `symbol.js`、`marketService.js`、`workspace.js` |
| **Agent D（个股盘口详情）** | 任务 2.3 | `frontend/src/components/workspace/StockDetailPanel.vue` | `symbol.js`、`marketService.js`、`workspace.js` |

- **Wave 1 主代理集成**：
  - 主代理修改 `frontend/src/App.vue` 和 `frontend/src/router/router.js`，完成 `TERMINAL_ROUTES` 收口和旧路由兼容；
  - 执行 `npm run build` 验证。

---

#### Wave 2：单股终端收编 + 平台底座组件 + 现有模块增强（4 路完全并行）
Wave 1 集成通过后，以下 4 个子代理的写入文件**零重叠**，可同时派发：

| 子代理 | 负责任务 | 独占写集（Write Set） | 依赖组件/契约 |
| :--- | :--- | :--- | :--- |
| **Agent E（单股终端收编）** | 任务 1.2 | `frontend/src/views/MarketTerminalView.vue` | 复用 Wave 1 的 `WatchlistPanel`、`StockDetailPanel`、`IntradayChart` |
| **Agent F（面板注册表与目录）** | 任务 3.1 + 3.2 | `frontend/src/config/panelRegistry.js`<br>`frontend/src/components/workspace/PaneHeader.vue`<br>`frontend/src/components/workspace/PanelCatalogModal.vue` | 面板契约、`workspace.js` |
| **Agent G（云图联动与右键增强）** | 任务 2.4（云图侧）+ 3.3 | `frontend/src/components/workspace/MarketCloudMap.vue` | `symbol.js`、`marketService.js`、`workspace.js` |
| **Agent H（多股比较同步总线）** | 任务 3.3（比较侧） | `frontend/src/components/workspace/MultiSymbolCompare.vue`<br>`frontend/src/utils/chartSyncBus.js`（新建） | `symbol.js`、`marketService.js` |

- **Wave 2 主代理集成**：
  - 主代理统一修改 `frontend/src/views/WorkspaceView.vue`：接入 `panelRegistry`、`PaneHeader`、`PanelCatalogModal`、真实 `IntradayChart`、`WatchlistPanel`、`StockDetailPanel`，彻底移除占位符与重复云图，打通全工作台分组联动与布局版本化；
  - 运行 `npm run build` 与冒烟检查，确认工作台 + 单股终端 + 比较页全链路可用。

---

#### Wave 3：特色模块面板化 & 自定义扩展样板（按需 N 路并行）
底座完全稳固后，每个新面板互相独立，可按需同时派发多个子代理，每个子代理只负责自己的组件文件，最后由主代理在 `panelRegistry.js` 中统一注册：

| 子代理（可选） | 独占写集 | 职责 |
| :--- | :--- | :--- |
| **Agent I** | `frontend/src/components/workspace/widgets/SignalMonitorWidget.vue` | 封装买卖点信号监控列表，支持点击信号联动切图 |
| **Agent J** | `frontend/src/components/workspace/widgets/TdxUnusualWidget.vue` | 封装异动电报/资金异动流面板 |
| **Agent K** | `frontend/src/components/workspace/widgets/SectorFundFlowWidget.vue` | 封装板块资金流向与成分股联动面板 |
| **Agent L** | `frontend/src/components/workspace/custom/CustomTemplateWidget.vue` | 提供标准自定义看盘面板样板（含参数读取、联动订阅、偏好读取） |

---

## 4. 新会话启动提示词模板（多子代理并行版）

### 启动 Wave 0 + Wave 1（推荐第一次新会话使用）
> 请阅读 `docs/modern-terminal-execution-plan.md` 和 `docs/custom-market-workbench-roadmap.md`。我们按文档中的 **多子代理并行编排** 执行：
> 1. 先由主代理串行完成 **Wave 0**（`symbol.js`、`marketService.js`、`workspace.js` 联动契约、`preferences.js`），锁定接口签名；
> 2. 随后立即并行派发 **Wave 1** 的 4 个子代理（Agent A/B/C/D），严格遵守各自独占写集，不要越界修改共享文件；
> 3. 子代理全部完成后，由主代理统一完成 `App.vue` 与 `router.js` 集成并执行 `npm run build` 验证。

### 启动 Wave 2（第二次新会话使用）
> 请阅读 `docs/modern-terminal-execution-plan.md`，检查当前工作区状态后，按 **Wave 2** 并行派发 4 个子代理（Agent E/F/G/H）完成单股终端收编、面板注册表与 `PaneHeader`、云图增强、多股比较同步；随后由主代理统一集成 `WorkspaceView.vue` 并执行 `npm run build` 验证。

### 启动 Wave 3（第三次新会话按需使用）
> 请阅读 `docs/modern-terminal-execution-plan.md`，按 **Wave 3** 并行派发子代理封装特色看盘面板与自定义扩展样板，最后由主代理统一注册到 `panelRegistry.js` 并验证构建。
