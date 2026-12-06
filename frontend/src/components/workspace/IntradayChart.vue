<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ColorType, createChart, HistogramSeries, LineSeries, LineStyle } from 'lightweight-charts'
import { getMinuteLine } from '../../services/marketService'
import { toPrefixedCode } from '../../utils/symbol'

const props = defineProps({
  code: { type: String, default: '' },
  symbol: { type: String, default: '' },
  stockName: { type: String, default: '' },
  name: { type: String, default: '' },
  paneId: { type: String, default: '' },
  params: { type: Object, default: () => ({}) },
  linkGroup: { type: String, default: 'global' },
  darkTheme: { type: Boolean, default: false },
  chartHeight: { type: Number, default: 360 },
})

const host = ref(null)
const loading = ref(false)
const error = ref('')
const data = ref(null)
const points = computed(() => data.value?.items || [])
const symbolCode = computed(() => toPrefixedCode(props.code || props.symbol || props.params?.symbol || ''))
const displayName = computed(() => props.stockName || props.name || props.params?.name || symbolCode.value)
let chart
let priceSeries
let averageSeries
let volumeSeries
let resizeObserver
let requestId = 0
let disposed = false

function toChartTime(value) {
  const raw = String(value || '')
  const digits = raw.replace(/\D/g, '')
  let year, month, day, hour, minute
  if (digits.length >= 12) {
    year = Number(digits.slice(0, 4)); month = Number(digits.slice(4, 6)); day = Number(digits.slice(6, 8))
    hour = Number(digits.slice(8, 10)); minute = Number(digits.slice(10, 12))
  } else {
    const dateDigits = String(data.value?.date || '').replace(/\D/g, '')
    if (dateDigits.length >= 8) {
      year = Number(dateDigits.slice(0, 4)); month = Number(dateDigits.slice(4, 6)); day = Number(dateDigits.slice(6, 8))
    } else {
      const today = new Date(); year = today.getFullYear(); month = today.getMonth() + 1; day = today.getDate()
    }
    const match = raw.match(/(\d{1,2}):(\d{2})/)
    if (match) { hour = Number(match[1]); minute = Number(match[2]) }
    else if (digits.length >= 4) { hour = Number(digits.slice(-4, -2)); minute = Number(digits.slice(-2)) }
    else return null
  }
  if (month < 1 || month > 12 || day < 1 || day > 31 || hour < 0 || hour >= 24 || minute < 0 || minute >= 60) return null
  // Lightweight Charts intraday data requires a Unix timestamp, not a date-time string.
  return Math.floor(new Date(year, month - 1, day, hour, minute).getTime() / 1000)
}
function createInstance() {
  if (!host.value || chart || disposed) return
  const dark = props.darkTheme
  chart = createChart(host.value, {
    width: Math.max(1, host.value.clientWidth), height: Math.max(1, props.chartHeight),
    layout: { background: { type: ColorType.Solid, color: dark ? '#151922' : '#ffffff' }, textColor: dark ? '#aeb8c8' : '#667085', fontSize: 11 },
    grid: { vertLines: { color: dark ? '#252c38' : '#edf0f4' }, horzLines: { color: dark ? '#252c38' : '#edf0f4' } },
    rightPriceScale: { borderColor: dark ? '#303846' : '#e4e7ec' },
    timeScale: { borderColor: dark ? '#303846' : '#e4e7ec', timeVisible: true, secondsVisible: false, rightOffset: 2 },
    crosshair: { vertLine: { labelBackgroundColor: '#536dfe' }, horzLine: { labelBackgroundColor: '#536dfe' } },
  })
  priceSeries = chart.addSeries(LineSeries, { color: '#e5484d', lineWidth: 2, priceLineVisible: false, lastValueVisible: true, crosshairMarkerVisible: true, title: '价格' })
  averageSeries = chart.addSeries(LineSeries, { color: '#e6a23c', lineWidth: 1, priceLineVisible: false, lastValueVisible: false, crosshairMarkerVisible: false, title: '均价' })
  volumeSeries = chart.addSeries(HistogramSeries, { priceScaleId: 'volume', priceLineVisible: false, lastValueVisible: false, base: 0, title: '成交量' })
  chart.priceScale('volume').applyOptions({ scaleMargins: { top: 0.82, bottom: 0 }, borderVisible: false })
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(entries => {
      const { width, height } = entries[0]?.contentRect || {}
      if (width > 0 && height > 0) chart?.applyOptions({ width: Math.floor(width), height: Math.floor(height) })
    })
    resizeObserver.observe(host.value)
  }
}

