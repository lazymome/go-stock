<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NConfigProvider } from 'naive-ui'
import { Camera, Maximize2, RefreshCw, SlidersHorizontal, Radio, CandlestickChart, Newspaper, LayoutGrid, Settings, Eye, ArrowLeftRight, Crosshair, MoveUpRight, Minus, Ruler, Undo2, Trash2 } from 'lucide-vue-next'
import html2canvas from 'html2canvas'
import StockLightweightKlineChart from '../components/StockLightweightKlineChart.vue'
import IntradayChart from '../components/workspace/IntradayChart.vue'
import WatchlistPanel from '../components/workspace/WatchlistPanel.vue'
import StockDetailPanel from '../components/workspace/StockDetailPanel.vue'
import { GetStockRealTimePrice } from '../../wailsjs/go/main/App'
import { normalizePureCode, toExchangeSuffix, toPrefixedCode } from '../utils/symbol'

const route = useRoute()
const router = useRouter()
const code = ref(toPrefixedCode(route.params.code || route.query.code || '000791'))
const name = ref(String(route.query.name || ''))
const period = ref('101')
const periodOptions = [{ label: '分时', value: '1' }, { label: '15分', value: '15' }, { label: '30分', value: '30' }, { label: '60分', value: '60' }, { label: '日K', value: '101' }, { label: '周K', value: '102' }, { label: '月K', value: '103' }]
const indicators = ref(['MA', 'MACD', 'KDJ'])
const quote = ref(null), quoteBusy = ref(false), message = ref(''), updatedAt = ref('—')
const isFullscreen = ref(false), pageRef = ref(null), chartRef = ref(null), chartToolsOpen = ref(false)
const chartKey = computed(() => `${code.value}:${period.value}`)
const currentName = computed(() => name.value || quote.value?.name || normalizePureCode(code.value) || code.value)
const marketCode = computed(() => toExchangeSuffix(code.value))
const lastPrice = computed(() => Number(quote.value?.price) || 0)
const delta = computed(() => Number(quote.value?.preClose) ? lastPrice.value - Number(quote.value.preClose) : Number(quote.value?.change) || 0)
const changePct = computed(() => Number(quote.value?.changePercent) || 0)
const colorClass = value => Number(value) >= 0 ? 'rise' : 'fall'
function showChartTools() { chartToolsOpen.value = !chartToolsOpen.value; chartRef.value?.setTerminalSidebarVisible?.(chartToolsOpen.value) }
function activateDrawingTool(key) { chartRef.value?.terminalDrawingTool?.(key) }
function toggleMeasure() { chartRef.value?.terminalMeasure?.() }
let quoteToken = 0
async function loadQuote() {
  const token = ++quoteToken
  quoteBusy.value = true
  try {
    const result = await GetStockRealTimePrice(toExchangeSuffix(code.value))
    if (token !== quoteToken) return
    if (result?.code === 0) { quote.value = result; name.value = result.name || name.value; updatedAt.value = result.receivedAt ? new Date(result.receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用'; message.value = '' }
    else message.value = result?.message || '实时行情暂不可用。'
  } catch (error) { if (token === quoteToken) message.value = error?.message || '实时行情暂不可用。' }
  finally { if (token === quoteToken) quoteBusy.value = false }
}
function selectStock(stock) {
  const symbol = stock.symbol || stock.tsCode || stock.StockCode || stock.stockCode || stock.code
  if (!symbol) return
  code.value = toPrefixedCode(symbol); name.value = stock.name || stock.Name || ''; quote.value = null
  loadQuote()
}
function toggleIndicator(label) {
  const i = indicators.value.indexOf(label)
  if (i >= 0) indicators.value.splice(i, 1); else indicators.value.push(label)
  localStorage.setItem('market-terminal-indicators', JSON.stringify(indicators.value))
  nextTick(() => chartRef.value?.setIndicatorVisible?.(label, indicators.value.includes(label)))
}
async function saveScreenshot() {
  if (!pageRef.value) return
  try { const canvas = await html2canvas(pageRef.value, { backgroundColor: '#0e1117', scale: 2, useCORS: true, logging: false }); const link = document.createElement('a'); link.download = `market-terminal-${normalizePureCode(code.value)}-${new Date().toISOString().replace(/[:.]/g, '-')}.png`; link.href = canvas.toDataURL('image/png'); link.click() }
  catch (error) { message.value = `截图导出失败：${error?.message || error}` }
}
async function toggleFullscreen() {
  try { if (!document.fullscreenElement) await pageRef.value?.requestFullscreen?.(); else await document.exitFullscreen() }
  catch (error) { message.value = `全屏切换失败：${error?.message || error}` }
}
function handleFullscreenChange() { isFullscreen.value = Boolean(document.fullscreenElement) }
watch(() => route.params.code, value => { if (value) { code.value = toPrefixedCode(value); loadQuote() } })
watch(chartKey, async () => { await nextTick(); for (const label of ['MA', 'EMA', 'BOLL', 'MACD', 'KDJ']) chartRef.value?.setIndicatorVisible?.(label, indicators.value.includes(label)) })
onMounted(() => { try { const saved = JSON.parse(localStorage.getItem('market-terminal-indicators') || 'null'); if (Array.isArray(saved)) indicators.value = saved } catch { /* defaults */ }; loadQuote(); window.addEventListener('fullscreenchange', handleFullscreenChange) })
onBeforeUnmount(() => { quoteToken++; window.removeEventListener('fullscreenchange', handleFullscreenChange) })
</script>

<template>
  <main ref="pageRef" class="market-terminal modern-terminal" :class="{ 'is-fullscreen': isFullscreen }">
    <aside class="tool-rail" aria-label="图表工具栏">
      <button class="tool active" title="行情终端"><Eye /></button><button class="tool" title="十字光标/指标面板" @click="showChartTools"><Crosshair /></button>
      <button class="tool" title="趋势线（点击图表两点绘制）" @click="activateDrawingTool('trendline')"><MoveUpRight /></button><button class="tool" title="水平线（点击图表放置）" @click="activateDrawingTool('hline')"><Minus /></button>
      <button class="tool" title="画框测量" @click="toggleMeasure"><Ruler /></button><button class="tool" title="撤销标注" @click="chartRef?.terminalUndoDrawing?.()"><Undo2 /></button><button class="tool" title="清除标注" @click="chartRef?.terminalClearDrawings?.()"><Trash2 /></button><button class="tool" title="指标工具栏" @click="showChartTools"><SlidersHorizontal /></button>
      <span class="rail-spacer"></span><button class="tool" title="工作台" @click="router.push({ name: 'workspace' })"><LayoutGrid /></button><button class="tool" title="自选盯盘" @click="router.push({ name: 'stock' })"><ArrowLeftRight /></button><button class="tool" title="设置" @click="router.push({ name: 'settings' })"><Settings /></button>
    </aside>
    <section class="terminal-main">
      <header class="topbar"><div class="stock-identity"><strong>{{ currentName }}</strong><span>{{ marketCode }}</span><b :class="colorClass(delta)">{{ lastPrice.toFixed(2) }} {{ delta >= 0 ? '+' : '' }}{{ delta.toFixed(2) }} ({{ changePct.toFixed(2) }}%)</b></div>
        <div class="period-tabs"><button v-for="option in periodOptions" :key="option.value" :class="{ selected: period === option.value }" @click="period = option.value">{{ option.label }}</button></div>
        <div class="indicator-tabs"><button v-for="indicator in ['MA','EMA','BOLL','MACD','KDJ']" :key="indicator" :class="{ selected: indicators.includes(indicator) }" @click="toggleIndicator(indicator)">{{ indicator }}</button></div>
        <button class="top-action" title="刷新行情" :disabled="quoteBusy" @click="loadQuote"><RefreshCw :size="14"/></button><button class="top-action" title="截图" @click="saveScreenshot"><Camera :size="15"/></button><button class="top-action" title="全屏" @click="toggleFullscreen"><Maximize2 :size="14"/></button>
      </header>
      <div v-if="message" class="status-message">{{ message }}</div>
      <div class="terminal-body"><section class="chart-area">
        <div class="chart-meta"><div><strong>{{ currentName }}</strong><span>({{ marketCode }})</span></div><div class="ohlc"><span>开 {{ quote?.open ?? '—' }}</span><span>高 {{ quote?.high ?? '—' }}</span><span>低 {{ quote?.low ?? '—' }}</span><span>昨收 {{ quote?.preClose ?? '—' }}</span></div></div>
        <div class="chart-host" :class="{ 'chart-tools-open': chartToolsOpen }">
          <IntradayChart v-if="period === '1'" :key="chartKey" :symbol="code" :stock-name="currentName" :dark-theme="true" />
          <NConfigProvider v-else class="chart-provider" :theme="null"><StockLightweightKlineChart ref="chartRef" :key="chartKey" :code="marketCode" :stock-name="currentName" :period="period" dark-theme compact fill-container :realtime-interval-ms="60000" /></NConfigProvider>
        </div>
        <footer class="chart-footer"><span class="market-time">{{ quote?.source || '行情源待确认' }} · 数据时间 {{ quote?.time || '未提供' }} · 本机接收 {{ updatedAt }} · UTC+8 <b>{{ quoteBusy ? '更新中' : '行情' }}</b></span></footer>
      </section><aside class="right-panel"><WatchlistPanel @select="selectStock"/><StockDetailPanel class="detail-component" :symbol="code" :name="currentName" pane-id="single-stock-terminal-detail"/><div class="side-tools"><button @click="router.push({ name: 'market' })"><Newspaper :size="14"/>公告/市场</button><button @click="router.push({ name: 'market' })"><Radio :size="14"/>资金</button><button @click="router.push({ name: 'market' })"><CandlestickChart :size="14"/>盘口</button></div></aside></div>
    </section>
  </main>
</template>

<style>
.market-terminal{height:100%;min-height:0;width:100%;display:flex;overflow:hidden;background:#0e1117;color:#d8dce5;font:12px/1.4 Inter,"Microsoft YaHei",sans-serif;--line:#292c35;--sub:#87909f;--blue:#2378ee}.market-terminal *{box-sizing:border-box}.tool-rail{width:48px;flex:none;display:flex;flex-direction:column;align-items:center;gap:5px;padding:8px 5px;background:#191b23;border-right:1px solid #292c35}.tool{width:36px;height:36px;border:0;border-radius:7px;background:transparent;color:#7f8999;display:grid;place-items:center;cursor:pointer}.tool svg{width:17px;height:17px}.tool:hover,.tool.active{background:#173660;color:#51a0ff}.rail-spacer{flex:1}.terminal-main{flex:1;min-width:0;min-height:0;display:flex;flex-direction:column}.topbar{height:37px;flex:none;display:flex;align-items:center;gap:7px;padding:0 10px;background:#191b23;border-bottom:1px solid var(--line);overflow:hidden}.search-box{height:26px;width:195px;flex:none;display:flex;align-items:center;gap:6px;padding:0 7px;border:1px solid #303440;border-radius:4px;color:#8b95a4}.search-box input{width:75px;min-width:0;border:0;outline:0;background:transparent;color:#dce0e9;font-size:12px}.search-box button{margin-left:auto;border:0;border-left:1px solid #303440;background:none;color:#bdc6d3;font:11px monospace;cursor:pointer}.top-separator{height:20px;border-left:1px solid #303440}.period-tabs,.indicator-tabs{display:flex;align-items:center;gap:2px}.period-tabs button,.indicator-tabs button,.top-action{height:26px;min-width:29px;padding:0 7px;border:0;border-radius:3px;background:transparent;color:#a6adba;font-size:11px;cursor:pointer}.period-tabs button.selected,.period-tabs button:hover,.indicator-tabs button.selected{background:#292d37;color:#fff}.indicator-tabs{margin-left:auto;border-left:1px solid #303440;padding-left:7px}.top-action{min-width:27px;display:grid;place-items:center}.top-action:hover{background:#2a2e39;color:#fff}.terminal-body{display:flex;flex:1;min-height:0}.chart-area{flex:1;min-width:0;min-height:0;display:flex;flex-direction:column;background:#0e1117}.chart-meta{height:39px;flex:none;display:flex;align-items:center;justify-content:space-between;padding:3px 13px;color:#c6ccd6}.chart-meta>div:first-child{display:flex;align-items:center;gap:7px}.chart-meta strong{font-size:13px}.chart-meta span{color:#9ca4b2}.chart-meta b{font-size:10px;font-weight:500}.chart-meta .rise,.rise{color:#18b26b!important}.chart-meta .fall,.fall{color:#ef5350!important}.ohlc{display:flex;gap:10px;font-size:10px}.ohlc span{color:#8c95a2}.status-message{flex:none;padding:4px 12px;background:#322617;color:#edc66b;font-size:10px}.chart-host{flex:1;min-height:0;overflow:hidden}.chart-provider{display:block;height:100%;min-height:0}.chart-host .lw-kline-root{height:100%!important;background:#0e1117!important}.chart-host:not(.chart-tools-open) .lw-kline-sidebar{display:none!important}.chart-host .lw-kline-controls,.chart-host .lw-kline-crosshair-strip,.chart-host .lw-kline-signal-summary{display:none!important}.chart-host .lw-kline-body{height:100%;min-height:0}.chart-host .lw-kline-main{min-width:0}.chart-footer{height:31px;flex:none;display:flex;align-items:center;justify-content:space-between;padding:0 12px;border-top:1px solid #252832;background:#171a21}.range-tabs{display:flex;gap:6px}.range-tabs button{border:0;background:none;color:#aab1bd;font-size:10px;cursor:pointer}.range-tabs button:hover{color:#fff}.market-time{font-size:10px;color:#8993a2}.market-time b{color:#45a0ff;font-weight:500}.right-panel{width:292px;flex:none;display:flex;flex-direction:column;min-height:0;background:#191b23;border-left:1px solid var(--line)}.panel-heading{height:34px;flex:none;display:flex;align-items:center;gap:6px;padding:0 10px;border-bottom:1px solid var(--line);color:#d6dbe4}.panel-heading strong{font-size:11px}.panel-heading button{margin-left:auto;border:0;background:none;color:#8892a1;cursor:pointer}.panel-heading button+button{margin-left:0}.watch-head{height:26px;flex:none;display:grid;grid-template-columns:1fr 63px 69px;align-items:center;padding:0 9px;color:#828b9a;font-size:9px}.watch-head span:not(:first-child){text-align:right}.watch-row{height:32px;flex:none;display:grid;grid-template-columns:1fr 63px 69px;align-items:center;padding:0 9px;border:0;border-top:1px solid #232630;background:transparent;color:#c8ced8;text-align:left;cursor:pointer}.watch-row:hover,.watch-row.chosen{background:#242833}.watch-row strong,.watch-row em{text-align:right;font-size:10px;font-weight:500;font-style:normal;font-variant-numeric:tabular-nums}.stock-name{min-width:0;display:grid;grid-template-columns:17px 1fr;align-items:center}.stock-name i{grid-row:span 2;color:#4089e8;font-style:normal}.stock-name b{overflow:hidden;font-size:10px;font-weight:500;text-overflow:ellipsis;white-space:nowrap}.stock-name small{font-size:8px;color:#7d8797}.watch-empty{padding:24px 10px;color:#9099a7;text-align:center;font-size:11px}.watch-empty button{margin-top:10px;border:1px solid #394252;border-radius:3px;background:#252b36;color:#b7c9e4;padding:5px 8px;cursor:pointer}.details-panel{margin-top:auto;min-height:200px;border-top:4px solid #11131a;background:#1c1f28}.details-panel .panel-heading{height:33px}.identity-row{display:flex;align-items:center;gap:8px;padding:12px 10px 9px}.stock-mark{width:25px;height:25px;border-radius:5px;display:grid;place-items:center;background:#273c5a;color:#74b6ff}.identity-row>div{display:flex;flex:1;min-width:0;flex-direction:column;gap:2px}.identity-row>div b{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.identity-row small{color:#8993a2;font-size:9px}.identity-row>strong{font-size:15px}.identity-row>strong small{margin-left:3px}.quote-line{display:grid;grid-template-columns:1fr 1fr 1fr 1fr;gap:4px;padding:4px 10px;color:#8e98a7;font-size:9px}.quote-line b{color:#cbd1dc;font-size:9px;font-weight:500;text-align:right}.quote-line b:nth-child(2){text-align:left}.detail-grid{display:grid;grid-template-columns:1fr 1fr;gap:0 12px;padding:0 10px}.detail-cell{display:flex;justify-content:space-between;gap:4px;padding:4px 0;border-bottom:1px solid #252832;color:#8e98a7;font-size:9px}.detail-cell b{color:#cbd1dc;font-size:9px;font-weight:500;text-align:right;font-variant-numeric:tabular-nums}.detail-cell b.rise{color:#18b26b!important}.detail-cell b.fall{color:#ef5350!important}.detail-meta{display:flex;justify-content:space-between;padding:6px 10px 0;color:#8e98a7;font-size:9px}.detail-meta b{color:#cbd1dc;font-weight:500}.disclaimer{padding:7px 10px;color:#727c8a;font-size:9px}.side-tools{display:flex;justify-content:space-around;padding:8px;border-top:1px solid var(--line)}.side-tools button{display:flex;align-items:center;gap:4px;border:0;background:none;color:#a3adba;font-size:9px;cursor:pointer}.is-fullscreen{position:fixed!important;inset:0!important;z-index:99999;width:100vw!important;height:100vh!important;min-height:100vh!important}.market-terminal:fullscreen{width:100vw;height:100vh;min-height:100vh;background:#0e1117}.market-terminal.is-fullscreen .terminal-main,.market-terminal.is-fullscreen .terminal-body,.market-terminal.is-fullscreen .chart-area,.market-terminal.is-fullscreen .chart-host,.market-terminal.is-fullscreen .chart-provider{height:100%;min-height:0}.market-terminal.is-fullscreen .chart-host{flex:1 1 0}.market-terminal.is-fullscreen .chart-provider,.market-terminal.is-fullscreen .chart-provider>.lw-kline-root{height:100%!important;min-height:0}.market-terminal.is-fullscreen .lw-kline-body,.market-terminal.is-fullscreen .lw-kline-main,.market-terminal.is-fullscreen .lw-kline-chart-wrap{height:100%;min-height:0}.market-terminal.is-fullscreen .lw-kline-chart-wrap{flex:1 1 0}@media(max-height:700px){.right-panel{overflow-y:auto}.details-panel{margin-top:8px}.chart-host{min-height:0}.market-terminal.is-fullscreen .chart-host{min-height:0}}@media(max-width:900px){.right-panel{width:245px}.indicator-tabs{display:none}.chart-meta{align-items:flex-start;flex-direction:column;justify-content:center;gap:1px}.ohlc{gap:6px}}@media(max-width:650px){.tool-rail{width:38px}.right-panel{width:190px}.watch-head,.watch-row{grid-template-columns:1fr 50px 55px}.search-box{width:145px}.period-tabs{overflow:auto}.chart-footer{padding:0 5px}.range-tabs{gap:0}}
</style>








