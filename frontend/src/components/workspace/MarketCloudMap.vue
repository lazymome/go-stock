<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch, nextTick } from 'vue'
import {init as initEChart, use as useECharts} from 'echarts/core'
import {TreemapChart} from 'echarts/charts'
import {TooltipComponent} from 'echarts/components'
import {CanvasRenderer} from 'echarts/renderers'
import { GetMarketCloudSnapshot } from '../../../wailsjs/go/main/App'
import { useWorkspaceStore, useSymbolLinkStore } from '../../stores/workspace'
import { followStock } from '../../services/marketService'
import { toPrefixedCode } from '../../utils/symbol'
import { useRouter } from 'vue-router'

useECharts([TreemapChart, TooltipComponent, CanvasRenderer])
const workspace = useWorkspaceStore()
const links = useSymbolLinkStore()
const router = useRouter()
const drillSector = ref(null)
const contextMenu = ref(null)
const actionError = ref('')
const chartData = computed(() => drillSector.value ? (flatten().find(item => item.code === drillSector.value.code)?.children || []) : flatten())
const breadcrumbs = computed(() => drillSector.value ? [{ name: '大盘云图', root: true }, { name: drillSector.value.name }] : [{ name: '大盘云图', root: true }])
const host = ref(null)
const loading = ref(false)
const error = ref('')
const snapshot = ref(null)
const weightBy = ref('totalMv')
const colorBy = ref('changePct')
const themeMode = ref(document.documentElement.dataset.theme || 'dark')
const scope = ref('all')
let themeObserver
let chart
let resizeObserver
let requestId = 0
const localFallback = computed(() => !!snapshot.value?.localFallback)
const weightOptions = computed(() => [
  { label: '总市值面积', value: 'totalMv', disabled: localFallback.value },
  { label: '成交额面积', value: 'amount' },
  { label: '流通市值面积', value: 'floatMv', disabled: localFallback.value },
])
const colorOptions = computed(() => [
  { label: '涨跌幅着色', value: 'changePct' },
  { label: '5分钟涨速', value: 'speed5m', disabled: localFallback.value },
  { label: '主力净流入', value: 'mainInflow', disabled: localFallback.value },
])
const scopeOptions = [
  { label: '核心市值前2000', value: 'all' },
  { label: '尽量全量A股', value: 'full' },
]
const metricLabel = computed(() => ({ changePct: '涨跌幅', speed5m: '5分钟涨速', mainInflow: '主力净流入' }[colorBy.value]))
function metricValue(item, sector = false) {
  if (!item) return null
  if (localFallback.value && (sector || colorBy.value !== 'changePct')) return null
  if (sector && colorBy.value === 'speed5m') return null
  const value = item[colorBy.value]
  return value == null || !Number.isFinite(Number(value)) ? null : Number(value)
}
function areaValue(item) {
  const value = Number(item?.[weightBy.value])
  return Number.isFinite(value) && value > 0 ? value : 0
}
function money(value) {
  const n = Number(value)
  if (!Number.isFinite(n)) return '暂无'
  if (Math.abs(n) >= 1e8) return (n / 1e8).toFixed(2) + '亿'
  if (Math.abs(n) >= 1e4) return (n / 1e4).toFixed(2) + '万'
  return n.toFixed(2) + '元'
}
function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>\"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '\"': '&quot;', "'": '&#39;' }[ch]))
}
function pct(value) {
  if (value == null || !Number.isFinite(Number(value))) return '暂无'
  const n = Number(value)
  return (n > 0 ? '+' : '') + n.toFixed(2) + '%'
}
function metricText(item) {
  const value = item?.metricValue
  if (value == null) return '暂无数据'
  return colorBy.value === 'mainInflow' ? money(value) : pct(value)
}
function flatten() {
  return (snapshot.value?.sectors || []).filter(sector => areaValue(sector) > 0).map(sector => ({
    name: sector.name, code: sector.code, value: areaValue(sector), areaValue: areaValue(sector),
    changePct: sector.changePct, amount: sector.amount, totalMv: sector.totalMv, floatMv: sector.floatMv,
    mainInflow: sector.mainInflow, upCount: sector.upCount, downCount: sector.downCount,
    stockCount: sector.stockCount, leaderName: sector.leaderName, leaderChange: sector.leaderChange,
    metricValue: metricValue(sector, true),
    children: (sector.children || []).filter(stock => areaValue(stock) > 0).map(stock => ({
      name: stock.name, code: stock.code, rawCode: stock.rawCode, symbol: stock.code,
      value: areaValue(stock), areaValue: areaValue(stock), price: stock.price, changePct: stock.changePct,
      amount: stock.amount, totalMv: stock.totalMv, floatMv: stock.floatMv, mainInflow: stock.mainInflow,
      turnoverRate: stock.turnoverRate, metricValue: metricValue(stock),
    })),
  }))
}
function color(value, scale) {
  if (value == null) return 'rgba(120,132,148,.48)'
  const magnitude = Math.min(Math.abs(value) / Math.max(scale, 0.0001), 1)
  const alpha = 0.34 + magnitude * 0.66
  if (value > 0) return 'rgba(229,57,68,' + alpha + ')'
  if (value < 0) return 'rgba(0,150,112,' + alpha + ')'
  return 'rgba(120,132,148,.48)'
}
function render() {
  if (!host.value) return
  chart ||= initEChart(host.value, undefined, { renderer: 'canvas' })
  const dark = themeMode.value !== 'light'
  const textColor = dark ? '#f4f6f8' : '#202733'
  const borderColor = dark ? '#121720' : '#f7f9fc'
  const data = chartData.value
  const values = data.flatMap(sector => [sector.metricValue, ...(sector.children || []).map(stock => stock.metricValue)])
    .filter(value => value != null && Number.isFinite(value)).map(Math.abs)
  const scale = colorBy.value === 'changePct' ? 8 : colorBy.value === 'speed5m' ? 3 : Math.max(...values, 1)
  for (const sector of data) {
    sector.itemStyle = { color: color(sector.metricValue, scale) }
    for (const stock of sector.children || []) stock.itemStyle = { color: color(stock.metricValue, scale) }
  }
  chart.setOption({
    tooltip: { formatter: p => {
      const d = p.data || {}
      const area = weightBy.value === 'amount' ? money(d.amount) : weightBy.value === 'floatMv' ? money(d.floatMv) : money(d.totalMv)
      const lines = ['<b>' + escapeHtml(d.name || p.name) + '</b>', '面积指标：' + area]
      if (d.symbol) lines.push('现价：' + Number(d.price || 0).toFixed(2), '涨跌幅：' + pct(d.changePct), '成交额：' + money(d.amount), '换手率：' + pct(d.turnoverRate))
      else {
        lines.push(metricLabel.value + '：' + metricText(d), '成分股：' + (d.stockCount || d.children?.length || 0) + '只', '上涨 / 下跌：' + (d.upCount || 0) + ' / ' + (d.downCount || 0) + '只')
        if (d.leaderName) lines.push('领涨：' + escapeHtml(d.leaderName) + ' ' + pct(d.leaderChange))
      }
      return lines.join('<br/>')
    } },
    series: [{
      type: 'treemap', data, roam: true, nodeClick: 'zoomToNode',
      breadcrumb: { show: true, height: 24, itemStyle: { color: 'transparent' } },
      label: { show: true, formatter: p => p.name + '\n' + metricText(p.data), color: textColor, fontSize: 11, overflow: 'truncate' },
      upperLabel: { show: true, height: 22, color: textColor },
      itemStyle: { borderColor: borderColor, borderWidth: 1, gapWidth: 2 },
      levels: [
        { itemStyle: { borderWidth: 0, gapWidth: 3 } },
        { itemStyle: { borderWidth: 2, gapWidth: 2, borderColor } },
        { itemStyle: { borderWidth: 1, gapWidth: 1, borderColor: dark ? 'rgba(10,14,20,.65)' : 'rgba(255,255,255,.8)' } },
      ],
    }],
  }, true)
  chart.off('click')
  chart.on('click', p => {
    if (!p.data?.symbol) return
    publishSymbol(p.data)
  })
  chart.off('dblclick')
  chart.on('dblclick', p => {
    if (p.data?.symbol) return
    const sector = flatten().find(item => item.code === p.data?.code)
    if (sector) { drillSector.value = { code: sector.code, name: sector.name }; render() }
  })
  chart.off('contextmenu')
  chart.on('contextmenu', p => {
    const ev = p.event?.event
    ev?.preventDefault?.()
    if (!p.data?.symbol || !ev) return
    contextMenu.value = { item: p.data, x: ev.offsetX, y: ev.offsetY }
  })
}
function publishSymbol(item) {
  const quote = { symbol: toPrefixedCode(item.symbol || item.code), name: item.name }
  workspace.setSymbol(quote, props.linkGroup || workspace.linkGroup)
  links.publish(props.linkGroup || workspace.linkGroup, quote, props.paneId || 'market-cloud')
}
function closeMenu() { contextMenu.value = null }
async function addToWatchlist() {
  const item = contextMenu.value?.item
  if (!item) return
  try { await followStock(item.symbol || item.code); actionError.value = `${item.name} 已加入自选` }
  catch (e) { actionError.value = e?.message || '加入自选失败' }
  closeMenu()
}
function openTerminal() {
  const item = contextMenu.value?.item
  if (!item) return
  publishSymbol(item)
  closeMenu()
  router.push({ name: 'marketTerminal', query: { symbol: toPrefixedCode(item.symbol || item.code), name: item.name } })
}
const displayedStockCount = computed(() => flatten().reduce((sum, sector) => sum + (sector.children || []).length, 0))
const unplottedStockCount = computed(() => Math.max(0, Number(snapshot.value?.totalStocks || 0) - displayedStockCount.value))
const emptyMessage = computed(() => error.value || (snapshot.value && !flatten().length ? '暂无有效' + (weightBy.value === 'amount' ? '成交额' : weightBy.value === 'floatMv' ? '流通市值' : '总市值') + '数据' : ''))
const scopeLabel = computed(() => scope.value === 'all' ? '核心市值范围' : '全量范围（受数据源分页限制）')
const statusText = computed(() => {
  const s = snapshot.value
  if (!s) return ''
  if (s.localFallback) return (s.source || '本地缓存') + ' · ' + (s.totalStocks || 0) + '只，覆盖范围未核验'
  const coverage = s.coverageKnown ? '覆盖 ' + (s.totalStocks || 0) + ' / ' + (s.providerTotal || 0) + '只（' + Number(s.coveragePct || 0).toFixed(1) + '%）' : '返回 ' + (s.totalStocks || 0) + '只'
  const flags = [s.limited ? '范围受限' : '', s.partial ? '数据不完整' : '', s.stale ? '上次成功快照' : ''].filter(Boolean)
  return (s.source || '行情源') + ' · ' + coverage + (flags.length ? ' · ' + flags.join(' · ') : '')
})
async function load() {
  const id = ++requestId
  loading.value = true
  error.value = ''
  try {
    const wasLocalFallback = localFallback.value
    const result = await GetMarketCloudSnapshot(scope.value)
    if (id !== requestId) return
    snapshot.value = result
    if (localFallback.value) { weightBy.value = 'amount'; colorBy.value = 'changePct' }
    else if (wasLocalFallback && weightBy.value === 'amount') weightBy.value = 'totalMv'
    if (!result?.sectors?.length) error.value = '暂无云图数据；请检查网络或行情源状态'
    await nextTick()
    render()
  } catch (e) {
    if (id !== requestId) return
    error.value = '云图数据暂不可用；请检查网络或稍后重试'
    console.error('MarketCloudSnapshot:', e)
  } finally {
    if (id === requestId) loading.value = false
  }
}
watch([weightBy, colorBy], render)
watch(scope, load)
watch(drillSector, () => nextTick(render))
onMounted(() => window.addEventListener('click', closeMenu))
onMounted(() => {
  themeObserver = new MutationObserver(() => {
    themeMode.value = document.documentElement.dataset.theme || 'dark'
    if (chart) { chart.dispose(); chart = null; render() }
  })
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  load()
  resizeObserver = new ResizeObserver(() => chart?.resize())
  if (host.value) resizeObserver.observe(host.value)
})
onBeforeUnmount(() => {
  window.removeEventListener('click', closeMenu)
  requestId++
  themeObserver?.disconnect()
  resizeObserver?.disconnect()
  chart?.dispose()
  chart = null
})
</script>
<template>
  <section class="cloud-widget" :data-theme="themeMode">
    <header class="widget-controls">
      <span class="widget-title">大盘云图</span>
      <n-select v-model:value="scope" size="tiny" :options="scopeOptions" style="width:132px"/>
      <n-select v-model:value="weightBy" size="tiny" :options="weightOptions" style="width:112px"/>
      <n-select v-model:value="colorBy" size="tiny" :options="colorOptions" style="width:112px"/>
      <n-button size="tiny" quaternary :disabled="loading" @click="load">{{ loading ? '加载中' : '刷新' }}</n-button>
    </header>
    <div v-if="localFallback" class="cloud-notice">本地行情缓存不含市值、涨速和资金流；当前改用成交额表示面积，板块涨跌不补造</div>
    <nav class="breadcrumbs" aria-label="云图层级"><button v-for="(crumb, index) in breadcrumbs" :key="index" :disabled="index === breadcrumbs.length - 1" @click="drillSector = null; render()">{{ crumb.name }}</button></nav><div ref="host" class="cloud-chart" v-loading="loading"><div v-if="contextMenu" class="cloud-context-menu" :style="{ left: contextMenu.x + 'px', top: contextMenu.y + 'px' }" @click.stop><strong>{{ contextMenu.item.name }}</strong><button @click="addToWatchlist">加入自选</button><button @click="openTerminal">打开单股终端</button><button @click="closeMenu">取消</button></div></div><div v-if="actionError" class="cloud-action-status" @click="actionError = ''">{{ actionError }} ×</div>
    <div v-if="emptyMessage" class="widget-empty">{{ emptyMessage }}</div>
    <footer v-if="snapshot" class="cloud-foot">
      <span>展示 {{ displayedStockCount }} / {{ snapshot.totalStocks || 0 }}只 · 上涨 {{ snapshot.upTotal || 0 }} · 下跌 {{ snapshot.downTotal || 0 }} · 平盘 {{ snapshot.flatTotal || 0 }}<template v-if="unplottedStockCount"> · {{ unplottedStockCount }}只缺少面积数据未绘</template></span>
      <span :title="statusText">{{ scopeLabel }} · {{ statusText }} · 更新时间 {{ snapshot.updatedAt || '未知' }} · 点击个股联动</span>
    </footer>
  </section>
