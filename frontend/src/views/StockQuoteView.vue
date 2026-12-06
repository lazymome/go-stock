<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NConfigProvider } from 'naive-ui'
import StockLightweightKlineChart from '../components/StockLightweightKlineChart.vue'
import { GetIndexQuotes, GetStockRealTimePrice } from '../../wailsjs/go/main/App'

const route = useRoute()
const router = useRouter()
const code = computed(() => String(route.params.code || '').trim())
const name = ref(String(route.query.name || ''))
const quote = ref(null)
const indexes = ref([])
const loading = ref(false)
const quoteError = ref('')
const lastUpdated = ref(0)
const period = ref('101')
const periods = [
  { label: '1分', value: '1' }, { label: '15分', value: '15' }, { label: '30分', value: '30' },
  { label: '60分', value: '60' }, { label: '日K', value: '101' }, { label: '周K', value: '102' },
  { label: '月K', value: '103' }, { label: '季K', value: '104' }, { label: '年K', value: '106' },
]
const price = computed(() => Number(quote.value?.price) || 0)
const preClose = computed(() => Number(quote.value?.preClose) || 0)
const change = computed(() => preClose.value > 0 ? price.value - preClose.value : 0)
const percent = computed(() => Number(quote.value?.changePercent) || 0)
const positive = computed(() => change.value >= 0)
const signed = value => `${Number(value) > 0 ? '+' : ''}${Number(value).toFixed(2)}`
const formattedPrice = computed(() => price.value ? price.value.toFixed(2) : '—')
const formatStat = value => { const number = Number(value); return Number.isFinite(number) && number !== 0 ? number.toLocaleString('zh-CN', { maximumFractionDigits: 2 }) : '—' }
const updatedText = computed(() => quote.value?.receivedAt ? new Date(quote.value.receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : (lastUpdated.value ? new Date(lastUpdated.value).toLocaleTimeString('zh-CN', { hour12: false }) : '等待行情'))
let quoteTimer
let indexTimer
let requestId = 0

async function refreshQuote() {
  const currentCode = code.value
  if (!currentCode) return
  const id = ++requestId
  loading.value = !quote.value
  quoteError.value = ''
  try {
    const result = await GetStockRealTimePrice(currentCode)
    if (id !== requestId) return
    if (result?.code !== 0) throw new Error(result?.message || '暂时无法获取行情')
    quote.value = result
    if (!name.value && result.name) name.value = result.name
    lastUpdated.value = Date.now()
  } catch (error) {
    if (id === requestId) quoteError.value = error?.message || '行情加载失败'
  } finally {
    if (id === requestId) loading.value = false
  }
}
async function refreshIndexes() {
  try {
    const result = await GetIndexQuotes()
    indexes.value = Array.isArray(result) ? result : []
  } catch (error) { console.warn('指数行情加载失败', error) }
}
function openMarket(name) { router.push({ name: 'market', query: { name, stockCode: code.value } }) }
function goBack() { window.history.length > 1 ? router.back() : router.push({ name: 'stock' }) }
function focusChart() { document.querySelector('.chart-panel')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' }) }
watch(() => [route.params.code, route.query.name], ([nextCode, nextName]) => {
  name.value = String(nextName || '')
  quote.value = null
  refreshQuote()
}, { immediate: true })
onMounted(() => {
  refreshIndexes()
  quoteTimer = window.setInterval(refreshQuote, 10000)
  indexTimer = window.setInterval(refreshIndexes, 60000)
})
onBeforeUnmount(() => {
  requestId++
  window.clearInterval(quoteTimer)
  window.clearInterval(indexTimer)
})
</script>

<template>
  <main class="quote-page">
    <header class="quote-header">
      <button class="back-button" type="button" title="返回" @click="goBack">‹</button>
      <div class="identity">
        <div class="stock-title"><h1>{{ name || code || '个股看盘' }}</h1><span class="symbol-chip">{{ code || '输入股票代码' }}</span><span class="market-chip">{{ quote?.source || '行情源待确认' }}</span></div>
        <div class="quote-subtitle">{{ quote?.name || name || '单只股票行情终端' }} · 数据源时间 {{ quote?.time || '未提供' }} · 行情仅供参考，投资有风险</div>
      </div>
      <div class="headline-price" :class="positive ? 'up' : 'down'"><strong>{{ formattedPrice }}</strong><span>{{ signed(change) }}</span><span>{{ signed(percent) }}%</span></div>
      <div class="header-action"><span class="live-dot"></span><span>接收于 {{ updatedText }}</span><button type="button" @click="refreshQuote">刷新</button></div>
    </header>
    <section class="quote-stats" aria-label="行情摘要">
      <div class="stat primary-stat"><small>最新</small><b :class="positive ? 'up' : 'down'">{{ formattedPrice }}</b></div>
      <div class="stat"><small>涨跌额</small><b :class="positive ? 'up' : 'down'">{{ quote ? signed(change) : '—' }}</b></div>
      <div class="stat"><small>涨跌幅</small><b :class="positive ? 'up' : 'down'">{{ quote ? signed(percent) + '%' : '—' }}</b></div>
      <div class="stat"><small>昨收</small><b>{{ preClose ? preClose.toFixed(2) : '—' }}</b></div>
      <div class="stat"><small>今开</small><b>{{ formatStat(quote?.open) }}</b></div><div class="stat"><small>最高 / 最低</small><b>{{ formatStat(quote?.high) }} / {{ formatStat(quote?.low) }}</b></div>
      <div class="stat"><small>成交量</small><b>{{ formatStat(quote?.volume) }}</b></div><div class="stat"><small>成交额</small><b>{{ formatStat(quote?.amount) }}</b></div>
    </section>
    <section class="quote-workspace">
      <div class="chart-column">
        <div class="chart-panel">
          <div class="chart-toolbar">
            <div class="period-tabs"><button v-for="item in periods" :key="item.value" type="button" :class="{ active: period === item.value }" @click="period = item.value">{{ item.label }}</button></div>
            <div class="chart-tools"><span class="chart-hint">{{ name || code }} <i>·</i> {{ periods.find(item => item.value === period)?.label }}</span><button type="button" title="刷新" @click="refreshQuote">⟳</button><button type="button" title="全屏" @click="$event.currentTarget.closest('.chart-panel')?.classList.toggle('expanded')">⛶</button></div>
          </div>
          <div v-if="quoteError" class="quote-error"><span>{{ quoteError }}</span><button type="button" @click="refreshQuote">重试</button></div>
          <div v-else-if="!code" class="quote-empty">请从股票列表或搜索结果中选择一只股票进入看盘。</div>
          <div v-else class="quote-chart">
            <NConfigProvider :theme="null" class="quote-chart-theme">
              <StockLightweightKlineChart :key="`${code}-${period}`" :code="code" :stock-name="name" :period="period" fill-container compact :realtime-interval-ms="60000" />
            </NConfigProvider>
          </div>
        </div>
        <div class="index-strip" aria-label="主要指数行情">
          <div class="index-heading"><b>指数</b><span :title="`${indexes[0]?.source || '行情源待确认'} · 接收于 ${indexes[0]?.receivedAt ? new Date(indexes[0].receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用'}`">{{ indexes[0]?.source || '行情源待确认' }} · {{ indexes[0]?.receivedAt ? new Date(indexes[0].receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用' }}</span></div>
          <div class="index-list">
            <div v-for="item in indexes" :key="item.secu_code" class="index-item" :class="Number(item.change) >= 0 ? 'up' : 'down'"><span>{{ item.secu_name }}</span><b>{{ Number(item.last_px).toFixed(2) }}</b><small>{{ Number(item.change) >= 0 ? '+' : '' }}{{ (Number(item.change) * 100).toFixed(2) }}%</small></div>
            <div v-if="!indexes.length" class="index-placeholder">指数行情暂不可用</div>
          </div>
        </div>
      </div>
      <aside class="quote-rail">
        <button type="button" @click="openMarket('公司公告')"><span class="rail-icon">▤</span><span>资料</span></button>
        <button type="button" @click="openMarket('个股研报')"><span class="rail-icon">◷</span><span>资讯</span></button>
        <button type="button" @click="router.push({ name: 'stock' })"><span class="rail-icon">⌕</span><span>问财</span></button>
        <button type="button" class="selected" @click="focusChart"><span class="rail-icon">▥</span><span>盘口</span></button>
        <button type="button" @click="openMarket('个股资金流向')"><span class="rail-icon">↗</span><span>资金</span></button>
        <button type="button" @click="openMarket('公司公告')"><span class="rail-icon f10">F10</span><span>简况</span></button>
      </aside>
    </section>
    <footer class="quote-footer"><span><i class="live-dot"></i>行情数据按应用数据源更新</span><span>报价延迟与数据源服务状态有关</span></footer>
  </main>
</template>

<style scoped>
.quote-chart {
  overflow: hidden;
  padding: 8px;
}
.quote-chart-theme {
  height: 100%;
  min-height: 0;
}
@media (max-height: 760px) {
  .quote-page .quote-header { height: 56px; }
  .quote-page .quote-stats { display: none; }
  .quote-page .quote-workspace { padding-top: 6px; padding-bottom: 6px; }
  .quote-page .chart-toolbar { height: 34px; }
  .quote-page .quote-chart { padding: 6px; }
  .quote-page .index-strip { height: 44px; }
  .quote-page .quote-footer { height: 18px; }
}
.quote-page{height:100%;min-height:0;display:flex;flex-direction:column;overflow:hidden;background:#f5f7fa;color:#1e293b;font:13px/1.45 Inter,"Microsoft YaHei",sans-serif}.quote-header{height:72px;flex:none;display:flex;align-items:center;gap:15px;padding:0 18px;background:#fff;border-bottom:1px solid #e8ebf0}.back-button{width:30px;height:30px;border:1px solid #e5e9ef;border-radius:7px;background:#fff;color:#526174;font-size:25px;line-height:20px;cursor:pointer}.identity{flex:1;min-width:130px}.stock-title{display:flex;align-items:center;gap:8px}.stock-title h1{margin:0;font-size:19px;font-weight:700}.symbol-chip,.market-chip{padding:2px 6px;border-radius:4px;background:#f1f4f8;color:#657286;font:11px/1.5 ui-monospace,monospace}.market-chip{background:#eaf2ff;color:#3975d5;font-family:inherit}.quote-subtitle{margin-top:3px;color:#96a0ad;font-size:11px}.headline-price{display:flex;align-items:baseline;gap:12px;padding:0 20px}.headline-price strong{font-size:26px;font-weight:700;font-variant-numeric:tabular-nums}.headline-price span{font-size:14px;font-weight:600;font-variant-numeric:tabular-nums}.up{color:#ed414b!important}.down{color:#18a66a!important}.header-action{display:flex;align-items:center;gap:7px;color:#8a96a5;font-size:11px;white-space:nowrap}.header-action button{margin-left:5px;padding:5px 10px;border:1px solid #e5e9ef;border-radius:5px;background:#fff;color:#536276;cursor:pointer}.live-dot{display:inline-block;width:7px;height:7px;border-radius:50%;background:#28bc79;box-shadow:0 0 0 3px #e8f8f0}.quote-stats{display:grid;grid-template-columns:1.15fr repeat(7,1fr);flex:none;margin:10px 12px 0;padding:9px 0;background:#fff;border:1px solid #e9edf2;border-radius:7px}.stat{display:flex;flex-direction:column;gap:4px;padding:0 12px;border-right:1px solid #eff1f4}.stat:last-child{border:0}.stat small{color:#94a0af;font-size:10px}.stat b{font-size:13px;font-weight:600;font-variant-numeric:tabular-nums;white-space:nowrap}.primary-stat b{font-size:17px}.quote-workspace{display:flex;flex:1;min-height:0;gap:10px;padding:10px 12px 8px}.chart-column{display:flex;flex:1;flex-direction:column;min-width:0;min-height:0;gap:9px}.chart-panel{position:relative;display:flex;flex:1;flex-direction:column;min-height:0;overflow:hidden;background:#fff;border:1px solid #e9edf2;border-radius:7px}.chart-panel.expanded{position:fixed;z-index:10000;inset:12px;height:auto;box-shadow:0 14px 60px #12233b55}.chart-toolbar{height:40px;flex:none;display:flex;align-items:center;justify-content:space-between;padding:0 11px;border-bottom:1px solid #eef0f4}.period-tabs,.chart-tools{display:flex;align-items:center;gap:4px}.period-tabs button,.chart-tools button{height:25px;padding:0 9px;border:0;border-radius:4px;background:transparent;color:#7b8797;font-size:11px;cursor:pointer}.period-tabs button.active{background:#edf3ff;color:#3975d5;font-weight:600}.chart-tools button{font-size:17px}.chart-hint{color:#8994a3;font-size:10px}.chart-hint i{padding:0 3px;color:#ccd2db}.quote-chart{flex:1;min-height:0}.quote-error,.quote-empty{display:grid;flex:1;place-content:center;gap:9px;color:#8793a3;text-align:center}.quote-error button{justify-self:center;padding:5px 13px;border:1px solid #dce4ef;border-radius:5px;background:#fff;color:#4778c7;cursor:pointer}.index-strip{height:66px;flex:none;display:flex;align-items:center;overflow:hidden;background:#fff;border:1px solid #e9edf2;border-radius:7px}.index-heading{display:flex;flex-direction:column;justify-content:center;gap:3px;width:132px;height:100%;flex:none;padding-left:12px;border-right:1px solid #eff1f4}.index-heading b{font-size:12px}.index-heading span{font-size:9px;color:#9aa4b2}.index-list{display:flex;align-items:center;flex:1;min-width:0;height:100%;overflow:auto}.index-item{display:flex;flex:1;min-width:98px;flex-direction:column;gap:1px;padding:0 10px;border-right:1px solid #f0f2f5;white-space:nowrap}.index-item span{overflow:hidden;color:#8a96a5;font-size:9px;text-overflow:ellipsis}.index-item b{font-size:11px;font-variant-numeric:tabular-nums}.index-item small{font-size:9px}.index-placeholder{padding:10px;color:#9aa4b2;font-size:11px}.quote-rail{display:flex;width:54px;flex:none;flex-direction:column;align-items:stretch;gap:4px;padding:7px 4px;background:#fff;border:1px solid #e9edf2;border-radius:7px}.quote-rail button{display:flex;min-height:52px;flex-direction:column;align-items:center;justify-content:center;gap:4px;border:0;border-radius:5px;background:transparent;color:#6e7b8e;font-size:10px;cursor:pointer}.quote-rail button:hover,.quote-rail button.selected{background:#fff1f1;color:#e34850}.rail-icon{font-size:17px;line-height:18px}.quote-rail .f10{font-size:9px;font-weight:700}.quote-footer{height:24px;flex:none;display:flex;justify-content:space-between;align-items:center;padding:0 14px;color:#99a3b1;font-size:9px}.quote-footer .live-dot{width:6px;height:6px;margin-right:5px;box-shadow:none}@media(max-width:760px){.quote-header{gap:8px;padding:0 9px}.headline-price{gap:5px;padding:0 6px}.headline-price strong{font-size:20px}.headline-price span{font-size:11px}.header-action{font-size:0}.header-action button{font-size:10px}.quote-stats{grid-template-columns:repeat(4,1fr);row-gap:8px}.stat:nth-child(4){border:0}.quote-workspace{padding:8px}.quote-rail{width:44px}.quote-rail button{min-height:47px}.index-heading{width:54px;padding-left:8px}.index-item{min-width:84px;padding:0 7px}}
</style>
