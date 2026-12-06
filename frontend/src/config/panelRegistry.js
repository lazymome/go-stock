import MarketPulseStrip from '../components/workspace/MarketPulseStrip.vue'
import MarketCloudMap from '../components/workspace/MarketCloudMap.vue'
import IntradayChart from '../components/workspace/IntradayChart.vue'
import MultiSymbolCompare from '../components/workspace/MultiSymbolCompare.vue'
import WatchlistPanel from '../components/workspace/WatchlistPanel.vue'
import StockDetailPanel from '../components/workspace/StockDetailPanel.vue'
import StockLightweightKlineChart from '../components/StockLightweightKlineChart.vue'
import SignalMonitorWidget from '../components/workspace/widgets/SignalMonitorWidget.vue'
import TdxUnusualWidget from '../components/workspace/widgets/TdxUnusualWidget.vue'
import SectorFundFlowWidget from '../components/workspace/widgets/SectorFundFlowWidget.vue'
import CustomTemplateWidget from '../components/workspace/custom/CustomTemplateWidget.vue'

/** Stable identifiers and defaults for panels that can be placed in a workspace. */
export const PANEL_REGISTRY = Object.freeze({
  kline: Object.freeze({ id: 'kline', title: 'K线图', description: '多周期 K 线与指标', category: '图表', component: StockLightweightKlineChart, minWidth: 360, minHeight: 260, defaultSize: { width: 680, height: 440 }, defaultParams: { period: '101' } }),
  pulse: Object.freeze({ id: 'pulse', title: '市场脉搏', description: '指数与市场行情速览', category: '市场', component: MarketPulseStrip, minWidth: 260, minHeight: 100, defaultSize: { width: 420, height: 150 }, defaultParams: {} }),
  cloud: Object.freeze({ id: 'cloud', title: '市场云图', description: '板块热度与成分股联动', category: '市场', component: MarketCloudMap, minWidth: 300, minHeight: 220, defaultSize: { width: 560, height: 360 }, defaultParams: {} }),
  intraday: Object.freeze({ id: 'intraday', title: '分时图', description: '标的分时价格、均价与成交量', category: '图表', component: IntradayChart, minWidth: 320, minHeight: 240, defaultSize: { width: 620, height: 400 }, defaultParams: {} }),
  compare: Object.freeze({ id: 'compare', title: '多股比较', description: '多标的走势对比', category: '图表', component: MultiSymbolCompare, minWidth: 380, minHeight: 260, defaultSize: { width: 700, height: 440 }, defaultParams: {} }),
  watchlist: Object.freeze({ id: 'watchlist', title: '自选列表', description: '查看、搜索和管理自选标的', category: '交易', component: WatchlistPanel, minWidth: 260, minHeight: 240, defaultSize: { width: 340, height: 420 }, defaultParams: {} }),
  signalMonitor: Object.freeze({ id: 'signalMonitor', title: '信号监控', description: '监控选股信号并联动查看标的', category: '特色工具', component: SignalMonitorWidget, minWidth: 360, minHeight: 300, defaultSize: { width: 520, height: 420 }, defaultParams: {} }),
  tdxUnusual: Object.freeze({ id: 'tdxUnusual', title: '异动电报', description: '查看通达信异动事件与活跃标的', category: '特色工具', component: TdxUnusualWidget, minWidth: 360, minHeight: 300, defaultSize: { width: 560, height: 440 }, defaultParams: {} }),
  sectorFundFlow: Object.freeze({ id: 'sectorFundFlow', title: '板块资金流向', description: '跟踪行业板块资金和成分股', category: '特色工具', component: SectorFundFlowWidget, minWidth: 340, minHeight: 280, defaultSize: { width: 520, height: 420 }, defaultParams: {} }),
  customTemplate: Object.freeze({ id: 'customTemplate', title: '自定义面板样板', description: '可复制扩展的个人看盘组件模板', category: '自定义', component: CustomTemplateWidget, minWidth: 300, minHeight: 220, defaultSize: { width: 420, height: 320 }, defaultParams: {} }),
  stockDetail: Object.freeze({ id: 'stockDetail', title: '个股详情', description: '报价、盘口与基础指标', category: '交易', component: StockDetailPanel, minWidth: 260, minHeight: 220, defaultSize: { width: 340, height: 360 }, defaultParams: {} }),
})

export const DEFAULT_PANEL_IDS = Object.freeze(['pulse', 'cloud', 'kline', 'watchlist', 'stockDetail'])
export const PANEL_REGISTRY_VERSION = 1

export function getPanelDefinition(id) {
  return PANEL_REGISTRY[id] || null
}

export function getPanelDefinitions() {
  return Object.values(PANEL_REGISTRY)
}
