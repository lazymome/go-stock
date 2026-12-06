<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { GetIndexQuotes, GetMarketTurnoverStats } from '../../../wailsjs/go/main/App'
const indexes = ref([])
const selected = ref('上证指数')
const selectedQuote = ref(null)
const stats = ref(null)
const loading = ref(false)
const error = ref('')
let timer
const major = ['上证指数','深证成指','创业板指','科创50','沪深300','北证50','中证1000','中证2000']
const indexAliases = { '上证指数': ['上证指数','上证综指','上证'], '深证成指': ['深证成指','深证综指'], '创业板指': ['创业板指'], '科创50': ['科创50'], '沪深300': ['沪深300'], '北证50': ['北证50'], '中证1000': ['中证1000'], '中证2000': ['中证2000'] }
const isMajor = q => major.some(n => (indexAliases[n] || [n]).includes(quoteName(q)))
const quoteName = q => q.secu_name || q.name || q.Name || ''
const quotePrice = q => Number(q.last_px ?? q.price ?? q.Price ?? 0)
const quoteChange = q => Number(q.change ?? q.changePct ?? q.ChangePercent ?? 0) * (q.secu_name ? 100 : 1)
const lastPrice = q => quotePrice(q).toFixed(2)
const percent = q => quoteChange(q).toFixed(2)
const fmt = v => !Number.isFinite(Number(v)) ? '--' : `${(Number(v) / 1e8).toFixed(0)}亿`
async function refresh() {
  loading.value = true
  try {
    const [quotes, turnover] = await Promise.all([GetIndexQuotes(), GetMarketTurnoverStats()])
    indexes.value = Array.isArray(quotes) ? quotes : []
    selectedQuote.value = indexes.value.find(q => (indexAliases[selected.value] || [selected.value]).includes(quoteName(q))) || indexes.value[0] || null
    stats.value = turnover || null
    error.value = ''
  } catch (e) { error.value = '行情暂不可用'; console.error('MarketPulse refresh:', e) }
  finally { loading.value = false }
}
onMounted(() => { refresh(); timer = setInterval(refresh, 60000) })
onBeforeUnmount(() => clearInterval(timer))
</script>
<template>
  <section class="pulse-widget">
    <div class="index-strip"><button v-for="name in major" :key="name" :class="{active:selected===name}" @click="selected=name; selectedQuote=indexes.find(q=>quoteName(q)===name) || null">{{ name }}</button></div>
    <div class="selected-index" v-if="selectedQuote"><b>{{ selected }}</b><strong>{{ quotePrice(selectedQuote).toFixed(2) }}</strong><span :class="quoteChange(selectedQuote)>=0?'rise':'fall'">{{ quoteChange(selectedQuote).toFixed(2) }}%</span><small class="quote-source">{{ selectedQuote.source || '行情源待确认' }} · 接收于 {{ selectedQuote.receivedAt ? new Date(selectedQuote.receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用' }}</small></div>
    <div class="quote-strip"><template v-for="q in indexes.filter(isMajor).slice(0,8)" :key="q.secu_code || q.name || q.Name"><div class="quote-pill" :class="quoteChange(q) >= 0 ? 'rise':'fall'"><b>{{ quoteName(q) }}</b><strong class="finance-number">{{ lastPrice(q) }}</strong><span class="finance-number">{{ percent(q) }}%</span></div></template></div>
    <div class="turnover" v-if="stats"><span>两市成交额 <b class="finance-number">{{ fmt(stats.totalBalance) }}</b></span><span>较上日 <b :class="stats.balanceChange>=0?'rise':'fall'">{{ stats.balanceChange>=0?'+':'' }}{{ fmt(stats.balanceChange) }}</b></span><span>预测全天 <b class="finance-number">{{ fmt(stats.predictedBalance) }}</b></span><span>5日均额 <b>{{ fmt(stats.avg5dBalance) }}</b></span><span>60日均额 <b>{{ fmt(stats.avg60dBalance) }}</b></span></div><span v-else class="pulse-state">{{ error || (loading?'正在读取行情…':'量能统计不可用') }}</span>
  </section>
</template>
<style scoped>
.quote-source{color:var(--text-muted);font-size:9px}
.pulse-widget{display:flex;flex-direction:column;gap:8px;min-width:0}.index-strip,.selected-index{display:flex;align-items:center;gap:7px;color:var(--text-muted);font-size:11px}.selected-index strong{color:var(--text-primary);font-variant-numeric:tabular-nums}.quote-strip{display:flex;align-items:center;gap:5px;overflow:auto;scrollbar-width:thin}.index-strip button{border:1px solid var(--border-subtle);background:var(--panel-raised);color:var(--text-secondary);border-radius:5px;padding:3px 9px;font-size:10px;white-space:nowrap;cursor:pointer}.index-strip button.active{color:var(--accent);border-color:var(--accent)}.quote-pill{min-width:105px;display:grid;grid-template-columns:1fr 1fr;gap:2px 8px;padding:5px 8px;background:var(--panel-raised);border-radius:5px}.quote-pill b{grid-column:1/-1;color:var(--text-muted);font-size:9px}.quote-pill strong,.quote-pill span{font-size:11px}.turnover{display:flex;gap:16px;overflow:auto;white-space:nowrap;color:var(--text-muted);font-size:10px}.turnover b{color:var(--text-primary);font-size:11px;margin-left:3px}.pulse-state{color:var(--text-muted);font-size:11px}
</style>

