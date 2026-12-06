<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NInput, NModal } from 'naive-ui'
import { searchStocks, followStock } from '../../services/marketService'
import { normalizeSymbolPayload } from '../../utils/symbol'
import { useWorkspaceStore, useSymbolLinkStore, LINK_GROUPS } from '../../stores/workspace'

const props = defineProps({ modelValue: Boolean, linkGroup: { type: String, default: '' } })
const emit = defineEmits(['update:modelValue', 'selected'])
const router = useRouter()
const workspace = useWorkspaceStore()
const links = useSymbolLinkStore()
const query = ref('')
const results = ref([])
const loading = ref(false)
const error = ref('')
const inputRef = ref(null)
const activeIndex = ref(0)
const group = computed(() => props.linkGroup || workspace.linkGroup || 'global')
let timer
let requestId = 0

function open() { emit('update:modelValue', true) }
function close() { emit('update:modelValue', false) }
function onKeydown(event) {
  const target = event.target
  const typing = target instanceof HTMLElement && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault(); open()
  } else if (event.key === '/' && !typing && !event.ctrlKey && !event.metaKey && !event.altKey) {
    event.preventDefault(); open()
  }
}
watch(() => props.modelValue, async value => {
  if (value) { query.value = ''; results.value = []; error.value = ''; await nextTick(); inputRef.value?.focus() }
})
watch(query, value => {
  clearTimeout(timer)
  const q = value.trim()
  results.value = []; error.value = ''; activeIndex.value = 0
  if (!q) { loading.value = false; return }
  const id = ++requestId
  loading.value = true
  timer = setTimeout(async () => {
    try { const found = await searchStocks(q, 30); if (id === requestId) results.value = found }
    catch (e) { if (id === requestId) error.value = e?.message || '搜索失败' }
    finally { if (id === requestId) loading.value = false }
  }, 180)
})
onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => { window.removeEventListener('keydown', onKeydown); clearTimeout(timer); requestId++ })
function select(item) {
  const symbol = normalizeSymbolPayload(item.symbol || item.tsCode, item.name)
  workspace.setSymbol(symbol, group.value)
  links.publish(group.value, symbol, 'global-search')
  emit('selected', symbol)
  close()
}
function openTerminal(item) { select(item); router.push({ name: 'marketTerminal' }) }
function openQuote(item) { select(item); router.push({ name: 'stockQuote', params: { code: item.pureCode || item.symbol } }) }
async function addWatchlist(item) {
  try { await followStock(item.symbol); error.value = '已加入自选'; setTimeout(() => { if (error.value === '已加入自选') error.value = '' }, 1800) }
  catch (e) { error.value = e?.message || '加入自选失败' }
}
function move(delta) { if (results.value.length) activeIndex.value = (activeIndex.value + delta + results.value.length) % results.value.length }
function onInputKey(event) {
  if (event.key === 'ArrowDown') { event.preventDefault(); move(1) }
  if (event.key === 'ArrowUp') { event.preventDefault(); move(-1) }
  if (event.key === 'Enter' && results.value[activeIndex.value]) { event.preventDefault(); select(results.value[activeIndex.value]) }
}
</script>
<template>
  <NModal :show="modelValue" preset="card" class="symbol-search-modal" :bordered="false" :mask-closable="true" @update:show="emit('update:modelValue', $event)">
    <template #header><div class="search-heading"><span>全局标的搜索</span><small>联动组：{{ LINK_GROUPS.find(x => x.id === group)?.label || group }}</small></div></template>
    <NInput ref="inputRef" v-model:value="query" size="large" clearable placeholder="输入股票名称、代码或拼音首字母" @keydown="onInputKey">
      <template #prefix>⌕</template><template #suffix><kbd>Ctrl K</kbd><kbd>/</kbd></template>
    </NInput>
    <div class="search-results">
      <div v-if="!query.trim()" class="search-hint">搜索后可切换工作台联动标的、打开单股终端或加入自选。</div>
      <div v-else-if="loading" class="search-hint">正在搜索…</div>
      <div v-else-if="!results.length" class="search-hint">{{ error || '没有匹配的标的' }}</div>
      <article v-for="(item, index) in results" :key="item.symbol" class="result-row" :class="{ active: index === activeIndex }" @mouseenter="activeIndex = index" @click="select(item)">
        <div class="result-main"><b>{{ item.name }}</b><code>{{ item.tsCode }}</code><span>{{ item.market }}</span></div>
        <div class="result-actions" @click.stop><NButton size="tiny" quaternary @click="select(item)">切换联动</NButton><NButton size="tiny" quaternary @click="openTerminal(item)">单股终端</NButton><NButton size="tiny" quaternary @click="openQuote(item)">详情</NButton><NButton size="tiny" type="primary" secondary @click="addWatchlist(item)">+ 自选</NButton></div>
      </article>
      <div v-if="error && results.length" class="search-message">{{ error }}</div>
    </div>
    <template #footer><div class="search-footer"><span>↑↓ 选择 · Enter 切换 · Esc 关闭</span><NButton size="tiny" quaternary @click="close">关闭</NButton></div></template>
  </NModal>
</template>
<style scoped>
.search-heading{display:flex;align-items:center;gap:12px}.search-heading small{font-size:11px;color:var(--text-muted);font-weight:400}.search-results{max-height:min(56vh,480px);overflow:auto;margin-top:12px}.search-hint{padding:28px 12px;text-align:center;color:var(--text-muted);font-size:13px}.result-row{padding:10px 8px;border-bottom:1px solid var(--border-subtle);display:flex;align-items:center;justify-content:space-between;gap:12px;cursor:pointer}.result-row.active{background:var(--panel-raised)}.result-main{display:flex;align-items:center;gap:10px;min-width:0}.result-main b{font-size:13px}.result-main code,.result-main span{font-size:11px;color:var(--text-muted)}.result-actions{display:flex;gap:2px;flex:none}.search-message{padding:8px;color:var(--text-secondary);font-size:12px}.search-footer{display:flex;align-items:center;justify-content:space-between;color:var(--text-muted);font-size:11px}kbd{font:10px inherit;padding:2px 5px;border:1px solid var(--border-subtle);border-radius:4px;margin-left:4px}
</style>
