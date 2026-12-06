<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { LINK_GROUPS, useSymbolLinkStore, useWorkspaceStore } from '../../stores/workspace'
import { followStock, getQuote, getWatchlist, unfollowStock } from '../../services/marketService'
import { createLatestRequestGuard } from '../../services/marketService'
import { inferMarket, toPrefixedCode } from '../../utils/symbol'

const props = defineProps({
  symbol: { type: String, default: '' },
  name: { type: String, default: '' },
  paneId: { type: String, default: 'stock-detail' },
  linkGroup: { type: String, default: '' },
})

const workspace = useWorkspaceStore()
const linkStore = useSymbolLinkStore()
const requestGuard = createLatestRequestGuard()
const quote = ref(null)
const loading = ref(false)
const error = ref('')
const followed = ref(false)
const followBusy = ref(false)
const group = ref(props.linkGroup || workspace.linkGroup)
let refreshTimer

const activeSymbol = computed(() => toPrefixedCode(props.symbol || workspace.linkedSymbol))
const activeName = computed(() => props.name || workspace.linkedName || activeSymbol.value)
const changeTone = computed(() => Number(quote.value?.changeAmount || 0) > 0 ? 'up' : Number(quote.value?.changeAmount || 0) < 0 ? 'down' : 'flat')
const details = computed(() => {
  const q = quote.value || {}
  const range = q.high > 0 && q.low > 0 && q.preClose > 0 ? ((q.high - q.low) / q.preClose) * 100 : null
  return [
    ['今开', q.open, 'price'], ['昨收', q.preClose, 'price'], ['最高', q.high, 'price'], ['最低', q.low, 'price'],
    ['成交量', q.volume, 'large'], ['成交额', q.amount, 'large'], ['振幅', range, 'percent'], ['换手率', q.turnoverRate, 'percent'], ['市盈率', q.pe, 'ratio'],
  ]
})

function format(value, type) {
  if (value === null || value === undefined || value === '' || !Number.isFinite(Number(value)) || Number(value) === 0) return '--'
  const n = Number(value)
  if (type === 'large') return n >= 1e8 ? `${(n / 1e8).toFixed(2)}亿` : n >= 1e4 ? `${(n / 1e4).toFixed(2)}万` : n.toLocaleString('zh-CN', { maximumFractionDigits: 2 })
  if (type === 'percent') return `${n.toFixed(2)}%`
  if (type === 'ratio') return n.toFixed(2)
  return n.toFixed(2)
}

async function checkFollowed(code) {
  try {
    const rows = await getWatchlist()
    followed.value = Array.isArray(rows) && rows.some((item) => toPrefixedCode(item.ts_code || item.symbol || item.code) === code)
  } catch { followed.value = false }
}

async function loadQuote() {
  const code = activeSymbol.value
  if (!code) { quote.value = null; return }
  const token = requestGuard.next()
  loading.value = true
  error.value = ''
  try {
    const result = await getQuote(code, activeName.value)
    if (!requestGuard.isLatest(token)) return
    quote.value = result
    if (!result || !(result.price > 0)) error.value = '暂无可用行情数据'
  } catch (err) {
    if (requestGuard.isLatest(token)) error.value = err?.message || '行情加载失败'
  } finally {
    if (requestGuard.isLatest(token)) loading.value = false
  }
}

function selectGroup(event) {
  group.value = event.target.value
  workspace.setLinkGroup(group.value)
}
function publishSymbol() {
  if (!quote.value) return
  workspace.setSymbol(quote.value, group.value)
}
async function toggleFollow() {
  if (!activeSymbol.value || followBusy.value) return
  followBusy.value = true
  error.value = ''
  try {
    if (followed.value) await unfollowStock(activeSymbol.value)
    else await followStock(activeSymbol.value)
    followed.value = !followed.value
  } catch (err) { error.value = err?.message || '自选操作失败' }
  finally { followBusy.value = false }
}

watch(() => props.linkGroup, value => { if (value) group.value = value })
watch(activeSymbol, async (code) => { quote.value = null; await Promise.all([loadQuote(), checkFollowed(code)]) }, { immediate: true })
watch(() => linkStore.current(group.value)?.symbol, (code) => {
  if (group.value !== 'none' && code && toPrefixedCode(code) !== activeSymbol.value && !props.symbol) workspace.setSymbol(linkStore.current(group.value), group.value)
})
onMounted(() => { refreshTimer = setInterval(loadQuote, 30000) })
onBeforeUnmount(() => { clearInterval(refreshTimer); requestGuard.next() })
</script>

