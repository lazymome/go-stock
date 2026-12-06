# 知行 · 本地 A 股研究台原型

复用产品范围、13 类数据方向和 ETF 分时指标定义，请先读[产品需求基线](docs/product-requirements.md)。本 README 记录当前运行方式与实现状态。

这是只读研究和盘后复盘原型，不接券商账户、不下单。当前阶段优先验证数据能否持续、完整地采集，并清楚展示来源、交易日期、覆盖率和失败状态。页面中的原有市场卡片和自选价格仍是虚构演示数据；只有「真实行情快照」和「数据接入状态」区域来自本地 API / SQLite。

## 快速启动

需要 Python 3.10 或以上。Web 服务、SQLite 和离线测试仅使用 Python 标准库。

```powershell
cd D:\code\agun\stock-research
python -m pip install -r requirements.txt
python app.py
```

打开 `http://127.0.0.1:8765/`。本地服务只监听回环地址，并且只提供本目录文件。按 Ctrl+C 关闭。

## 首次历史采集 / 盘后增量

```powershell
python collector.py --start 2026-10-01 --end 2026-11-25
```

结束日期默认取上海时区当天。默认本地数据库为 `stock-research.sqlite3`；可用 `--db <路径>` 指向其他 SQLite 文件。无参数运行会回看最近 14 个自然日并按 BaoStock 交易日历采集，以补上近期遗漏。每次运行都按日期逐日保存；重复采集会按 `(provider, code, date)` 幂等更新。

数据库保留每次运行、预期证券列表、逐证券成功／失败、质量问题和区间检查点。只有证券范围可独立确认、证券集合逐键匹配、记录通过 OHLC 校验且批量行数达到安全下限时，该日才会标为 `complete`。任何缺数都保留为 `incomplete` / `failed`，命令返回码为 2；不会把接口异常当成空行情，也不会静默填 0。预期证券范围不可用时，记录仍可保存供研究，但覆盖率留空且该日不会声称完整。

查看数据库状态：

```powershell
python -c "import app,json; print(json.dumps(app.status_data(),ensure_ascii=False,indent=2)); print(json.dumps(app.summary_data(),ensure_ascii=False,indent=2))"
```

## 当前数据接入边界

| 数据 | 当前原型状态 |
|---|---|
| A 股日线 OHLC、成交量、成交额、昨收、涨跌幅、ST 标志 | BaoStock 可选适配器；按交易日批量拉取。实测前不承诺实时性、北交所覆盖或服务端可用率。原始未复权价格保存。 |
| 交易日历、当日证券范围 | 调用 BaoStock 对应接口；范围对账失败则保留缺口并阻止完整标记。停牌记录的来源表现仍需实测，避免把停牌误报为缺失或有效零量。 |
| 两融、交易所公告／异动、行业与题材 | 尚未接入。后续分别以交易所／上市公司原始披露为准，显示披露日期和来源链接。 |
| ETF 份额、净值、国家队持仓、开户数、媒体热度、海外和宏观资产 | 尚未接入。不得用第三方估算值冒充官方持仓或实际申赎。 |

当前仅验证了模拟输入、存储事务和本地代码路径。网络行情源要在可联网环境安装 `baostock` 后，用 20 个交易日回补并连续观察至少 5 个交易日；记录证券数、缺失代码、停牌处理、数据更新时点和跨源抽样差异，再决定是否作为日用数据源。单一源的接口成功响应不等于完整覆盖。


## 宽基 ETF 分时看板

分钟数据独立存放在 SQLite `flow_minutes` / `flow_days`，不改动 BaoStock 日线表。页面演示卡片仍明确为虚构样例；分时面板只显示采集/导入数据。默认 ETF 篮子可在 `flow_config.json` 修改。CSV 必须每行包含 `provider,source,date,code,datetime,open,high,low,close,amount,daily_amount,price_unit,amount_unit`，时间为北京时间五分钟区间结束时间，金额单位填 `CNY` 或 `10k_CNY`，价格单位填 `CNY`。每个证券交易日的 CSV 应有一致的日成交额；通过分钟/日线 0.5% 对账才发布完整快照。导入失败不会覆盖旧快照。

```powershell
# 默认数据库采集指定收盘日（东方财富公开接口候选，10 秒超时、失败重试一次）
python flow_collect.py collect --date 2026-11-25
# 指定其他库或配置文件
python flow_collect.py --db .\research.sqlite3 --config .\flow_config.json collect --date 2026-11-25
# 导入来源可核验的本地分钟 CSV（离线回退）
python flow_collect.py import-csv .\minutes.csv
# 可选导入有披露日和来源的自由流通股数；没有股本数据时行业活跃市值保持不可用
python flow_collect.py import-shares .\free-float-shares.csv
# 本地读取看板 API
Invoke-RestMethod 'http://127.0.0.1:8765/api/flow-board?date=2026-11-25'
```

`flow_config.json` 可选配置交易日历：`{"calendar":{"source":"来源名称或 URL","dates":["YYYY-MM-DD"]}}`。没有独立日历时，本地导入/采集只排除周末，不声称周一至周五必为交易日。分时为 48 根预期结束时间：09:35–11:30、13:05–15:00。OHLC/成交量与成交额作合理性核验。比较此前最多 20 个完整已采集日期，历史缺分钟不作为零值。篮子权重固定为前一完整日金额；IOPV 仅认可带同时间戳和来源的 CSV 字段。单日 NAV 只另列收盘折溢价。

已联网实测候选东方财富接口：2026-11-25 默认四只 ETF 均在两次尝试后收到 `RemoteDisconnected`，因此没有发布行情；当前容器/网络路径无法确认是源端还是中间网络阻断。此前对 510300 的单次探测不构成可复现验证。数据源稳定性尚未建立，更未达到连续 5 个交易日标准。CSV 离线回退、API、SQLite 幂等存储与离线计算可用。行业相对收益和活跃市值暂不展示：尚无真实行业证券池、上一日自由流通市值权重和可核验股本披露数据，避免制造视觉上的完整性。

## 检查

```powershell
python -m unittest discover -s . -v
```

测试不访问网络，覆盖幂等重跑、证券键对账、空结果与请求失败区分、缺数不完成、异常事务回滚、检查点续跑、错误 OHLC、批量缺证券、未知证券范围和完整批次落库。