</template>
<style scoped>
.cloud-notice{flex:none;color:var(--text-muted);font-size:10px;line-height:1.5;padding:2px 0}
.cloud-widget{height:100%;min-height:180px;display:flex;flex-direction:column;position:relative}.widget-controls{height:34px;display:flex;align-items:center;gap:6px;flex:none}.widget-title{font-size:12px;font-weight:650;margin-right:auto;color:var(--text-primary)}.breadcrumbs{height:22px;display:flex;gap:4px;align-items:center;flex:none}.breadcrumbs button{border:0;background:transparent;color:var(--text-muted);font-size:10px;cursor:pointer}.breadcrumbs button:disabled{color:var(--text-primary);cursor:default}.cloud-chart{flex:1;min-height:100px;position:relative}.cloud-context-menu{position:absolute;z-index:8;display:flex;flex-direction:column;min-width:140px;padding:5px;background:var(--panel-raised,#202630);border:1px solid var(--border-subtle,#303744);border-radius:5px;box-shadow:0 6px 20px #0006}.cloud-context-menu strong{padding:6px 8px}.cloud-context-menu button{padding:7px 8px;text-align:left;border:0;background:transparent;color:var(--text-primary);cursor:pointer}.cloud-context-menu button:hover{background:var(--panel-hover,#29313d)}.cloud-action-status{position:absolute;right:6px;bottom:25px;z-index:9;padding:5px 8px;background:var(--panel-raised,#202630);cursor:pointer}.widget-empty{position:absolute;inset:50px 0 24px;display:grid;place-items:center;color:var(--text-muted);pointer-events:none}.cloud-foot{font-size:10px;color:var(--text-muted);height:22px;display:flex;align-items:center;justify-content:space-between;gap:8px;white-space:nowrap;overflow:hidden}.cloud-foot>span{overflow:hidden;text-overflow:ellipsis}
</style>
