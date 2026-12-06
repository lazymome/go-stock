<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { useWorkspaceStore } from '../../stores/workspace'
import { addStockToGroup, followStock, getWatchlistQuoteBatch, getGroups, getWatchlist, searchStocks, unfollowStock } from '../../services/marketService'
import { toPrefixedCode } from '../../utils/symbol'

const props = defineProps({ linkGroup: { type: String, default: '' }, paneId: { type: String, default: '' } })
const emit = defineEmits(['open-terminal', 'select'])
const workspace = useWorkspaceStore()
const groups = ref([{ id: 0, name: '全部自选' }])
const activeGroup = ref(0)
const items = ref([])
const loading = ref(false)
const error = ref('')
const quoteError = ref('')
const sortBy = ref('default')
const selected = ref('')
const rowsRef = ref(null)
const rowIdPrefix = useId()
const densityKey = 'workspace.watchlist.density'
const density = ref(readDensity())
function readDensity() {
  try { return localStorage.getItem(densityKey) === 'comfortable' ? 'comfortable' : 'compact' }
  catch { return 'compact' }
}
watch(density, value => {
  try { localStorage.setItem(densityKey, value) } catch { /* keep this session usable if storage is unavailable */ }
})
const keyword = ref('')
const results = ref([])
const searching = ref(false)
const busySymbol = ref('')
let timer
let searchTimer
let requestId = 0

const sortedItems = computed(() => {
  const list = [...items.value]
  if (sortBy.value === 'change') list.sort((a, b) => compareQuote(a, b, 'changePercent'))
  if (sortBy.value === 'price') list.sort((a, b) => compareQuote(a, b, 'price'))
  if (sortBy.value === 'name') list.sort((a, b) => {
    const aUnavailable = a.quoteUnavailable === true
    const bUnavailable = b.quoteUnavailable === true
    if (aUnavailable !== bUnavailable) return aUnavailable ? 1 : -1
    return a.name.localeCompare(b.name, 'zh-CN')
  })
  return list
})
const isFollowing = (symbol) => items.value.some(item => item.symbol === toPrefixedCode(symbol))
function numeric(value) {
  if (value == null || typeof value === 'boolean' || String(value).trim() === '') return null
  const number = Number(value)
  return Number.isFinite(number) ? number : null
}
function quoteValue(item, field) { return item.quoteUnavailable ? null : numeric(item[field]) }
function compareQuote(a, b, field) {
  const left = quoteValue(a, field), right = quoteValue(b, field)
  if (left === null) return right === null ? 0 : 1
  if (right === null) return -1
  return right === left ? 0 : right > left ? 1 : -1
}
const fmt = value => numeric(value) > 0 ? Number(value).toFixed(2) : '—'
const pct = value => numeric(value) === null ? '—' : `${Number(value) > 0 ? '+' : ''}${Number(value).toFixed(2)}%`
const changeClass = item => quoteValue(item, 'changePercent') === null ? '' : Number(item.changePercent) > 0 ? 'up' : Number(item.changePercent) < 0 ? 'down' : ''
function quoteMeta(item) {
  const received = item.receivedAt ? new Date(item.receivedAt) : null
  const time = received && Number.isFinite(received.getTime()) ? received.toLocaleTimeString('zh-CN', { hour12: false }) : '时间不可用'
  return `${item.quoteUnavailable ? '行情不可用 · ' : ''}${item.source || '行情源待确认'} · 数据源时间 ${item.time || '未提供'} · 接收于 ${time}`
}
function selectRow(item) {
  choose(item)
  rowsRef.value?.focus({ preventScroll: true })
}
async function onListKeydown(event) {
  if (event.target !== event.currentTarget || event.isComposing || event.altKey || event.ctrlKey || event.metaKey) return
  const list = sortedItems.value
  if (!list.length || !['ArrowUp', 'ArrowDown', 'Enter'].includes(event.key)) return
  event.preventDefault()
  event.stopPropagation()
  const index = list.findIndex(item => item.symbol === selected.value)
  if (event.key === 'Enter') {
    if (index >= 0 && !event.repeat) openTerminal(list[index])
    return
  }
  const next = index < 0 ? (event.key === 'ArrowDown' ? 0 : list.length - 1) : Math.max(0, Math.min(list.length - 1, index + (event.key === 'ArrowDown' ? 1 : -1)))
  choose(list[next])
  await nextTick()
  rowsRef.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
}