function render() {
  if (!chart || !data.value) return
  const preClose = Number(data.value.preClose) || 0
  const price = [], average = [], volume = []
  const seen = new Set()
  for (const [index, point] of points.value.entries()) {
    const time = toChartTime(point.time, index)
    const value = Number(point.price)
    if (!time || !(value > 0)) continue
    // Lightweight Charts requires unique ascending timestamps; ignore duplicate backend samples.
    const stamp = time
    if (seen.has(stamp)) continue
    seen.add(stamp)
    const avg = Number(point.avgPrice)
    price.push({ time: stamp, value })
    if (avg > 0) average.push({ time: stamp, value: avg })
    const vol = Number(point.volume) || 0
    volume.push({ time: stamp, value: vol, color: (preClose && value >= preClose ? '#ef535080' : '#26a69a80') })
  }
  priceSeries.setData(price)
  averageSeries.setData(average)
  volumeSeries.setData(volume)
  priceSeries.applyOptions({ priceLineVisible: preClose > 0 })
  if (preClose > 0) {
    priceSeries.applyOptions({ priceLineColor: '#8992a3', priceLineStyle: LineStyle.Dashed, priceLineWidth: 1 })
    priceSeries.createPriceLine({ price: preClose, color: '#8992a3', lineWidth: 1, lineStyle: LineStyle.Dashed, axisLabelVisible: true, title: '昨收' })
  }
  chart.timeScale().fitContent()
}

async function load() {
  const id = ++requestId
  if (!symbolCode.value) { data.value = null; error.value = ''; loading.value = false; clear(); return }
  loading.value = true; error.value = ''; data.value = null; clear()
  try {
    const result = await getMinuteLine(symbolCode.value, displayName.value)
    if (disposed || id !== requestId) return
    data.value = result
    if (!result?.items?.length) error.value = '暂无分时数据，等待开盘数据或检查行情源。'
    else { await nextTick(); render() }
  } catch (cause) {
    if (disposed || id !== requestId) return
    error.value = cause?.message || '分时数据获取失败，请稍后重试。'
  } finally { if (!disposed && id === requestId) loading.value = false }
}

function clear() {
  priceSeries?.setData([]); averageSeries?.setData([]); volumeSeries?.setData([])
}
function refreshTheme() {
  if (!chart) return
  const dark = props.darkTheme
  chart.applyOptions({ layout: { background: { type: ColorType.Solid, color: dark ? '#151922' : '#ffffff' }, textColor: dark ? '#aeb8c8' : '#667085' }, grid: { vertLines: { color: dark ? '#252c38' : '#edf0f4' }, horzLines: { color: dark ? '#252c38' : '#edf0f4' } } })
}
watch([symbolCode, displayName], load)
watch(() => props.darkTheme, refreshTheme)
onMounted(() => { createInstance(); load() })
onBeforeUnmount(() => {
  disposed = true; requestId++
  resizeObserver?.disconnect(); resizeObserver = null
  chart?.remove(); chart = null; priceSeries = averageSeries = volumeSeries = null
})
</script>

<template>
  <section class="intraday-chart">
    <header class="chart-heading">
      <div><strong>{{ displayName || '分时' }}</strong><span v-if="symbolCode">{{ symbolCode }}</span></div>
      <div v-if="data?.preClose" class="legend">
        <span><i class="price-key"/>价格</span><span><i class="average-key"/>均价</span><span>昨收 {{ Number(data.preClose).toFixed(2) }}</span>
        <span v-if="data.date">交易日 {{ data.date }}</span>
        <span>{{ data.source || '行情源待确认' }} · 接收于 {{ data.receivedAt ? new Date(data.receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用' }}</span>
        <span v-if="data.latestSampleTime">最新分时点 {{ data.latestSampleTime }}</span>
      </div>
    </header>
    <div class="chart-wrap" :style="{ height: `${Math.max(180, chartHeight)}px` }">
      <div ref="host" class="chart-host" />
      <div v-if="loading" class="overlay">正在加载分时行情…</div>
      <div v-else-if="error" class="overlay status">{{ error }}</div>
    </div>
  </section>
</template>

<style scoped>
.intraday-chart{height:100%;min-height:0;display:flex;flex-direction:column;background:var(--panel-bg,#fff);color:var(--text-primary,#202938);overflow:hidden}.chart-heading{min-height:34px;flex:none;display:flex;align-items:center;justify-content:space-between;gap:8px;padding:0 8px;border-bottom:1px solid var(--border-subtle,#e7eaf0);font-size:11px}.chart-heading>div:first-child{display:flex;align-items:baseline;gap:8px;min-width:0}.chart-heading strong{font-size:12px}.chart-heading span{color:var(--text-muted,#8490a2);font-variant-numeric:tabular-nums}.legend{display:flex;gap:10px;align-items:center;flex-wrap:wrap;justify-content:flex-end}.legend span{display:inline-flex;align-items:center;gap:4px}.legend i{display:inline-block;width:10px;height:2px}.price-key{background:#e5484d}.average-key{background:#e6a23c}.chart-wrap{position:relative;flex:1;min-height:180px}.chart-host{position:absolute;inset:0}.overlay{position:absolute;inset:0;display:grid;place-items:center;background:color-mix(in srgb,var(--panel-bg,#fff) 78%,transparent);color:var(--text-muted,#8490a2);font-size:12px;pointer-events:none}.status{padding:16px;text-align:center}
</style>