<template>
  <section class="stock-detail-panel">
    <header class="panel-head">
      <div class="identity"><strong>{{ quote?.name || activeName }}</strong><span>{{ quote?.tsCode || activeSymbol }}</span></div>
      <div class="actions">
        <select v-if="!props.linkGroup" v-model="group" aria-label="联动分组" @change="selectGroup"><option v-for="item in LINK_GROUPS" :key="item.id" :value="item.id">{{ item.shortLabel }}</option></select>
        <button type="button" :disabled="loading" title="刷新行情" @click="loadQuote">{{ loading ? '刷新中' : '刷新' }}</button>
      </div>
    </header>
    <div v-if="quote" class="quote-hero" :class="changeTone">
      <div><small>最新价</small><strong>{{ format(quote.price, 'price') }}</strong></div>
      <div class="change"><b>{{ quote.changeAmount >= 0 ? '+' : '' }}{{ format(quote.changeAmount, 'price') }}</b><b>{{ quote.changePercent >= 0 ? '+' : '' }}{{ format(quote.changePercent, 'percent') }}</b></div>
      <div class="quote-meta"><span>{{ quote.source || '行情源待确认' }} · 接收于 {{ quote.receivedAt ? new Date(quote.receivedAt).toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用' }}<template v-if="quote.time"> · 数据时间 {{ quote.time }}</template></span><button type="button" @click="publishSymbol">联动到{{ group === 'none' ? '独立' : (LINK_GROUPS.find((item) => item.id === group)?.shortLabel || '全局') }}</button></div>
    </div>
    <div v-if="loading && !quote" class="state">正在加载行情…</div>
    <div v-else-if="error && !quote" class="state error">{{ error }} <button type="button" @click="loadQuote">重试</button></div>
    <div v-else-if="!quote" class="state">暂无标的</div>
    <dl v-if="quote" class="detail-grid"><div v-for="[label, value, type] in details" :key="label"><dt>{{ label }}</dt><dd>{{ format(value, type) }}</dd></div></dl>
    <footer v-if="quote" class="panel-foot"><span v-if="error" class="inline-error">{{ error }}</span><span v-else>字段缺失时显示 —</span><button type="button" :disabled="followBusy" @click="toggleFollow">{{ followBusy ? '处理中…' : followed ? '取消自选' : '加入自选' }}</button></footer>
  </section>
</template>

<style scoped>
.stock-detail-panel{height:100%;min-width:0;padding:14px;color:var(--text-primary,#e5e7eb);background:var(--panel-bg,#111827);border:1px solid var(--border-subtle,#263244);border-radius:10px;font:13px/1.45 Inter,"Microsoft YaHei",sans-serif;box-sizing:border-box;overflow:auto}.panel-head,.actions,.quote-meta,.panel-foot{display:flex;align-items:center;justify-content:space-between;gap:8px}.identity{display:grid;gap:3px;min-width:0}.identity strong{font-size:15px}.identity span,.quote-hero small,.detail-grid dt,.panel-foot{color:var(--text-secondary,#94a3b8)}.identity span{font-size:11px}.actions select,.actions button,.quote-meta button,.panel-foot button,.state button{color:inherit;background:var(--panel-raised,#1e293b);border:1px solid var(--border-subtle,#334155);border-radius:5px;padding:5px 8px}.quote-hero{margin:16px 0 12px;padding:14px;border-radius:8px;background:var(--panel-raised,#17212f);display:grid;grid-template-columns:1fr auto;gap:4px 10px}.quote-hero>div:first-child{display:grid}.quote-hero strong{font-size:30px;line-height:1.2}.quote-hero.up{color:var(--rise,#f87171)}.quote-hero.down{color:var(--fall,#4ade80)}.quote-hero.flat{color:var(--text-primary,#cbd5e1)}.change{display:grid;align-content:center;text-align:right;gap:3px}.quote-meta{grid-column:1/-1;margin-top:5px;font-size:11px;color:var(--text-secondary,#94a3b8)}.quote-meta button,.panel-foot button{font-size:11px}.detail-grid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:1px;margin:0;background:var(--border-subtle,#253246);border:1px solid var(--border-subtle,#253246);border-radius:7px;overflow:hidden}.detail-grid div{padding:9px;background:var(--panel-bg,#111827);min-width:0}.detail-grid dt{font-size:11px}.detail-grid dd{margin:4px 0 0;font-variant-numeric:tabular-nums;overflow:hidden;text-overflow:ellipsis}.panel-foot{margin-top:12px;font-size:11px}.inline-error,.state.error{color:var(--rise,#fca5a5)}.state{padding:22px 8px;text-align:center;color:var(--text-secondary,#94a3b8)}button,select{cursor:pointer}button:disabled{opacity:.55;cursor:wait}
</style>