async function loadGroups() {
  try {
    const list = await getGroups()
    if (list.length) {
      groups.value = [{ id: 0, name: '全部自选' }, ...list.map(g => ({ id: Number(g.GroupID ?? g.groupId ?? g.id ?? 0), name: g.GroupName || g.groupName || g.name || '自选组' }))]
    }
  } catch { /* use the all-watchlist fallback */ }
}
async function load() {
  const id = ++requestId
  loading.value = true
  error.value = ''
  quoteError.value = ''
  try {
    const list = await getWatchlist(activeGroup.value)
    let quotes = []
    let quoteFailure = ''
    if (list.length) {
      try {
        const batch = await getWatchlistQuoteBatch(list.map(item => item.symbol))
        quotes = batch.items
        if (batch.status === 'error') quoteFailure = batch.error || '行情获取失败，自选列表仍可查看'
        else if (batch.status === 'partial') quoteFailure = '部分标的行情暂不可用'
        else if (batch.status === 'unavailable') quoteFailure = '当前没有可用行情数据'
      } catch (e) { quoteFailure = e?.message || '行情获取失败，自选列表仍可查看' }
    }
    if (id !== requestId) return
    quoteError.value = quoteFailure
    const bySymbol = new Map(quotes.map(q => [q.symbol, q]))
    items.value = list.map(item => {
      const quote = bySymbol.get(item.symbol)
      return {
        ...item,
        ...(quote || {}),
        quoteUnavailable: !quote,
        price: quote?.price ?? null,
        preClose: quote?.preClose ?? null,
        changePercent: quote?.changePercent ?? null,
        source: quote?.source || '',
        receivedAt: quote?.receivedAt || '',
        time: quote?.time || '',
      }
    })
    if (!items.value.some(item => item.symbol === selected.value)) selected.value = items.value[0]?.symbol || ''
  } catch (e) {
    if (id === requestId) error.value = e?.message || '自选列表暂不可用'
  } finally { if (id === requestId) loading.value = false }
}
function choose(item) {
  selected.value = item.symbol
  workspace.setSymbol(item, props.linkGroup || workspace.linkGroup)
  emit('select', item)
}
function openTerminal(item) { choose(item); emit('open-terminal', item) }
async function toggleFollow(item) {
  busySymbol.value = item.symbol
  try {
    if (isFollowing(item.symbol)) await unfollowStock(item.symbol)
    else {
      await followStock(item.symbol)
      if (activeGroup.value) await addStockToGroup(activeGroup.value, item.symbol)
    }
    await load()
  } catch (e) { error.value = e?.message || '操作失败' }
  finally { busySymbol.value = '' }
}
function queueSearch() {
  clearTimeout(searchTimer)
  const q = keyword.value.trim()
  if (!q) { results.value = []; return }
  searchTimer = setTimeout(async () => {
    searching.value = true
    try { results.value = await searchStocks(q, 10) }
    catch (e) { error.value = e?.message || '搜索暂不可用'; results.value = [] }
    finally { searching.value = false }
  }, 250)
}
async function addResult(item) {
  try {
    await followStock(item.symbol)
    if (activeGroup.value) await addStockToGroup(activeGroup.value, item.symbol)
    keyword.value = ''; results.value = []; await load()
  } catch (e) { error.value = e?.message || '添加失败' }
}
watch(activeGroup, load)
onMounted(() => { loadGroups(); load(); timer = setInterval(load, 15000) })
onBeforeUnmount(() => { clearInterval(timer); clearTimeout(searchTimer); requestId++ })
</script>

