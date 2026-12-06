<script setup>
import { computed, onMounted, onBeforeUnmount } from 'vue'
import { stockMonitor, formatSignalTime, formatSignalTriggerTime } from '../../kline/signalMonitor'
import { useWorkspaceStore, useSymbolLinkStore } from '../../../stores/workspace'
import { toPrefixedCode } from '../../../utils/symbol'

const props = defineProps({
  paneId: { type: String, default: 'signal-monitor' },
  params: { type: Object, default: () => ({}) },
  darkTheme: { type: Boolean, default: false },
  linkGroup: { type: String, default: 'global' },
})
const emit = defineEmits(['select-symbol'])
const workspace = useWorkspaceStore()
const links = useSymbolLinkStore()
const state = stockMonitor.state
const maxSignals = computed(() => Math.max(1, Math.min(100, Number(props.params?.limit) || 30)))
const signals = computed(() => state.signals.slice(0, maxSignals.value))
const pool = computed(() => state.pool)
let themeObserver

function selectSignal(signal) {
  const symbol = toPrefixedCode(signal?.code || signal?.symbol || '')
  if (!symbol) return
  const quote = { symbol, name: signal.name || symbol }
  workspace.setSymbol(quote, props.linkGroup)
  links.publish(props.linkGroup, quote, props.paneId)
  emit('select-symbol', { ...quote, paneId: props.paneId, linkGroup: props.linkGroup })
}
function signalTime(signal) {
  return formatSignalTriggerTime(signal.at) || formatSignalTime(signal.time) || '时间未知'
}
function openChart(signal) {
  selectSignal(signal)
}
onMounted(() => {
  themeObserver = new MutationObserver(() => {})
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
})
onBeforeUnmount(() => themeObserver?.disconnect())
</script>

<template>
  <section class="signal-widget" :class="{ 'is-dark': darkTheme }" :data-pane-id="paneId">
    <header class="widget-header">
      <div><strong>买卖点信号</strong><span class="subtle">股票监控 · {{ state.enabled ? '监控中' : '未开启' }}</span></div>
      <span class="status" :class="{ active: state.enabled }">{{ state.pool.length }} 只监控 · {{ state.signals.length }} 条流水</span>
    </header>
    <div class="monitor-meta">
      <span>扫描周期 {{ state.scanIntervalSec }} 秒</span>
      <span v-if="state.lastTickAt">最近扫描 {{ new Date(state.lastTickAt).toLocaleTimeString() }}</span>
      <span v-else>等待后台监控扫描</span>
      <span v-if="state.running">扫描进行中…</span>
    </div>
    <div v-if="state.lastError" class="error">{{ state.lastError }}</div>
    <div v-if="pool.length" class="pool-strip">
      <span class="subtle">监控池</span>
      <button v-for="item in pool.slice(0, 8)" :key="item.code" @click="selectSignal(item)">{{ item.name || item.code }}</button>
      <span v-if="pool.length > 8" class="subtle">+{{ pool.length - 8 }}</span>
    </div>
    <div class="signal-list">
      <button v-for="signal in signals" :key="signal.id" class="signal-row" @click="openChart(signal)">
        <span class="kind" :class="signal.kind">{{ signal.kind === 'buy' ? '买点' : '卖点' }}</span>
        <span class="identity"><strong>{{ signal.name || signal.code }}</strong><small>{{ signal.code }} · {{ signal.klt }}</small></span>
        <span class="signal-detail"><b v-if="signal.price != null">{{ Number(signal.price).toFixed(2) }}</b><small>{{ signalTime(signal) }}</small></span>
        <span v-if="signal.score != null" class="score">{{ Math.round(signal.score / 15 * 100) }}%</span>
      </button>
      <div v-if="!signals.length" class="empty">{{ state.loading ? '信号加载中…' : '暂无信号。监控流水由后台信号监控引擎持续更新。' }}</div>
    </div>
    <footer>点击信号或监控标的可发布到「{{ linkGroup }}」联动组</footer>
  </section>
</template>

<style scoped>
.signal-widget{height:100%;min-height:160px;display:flex;flex-direction:column;gap:8px;color:var(--text-primary,#20242b);font:12px/1.45 system-ui,sans-serif;overflow:hidden}.widget-header,.monitor-meta,.pool-strip{display:flex;align-items:center;gap:10px}.widget-header{justify-content:space-between;flex:none}.widget-header>div{display:flex;align-items:baseline;gap:8px}.subtle,.monitor-meta,.signal-row small,footer{color:var(--text-muted,#8a9099)}.status{white-space:nowrap}.status.active{color:#22a06b}.monitor-meta{font-size:11px;flex:none}.pool-strip{flex:none;overflow:hidden;white-space:nowrap}.pool-strip button{border:0;border-radius:10px;background:var(--panel-raised,#f1f3f5);padding:3px 8px;color:inherit;cursor:pointer}.signal-list{flex:1;min-height:0;overflow:auto}.signal-row{width:100%;display:flex;align-items:center;gap:8px;padding:8px 4px;border:0;border-bottom:1px solid var(--border-subtle,#e7e9ec);background:transparent;color:inherit;text-align:left;cursor:pointer}.signal-row:hover{background:var(--panel-hover,#f5f6f8)}.kind{flex:none;border-radius:3px;padding:2px 5px}.kind.buy{background:#fee2e2;color:#dc2626}.kind.sell{background:#dcfce7;color:#16a34a}.identity{display:flex;flex-direction:column;flex:1;min-width:0}.identity strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.signal-detail{display:flex;flex-direction:column;align-items:flex-end;white-space:nowrap}.score{color:#64748b}.empty{padding:24px 8px;text-align:center;color:var(--text-muted,#8a9099)}.error{color:#dc2626}.signal-widget footer{flex:none;font-size:10px}.is-dark{color:var(--text-primary,#e5e7eb)}.is-dark .pool-strip button{background:var(--panel-raised,#202630)}.is-dark .signal-row:hover{background:var(--panel-hover,#29313d)}.is-dark .kind.buy{background:#4b2025}.is-dark .kind.sell{background:#173b2b}
</style>
