<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { GetBKFundFlowTopListByDate, GetLatestTradingDay, GetBKConstituentStocks } from '../../../../wailsjs/go/main/App'
import { useSymbolLinkStore } from '../../../stores/workspace'
import { toPrefixedCode } from '../../../utils/symbol'

const props = defineProps({
  paneId: { type: String, default: 'sector-fund-flow' },
  params: { type: Object, default: () => ({}) },
  darkTheme: { type: Boolean, default: false },
  linkGroup: { type: String, default: 'global' },
})
const emit = defineEmits(['select-constituent', 'select-sector', 'error'])
const linkStore = useSymbolLinkStore()
const sectors = ref([])
const constituents = ref([])
const selectedSector = ref(null)
const loading = ref(false)
const constituentLoading = ref(false)
const error = ref('')
const sortBy = ref('mainNetInflow')
const query = ref('')
const tradingDate = ref('')
let requestId = 0
const sortedConstituents = computed(() => {
  const q = query.value.trim().toLowerCase()
  return [...constituents.value]
    .filter(s => !q || String(s.name || '').toLowerCase().includes(q) || String(s.code || '').toLowerCase().includes(q))
    .sort((a, b) => Number(b[sortBy.value] || 0) - Number(a[sortBy.value] || 0))
})
function fmtMoney(value) {
  const n = Number(value || 0)
  return `${n > 0 ? '+' : ''}${(n / 1e8).toFixed(2)}亿`
}
function fmtPercent(value) {
  const n = Number(value || 0)
  return `${n > 0 ? '+' : ''}${n.toFixed(2)}%`
}
async function loadSectors() {
  const id = ++requestId
  loading.value = true
  error.value = ''
  try {
    tradingDate.value = await GetLatestTradingDay()
    const data = await GetBKFundFlowTopListByDate(tradingDate.value, Number(props.params?.limit || 1000))
    if (id === requestId) sectors.value = Array.isArray(data) ? [...data].sort((a, b) => Number(b.netInflow || 0) - Number(a.netInflow || 0)) : []
  } catch (e) {
    if (id === requestId) { error.value = e?.message || '板块资金流数据加载失败'; emit('error', e) }
  } finally { if (id === requestId) loading.value = false }
}
async function selectSector(sector) {
  selectedSector.value = sector
  constituents.value = []
  constituentLoading.value = true
  try {
    const data = await GetBKConstituentStocks(sector.code)
    if (selectedSector.value?.code === sector.code) constituents.value = Array.isArray(data) ? data : []
  } catch (e) {
    error.value = e?.message || '成分股加载失败'
    emit('error', e)
  } finally { constituentLoading.value = false }
  emit('select-sector', sector)
}
function selectConstituent(stock) {
  const symbol = toPrefixedCode(stock.code)
  if (!symbol) return
  const payload = { ...stock, symbol, code: symbol }
  linkStore.publish(props.linkGroup, payload, props.paneId)
  emit('select-constituent', payload)
}
watch(() => props.params?.sectorCode, code => {
  const sector = sectors.value.find(item => item.code === code)
  if (sector) selectSector(sector)
})
onMounted(loadSectors)
</script>

<template>
  <section class="sector-flow-widget" :class="{ dark: darkTheme }">
    <header class="toolbar">
      <div><strong>板块资金流</strong><small v-if="tradingDate">{{ tradingDate }}</small></div>
      <div class="actions">
        <select v-model="sortBy" aria-label="成分股排序">
          <option value="mainNetInflow">主力净流入</option><option value="changePercent">涨跌幅</option><option value="dealAmount">成交额</option>
        </select>
        <button @click="loadSectors" :disabled="loading">{{ loading ? '刷新中…' : '刷新' }}</button>
      </div>
    </header>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="columns">
      <div class="sector-list">
        <div class="list-heading">板块 <span>净流入</span></div>
        <button v-for="sector in sectors" :key="sector.code" class="sector-row" :class="{ selected: selectedSector?.code === sector.code }" @click="selectSector(sector)">
          <span>{{ sector.name }}</span><b :class="Number(sector.netInflow) >= 0 ? 'up' : 'down'">{{ fmtMoney(sector.netInflow) }}</b>
        </button>
        <p v-if="!loading && !sectors.length" class="empty">暂无板块资金流数据</p>
      </div>
      <div class="stock-list">
        <div class="list-heading">{{ selectedSector ? `${selectedSector.name} · 成分股` : '选择板块查看成分股' }} <span>{{ sortedConstituents.length }} 只</span></div>
        <template v-if="selectedSector">
          <input v-model="query" class="search" placeholder="筛选成分股名称/代码" />
          <div v-if="constituentLoading" class="empty">成分股加载中…</div>
          <div v-else class="stock-table">
            <button v-for="stock in sortedConstituents" :key="stock.code" class="stock-row" @click="selectConstituent(stock)" title="选择并发布到联动组">
              <span><b>{{ stock.name }}</b><small>{{ stock.code }}</small></span>
              <span :class="Number(stock.changePercent) >= 0 ? 'up' : 'down'">{{ fmtPercent(stock.changePercent) }}</span>
              <span :class="Number(stock.mainNetInflow) >= 0 ? 'up' : 'down'">{{ fmtMoney(stock.mainNetInflow) }}</span>
            </button>
            <p v-if="!sortedConstituents.length" class="empty">没有匹配的成分股</p>
          </div>
        </template>
      </div>
    </div>
  </section>
</template>

<style scoped>
.sector-flow-widget{height:100%;min-height:260px;display:flex;flex-direction:column;background:#fff;color:#1f2937;border:1px solid #e5e7eb;border-radius:8px;overflow:hidden;font:13px/1.45 system-ui,sans-serif}.dark{background:#151922;color:#e5e7eb;border-color:#303745}.toolbar{display:flex;justify-content:space-between;align-items:center;padding:10px 12px;border-bottom:1px solid #e5e7eb}.dark .toolbar,.dark .list-heading{border-color:#303745}.toolbar small{margin-left:10px;color:#8b95a5}.actions{display:flex;gap:8px}.actions button,.actions select,.search{border:1px solid #cbd5e1;border-radius:5px;padding:5px 8px;background:transparent;color:inherit}.columns{display:grid;grid-template-columns:minmax(150px, .8fr) minmax(260px,1.2fr);min-height:0;flex:1}.sector-list,.stock-list{overflow:auto;min-height:0}.sector-list{border-right:1px solid #e5e7eb}.list-heading{position:sticky;top:0;z-index:1;display:flex;justify-content:space-between;padding:8px 10px;background:inherit;border-bottom:1px solid #e5e7eb;font-weight:600}.list-heading span{color:#8b95a5}.sector-row,.stock-row{display:flex;width:100%;align-items:center;justify-content:space-between;gap:8px;border:0;border-bottom:1px solid #edf0f3;background:transparent;color:inherit;text-align:left;padding:8px 10px;cursor:pointer}.sector-row:hover,.stock-row:hover,.sector-row.selected{background:rgba(59,130,246,.1)}.stock-row>span:first-child{display:flex;flex-direction:column}.stock-row small{color:#8b95a5}.stock-row>span:last-child{white-space:nowrap}.up{color:#e05252}.down{color:#17a66a}.search{margin:8px;width:calc(100% - 16px)}.stock-table{overflow:auto}.empty{padding:16px;color:#8b95a5;text-align:center}.error{margin:6px 10px;color:#d14343}@media(max-width:620px){.columns{grid-template-columns:1fr;grid-template-rows:1fr 1fr}.sector-list{border-right:0;border-bottom:1px solid #e5e7eb}}
</style>