<template>
  <section class="watchlist-panel" :class="`density-${density}`">
    <header class="toolbar">
      <div class="group-tabs" role="tablist">
        <button v-for="group in groups" :key="group.id" :class="{ active: activeGroup === group.id }" @click="activeGroup = group.id">{{ group.name }}</button>
      </div>
      <button class="density-toggle" :aria-pressed="density === 'comfortable'" :title="density === 'compact' ? '切换为舒展密度，显示行情来源和时间' : '切换为紧凑密度'" @click="density = density === 'compact' ? 'comfortable' : 'compact'">{{ density === 'compact' ? '紧凑' : '舒展' }}</button>
      <button class="refresh" :disabled="loading" title="刷新" @click="load">↻</button>
    </header>
    <div class="search-box">
      <input v-model="keyword" placeholder="搜索股票代码或名称" @input="queueSearch" @keydown.enter="results[0] && addResult(results[0])">
      <span v-if="searching">搜索中…</span>
      <div v-if="results.length" class="search-results">
        <button v-for="item in results" :key="item.symbol" @click="addResult(item)"><span>{{ item.name }}</span><small>{{ item.tsCode }}</small><b>＋</b></button>
      </div>
    </div>
    <div class="list-head">
      <span>名称 / 代码</span>
      <button :aria-label="sortBy === 'price' ? '最新价降序，点击恢复默认排序' : '按最新价降序排列'" @click="sortBy = sortBy === 'price' ? 'default' : 'price'">最新价 <span aria-hidden="true">{{ sortBy === 'price' ? '↓' : '⇅' }}</span></button>
      <button :aria-label="sortBy === 'change' ? '涨跌幅降序，点击恢复默认排序' : '按涨跌幅降序排列'" @click="sortBy = sortBy === 'change' ? 'default' : 'change'">涨跌幅 <span aria-hidden="true">{{ sortBy === 'change' ? '↓' : '⇅' }}</span></button>
      <span class="action-heading">操作</span>
    </div>
    <div ref="rowsRef" class="rows" role="grid" tabindex="0" aria-label="自选行情，使用上下方向键选择，Enter打开终端" :aria-busy="loading" :aria-activedescendant="selected && sortedItems.some(item => item.symbol === selected) ? `${rowIdPrefix}-${selected}` : undefined" @keydown="onListKeydown">
      <div v-if="loading && !items.length" class="state" role="status">加载自选中…</div>
      <div v-else-if="error && !items.length" class="state" role="status">{{ error }}</div>
      <div v-else-if="!sortedItems.length" class="state" role="status">暂无自选，搜索添加股票</div>
      <article v-for="item in sortedItems" :id="`${rowIdPrefix}-${item.symbol}`" :key="item.symbol" role="row" :aria-selected="selected === item.symbol" class="stock-row" :class="{ selected: selected === item.symbol }" :title="quoteMeta(item)" @click="selectRow(item)" @dblclick="openTerminal(item)">
        <div class="identity" role="gridcell"><strong>{{ item.name }}</strong><small>{{ item.tsCode }}</small></div>
        <div class="price numbers" role="gridcell">{{ item.quoteUnavailable ? '—' : fmt(item.price) }}</div>
        <div class="change numbers" role="gridcell"><span v-if="item.quoteUnavailable" class="unavailable">行情不可用</span><span v-else :class="changeClass(item)">{{ pct(item.changePercent) }}</span></div>
        <div class="actions" role="gridcell"><button :disabled="busySymbol === item.symbol" :title="isFollowing(item.symbol) ? '取消自选' : '加入自选'" :aria-label="`${isFollowing(item.symbol) ? '取消自选' : '加入自选'} ${item.name}`" @click.stop="toggleFollow(item)">{{ isFollowing(item.symbol) ? '−' : '+' }}</button><button title="打开个股终端" :aria-label="`打开 ${item.name} 个股终端`" @click.stop="openTerminal(item)">↗</button></div>
        <small v-if="density === 'comfortable'" class="quote-meta" role="gridcell">{{ quoteMeta(item) }}</small>
      </article>
    </div>
    <footer><span>{{ error && items.length ? error : quoteError || `${items.filter(item => !item.quoteUnavailable).length}/${items.length} 只行情可用` }}</span><span title="列表聚焦时：↑↓选择，Enter打开；也可双击打开终端">↑↓选择 · Enter打开</span></footer>
  </section>
</template>

