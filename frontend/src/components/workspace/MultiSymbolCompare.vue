<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { GetStockKLineWithFallback } from '../../../wailsjs/go/main/App'
import StockLightweightKlineChart from '../StockLightweightKlineChart.vue'
import { createChartSyncBus } from '../../utils/chartSyncBus'
import { useWorkspaceStore } from '../../stores/workspace'
const store = useWorkspaceStore()
const { linkedSymbol, linkedName } = storeToRefs(store)
const props = defineProps({ darkTheme: Boolean })
const symbols = ref([{ code: 'sh000001', name: '上证指数' }, { code: '', name: '' }])
const normalized = ref([])
const loading = ref(false)
const baseline = ref(null)
const error = ref('')
const chartSymbols = computed(() => symbols.value.filter(x => clean(x.code)).slice(0, 6))
const chartRefs = new Map()
const chartSyncBus = createChartSyncBus({ throttleMs: 32 })
function setChartRef(code, instance) {
  const key = clean(code)
  if (!key) return
  if (!instance) {
    chartSyncBus.unregister(key)
    chartRefs.delete(key)
    return
  }
  if (chartRefs.get(key) === instance) return
  chartSyncBus.unregister(key)
  chartRefs.set(key, instance)
  chartSyncBus.register(key, instance)
}
onBeforeUnmount(() => {
  chartSyncBus.dispose()
  chartRefs.clear()
})
const colors = ['#4f8cff','#f0a43a','#bd72ec','#38b994','#ef6676','#42b9cf','#b2c752','#e4814e']
const clean = code => String(code || '').trim()
const addSymbol = () => { if (symbols.value.length < 8) symbols.value.push({ code: '', name: '' }) }
const removeSymbol = i => { if (symbols.value.length > 2) symbols.value.splice(i, 1) }
async function compare() {
  loading.value = true; error.value = ''
  try {
    const active = symbols.value.filter(s => clean(s.code)).slice(0, 8)
    const result = await Promise.all(active.map(async s => {
      const r = await GetStockKLineWithFallback(clean(s.code), s.name || '', '101', 300, 'qfq')
      const rows = Array.isArray(r?.data) ? r.data : []
      const base = baseline.value ? rows.find(x => String(x.date || x.day || x.time || '').startsWith(baseline.value)) : rows[0]
      const initial = Number(base?.close)
      return { ...s, source: r?.source || '', latestBarTime: r?.latestBarTime || rows.at(-1)?.day || '', receivedAt: r?.receivedAt || '', points: rows.filter(x => Number(x.close) > 0 && initial > 0).map(x => ({ time: String(x.date || x.day || x.time || '').slice(0, 10), value: (Number(x.close) / initial - 1) * 100 })) }
    }))
    normalized.value = result
    if (result.every(x => !x.points.length)) error.value = '未获取到可比较的有效历史行情；请检查代码与基准日期'
  } catch (e) { error.value = '行情获取失败，请稍后重试'; console.error('compare K-line:', e) }
  finally { loading.value = false }
}
watch(baseline, () => { if (normalized.value.length) compare() })
</script>
<template>
 <section class="compare-view">
  <header><div><b>多标的比较</b><small>归一化收益率 · 前复权日线</small></div><n-date-picker v-model:formatted-value="baseline" value-format="yyyy-MM-dd" type="date" clearable size="small" placeholder="基准日期（留空取窗口起点）"/><n-button size="small" @click="addSymbol" :disabled="symbols.length>=8">添加标的</n-button><n-button size="small" type="primary" :loading="loading" @click="compare">开始比较</n-button></header>
  <div class="compare-body"><aside><div v-for="(s,i) in symbols" :key="i" class="symbol-input"><i :style="{background:colors[i]}"/><n-input v-model:value="s.code" size="small" placeholder="代码，如 sh600519"/><n-input v-model:value="s.name" size="small" placeholder="名称（可选）"/><n-button text size="tiny" @click="removeSymbol(i)" :disabled="symbols.length<=2">移除</n-button></div><p v-if="error" class="error">{{ error }}</p><p class="hint">指数/股票均需提供后端可识别的代码。基准日期无交易记录时，该标的不会生成序列。</p></aside>
   <div class="results"><div v-if="normalized.length" class="legend"><span v-for="(s,i) in normalized" :key="i"><i :style="{background:colors[i]}"/>{{ s.name || s.code }} <b>{{ (s.points.at(-1)?.value || 0).toFixed(2) }}%</b></span></div><div class="series-list"><article v-for="(s,i) in normalized" :key="s.code" class="series-card"><div><b>{{ s.name || s.code }}</b><small>{{ s.code }}</small><small>{{ s.source || '行情源待确认' }} · K线日期 {{ s.latestBarTime || '未提供' }} · 接收于 {{ s.receivedAt ? new Date(s.receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用' }}</small></div><span :class="(s.points.at(-1)?.value||0)>=0?'rise':'fall'">{{ (s.points.at(-1)?.value||0).toFixed(2) }}%</span><div class="spark"><span v-for="(p,j) in s.points" :key="j" :style="{left:`${s.points.length<2?50:j/(s.points.length-1)*100}%`,top:`${100-(p.value-(Math.min(...s.points.map(x=>x.value))||0))/(Math.max(...s.points.map(x=>x.value))-Math.min(...s.points.map(x=>x.value))||1)*88}%`,background:colors[i]}"/></div></article><div v-if="!normalized.length" class="empty">配置标的并开始比较，按基准收盘价归一化为 0%</div></div>
    <div class="kline-grid"><div v-for="(s,i) in chartSymbols" :key="s.code" class="kline-card"><div>{{s.name||s.code}} · 日K</div><StockLightweightKlineChart :ref="el => setChartRef(s.code, el)" :code="s.code" :stock-name="s.name" :dark-theme="darkTheme" :chart-height="310" :realtime-interval-ms="0"/></div></div>
   </div>
  </div>
 </section>
</template>
<style scoped>
.compare-view{height:100%;min-height:0;display:flex;flex-direction:column;background:var(--app-bg);color:var(--text-primary)}header{height:44px;flex:none;display:flex;align-items:center;gap:8px;padding:0 8px;border-bottom:1px solid var(--border-subtle)}header>div:first-child{margin-right:auto;display:flex;align-items:baseline;gap:9px}header b{font-size:12px}header small,.hint{font-size:10px;color:var(--text-muted)}.compare-body{flex:1;min-height:0;display:grid;grid-template-columns:245px minmax(0,1fr);gap:10px;padding:10px}.compare-body aside{overflow:auto;border-right:1px solid var(--border-subtle);padding-right:9px}.symbol-input{display:grid;grid-template-columns:7px 1fr 1fr auto;align-items:center;gap:5px;margin-bottom:6px}.symbol-input>i,.legend i{width:7px;height:7px;border-radius:50%}.hint{line-height:1.5}.error{font-size:11px;color:var(--rise)}.results{min-height:0;overflow:auto}.legend{display:flex;gap:12px;flex-wrap:wrap;margin-bottom:8px}.legend span{display:flex;align-items:center;gap:5px;font-size:10px}.series-list{display:grid;grid-template-columns:repeat(auto-fit,minmax(165px,1fr));gap:7px}.series-card{background:var(--panel-bg);border:1px solid var(--border-subtle);border-radius:5px;padding:8px;display:grid;grid-template-columns:1fr auto;gap:4px;box-shadow:var(--shadow-panel)}.series-card>div:first-child{display:flex;flex-direction:column;gap:2px;font-size:11px;min-width:0}.series-card small{font-size:9px;color:var(--text-muted);overflow-wrap:anywhere}.series-card>span{font-variant-numeric:tabular-nums}.spark{position:relative;grid-column:1/-1;height:34px;background:linear-gradient(180deg,transparent 48%,var(--border-subtle) 50%,transparent 52%)}.spark span{position:absolute;width:4px;height:4px;border-radius:50%;transform:translate(-50%,-50%)}.empty{font-size:11px;color:var(--text-muted);padding:15px}.kline-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:8px;margin-top:12px}.kline-card{min-width:0;height:340px;background:var(--panel-bg);border:1px solid var(--border-subtle);padding:6px}.kline-card>div:first-child{font-size:10px;color:var(--text-muted);height:20px}.rise{color:var(--rise)}.fall{color:var(--fall)}@media(max-width:850px){.compare-body{grid-template-columns:1fr}.compare-body aside{border-right:0;border-bottom:1px solid var(--border-subtle)}}
</style>