<style scoped>
.watchlist-panel{height:100%;min-height:180px;min-width:0;display:flex;flex-direction:column;color:var(--text-primary,#e5e7eb);font-size:12px}.toolbar{display:flex;align-items:center;gap:6px;min-height:36px;border-bottom:1px solid var(--border-subtle,#303744)}.group-tabs{display:flex;gap:3px;overflow:auto;flex:1;scrollbar-width:thin}.group-tabs button,.refresh,.list-head button{flex:none;border:0;background:transparent;color:var(--text-muted,#9ca3af);padding:6px 8px;white-space:nowrap;cursor:pointer}.group-tabs button.active{color:var(--accent,#60a5fa);box-shadow:inset 0 -2px var(--accent,#60a5fa)}.refresh{font-size:17px}.search-box{position:relative;padding:8px 0}.search-box input{width:100%;box-sizing:border-box;border:1px solid var(--border-subtle,#303744);border-radius:5px;background:var(--panel-raised,#202630);color:inherit;padding:7px 9px;outline:none}.search-box>span{position:absolute;right:8px;top:16px;color:var(--text-muted,#9ca3af);font-size:10px}.search-results{position:absolute;z-index:5;top:calc(100% - 4px);left:0;right:0;background:var(--panel-raised,#202630);border:1px solid var(--border-subtle,#303744);border-radius:5px;box-shadow:0 8px 24px #0005}.search-results button{width:100%;display:flex;gap:8px;align-items:center;padding:8px;border:0;background:transparent;color:inherit;text-align:left;cursor:pointer}.search-results button:hover,.stock-row:hover{background:var(--panel-hover,#29313d)}.search-results small{color:var(--text-muted,#9ca3af);margin-right:auto}.search-results b{color:var(--accent,#60a5fa)}.list-head,.stock-row{display:grid;grid-template-columns:minmax(0,1fr) 88px 48px;align-items:center;gap:6px}.list-head{color:var(--text-muted,#9ca3af);font-size:10px;border-bottom:1px solid var(--border-subtle,#303744)}.list-head button{text-align:right}.rows{flex:1;min-height:0;overflow:auto}.stock-row{min-height:48px;padding:0 5px;border-bottom:1px solid var(--border-subtle,#303744);cursor:pointer}.stock-row.selected{background:color-mix(in srgb,var(--accent,#60a5fa) 12%,transparent)}.identity,.numbers{display:flex;flex-direction:column;gap:3px;min-width:0}.identity strong,.identity small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.identity small,.numbers small{font-size:10px;color:var(--text-muted,#9ca3af)}.numbers{text-align:right;font-variant-numeric:tabular-nums}.numbers strong{font-size:12px}.numbers .up{color:#ef5350}.numbers .down{color:#22c55e}.numbers .unavailable{color:#f59e0b}.actions{display:flex;justify-content:flex-end}.actions button{border:0;background:transparent;color:var(--text-muted,#9ca3af);padding:5px;cursor:pointer}.actions button:hover{color:var(--accent,#60a5fa)}.state{padding:24px 8px;text-align:center;color:var(--text-muted,#9ca3af)}footer{display:flex;justify-content:space-between;gap:6px;padding-top:7px;color:var(--text-muted,#9ca3af);font-size:10px;white-space:nowrap;overflow:hidden}footer span{overflow:hidden;text-overflow:ellipsis}

.density-toggle{flex:none;padding:4px 7px;border:1px solid var(--border-subtle,#303744);border-radius:4px;background:var(--panel-raised,#202630);color:var(--text-primary,#e5e7eb);font-size:11px;cursor:pointer}
.list-head,.stock-row{grid-template-columns:minmax(56px,1fr) minmax(52px,.65fr) minmax(68px,.7fr) 44px;gap:4px;padding-left:6px;padding-right:6px}
.list-head{min-height:28px;font-size:11px;background:var(--panel-raised,#202630)}
.list-head button{min-width:0;padding:5px 0;font-size:inherit;color:inherit;white-space:nowrap}
.action-heading{text-align:right}
.stock-row{position:relative;min-height:40px;padding-top:3px;padding-bottom:3px;box-sizing:border-box;border-left:3px solid transparent}
.list-head{border-left:3px solid transparent}
.stock-row.selected{border-left-color:var(--accent,#60a5fa);background:color-mix(in srgb,var(--accent,#60a5fa) 18%,var(--panel-raised,#202630))}
.stock-row.selected .identity strong{color:var(--accent,#60a5fa)}
.rows:focus-visible{outline:2px solid var(--accent,#60a5fa);outline-offset:-2px}
.watchlist-panel button:focus-visible{outline:2px solid var(--accent,#60a5fa);outline-offset:-2px}
.identity{gap:1px}.numbers{display:block;white-space:nowrap;font-size:12px}.change .unavailable{font-size:10px}
.actions button{padding:5px 4px}.actions button:disabled{opacity:.45;cursor:wait}
.quote-meta{grid-column:1/-1;min-width:0;color:var(--text-muted,#9ca3af);font-size:10px;overflow-wrap:anywhere;line-height:1.5}
.density-comfortable .stock-row{min-height:64px;row-gap:5px;padding-top:8px;padding-bottom:8px}
.density-comfortable .identity{gap:3px}
</style>
