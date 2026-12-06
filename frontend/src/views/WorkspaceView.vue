<script setup>
import { computed, defineComponent, h, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { DockviewVue, themeDark, themeLight } from 'dockview-vue'
import 'dockview-vue/dist/styles/dockview.css'
import { useWorkspaceStore, useSymbolLinkStore, LINK_GROUPS } from '../stores/workspace'
import StockLightweightKlineChart from '../components/StockLightweightKlineChart.vue'
import { PANEL_REGISTRY_VERSION, getPanelDefinition, getPanelDefinitions } from '../config/panelRegistry'
import PaneHeader from '../components/workspace/PaneHeader.vue'
import PanelCatalogModal from '../components/workspace/PanelCatalogModal.vue'

const props = defineProps({ dark: Boolean })
const router = useRouter()
const store = useWorkspaceStore()
const links = useSymbolLinkStore()
const { activePreset, linkedSymbol, linkedName, linkGroup } = storeToRefs(store)
const layoutRef = ref(null)
const dock = shallowRef(null)
const showCatalog = ref(false)
const layoutRevision = ref(0)
const status = ref('')
let layoutSubscription
let panelSequence = 0
const presets = store.presets
const customPresets = ref([])
const definitions = getPanelDefinitions()
const existingPanelTypes = computed(() => { layoutRevision.value; return dock.value?.panels?.some(panel => panel.id.startsWith('tdxUnusual')) ? ['tdxUnusual'] : [] })
const theme = computed(() => props.dark ? themeDark : themeLight)
const intervalOptions = [
  { label: '1分', value: '1' }, { label: '5分', value: '5' }, { label: '15分', value: '15' },
  { label: '30分', value: '30' }, { label: '60分', value: '60' }, { label: '日K', value: '101' },
  { label: '周K', value: '102' }, { label: '月K', value: '103' },
]
const intervalLabel = value => intervalOptions.find(x => x.value === value)?.label || '日K'
const PANEL_SLOT_IDS = ['pulse', 'cloud', 'intraday', 'compare', 'watchlist', 'stockDetail', 'kline', 'signalMonitor', 'tdxUnusual', 'sectorFundFlow', 'customTemplate']

function loadCustomPresets() {
  try { customPresets.value = JSON.parse(localStorage.getItem('workspace.customPresets') || '[]') }
  catch { customPresets.value = [] }
}
function legacyComponent(id) {
  const exact = {
    'main-kline': 'kline', 'review-kline': 'kline', 'tf-day': 'kline', 'tf-week': 'kline',
    'tf-5m': 'kline', 'compare-a': 'kline', 'compare-b': 'kline', 'compare-c': 'kline',
    'review-pulse': 'pulse', 'review-cloud': 'cloud', 'tf-minute': 'intraday',
    watch: 'watchlist', 'watch-tab': 'watchlist', 'compare-cloud': 'compare', 'stock-detail': 'stockDetail',
  }
  return exact[id] || (getPanelDefinition(id) ? id : 'kline')
}
function add(api, id, title, position = undefined, params = {}) {
  const component = legacyComponent(id)
  const definition = getPanelDefinition(component)
  // Dockview placement has no `size` field: initialWidth/initialHeight are pixels.
  // Presets may express a ratio, which is converted against the current dock area.
  const { size, ...placement } = position || {}
  const bounds = layoutRef.value?.querySelector('.workspace-dock')?.getBoundingClientRect()
  const initialSize = size == null ? {} : placement.direction === 'below' || placement.direction === 'above'
    ? { initialHeight: size > 0 && size <= 1 ? Math.round((bounds?.height || 700) * size) : size }
    : placement.direction === 'left' || placement.direction === 'right'
      ? { initialWidth: size > 0 && size <= 1 ? Math.round((bounds?.width || 1200) * size) : size }
      : {}
  api.addPanel({
    id,
    component,
    title: title || definition?.title || id,
    position: position ? placement : undefined,
    ...initialSize,
    params: { ...(definition?.defaultParams || {}), linkGroup: 'global', ...params },
    renderer: 'onlyWhenVisible',
  })
}
function buildPreset(id, api) {
  api.clear()
  if (id === 'panorama') {
    add(api, 'watchlist', '自选')
    add(api, 'intraday', '分时', { referencePanel: 'watchlist', direction: 'right', size: 0.75 })
    add(api, 'main-kline', '日 K', { referencePanel: 'intraday', direction: 'below', size: 0.55 }, { period: '101' })
    add(api, 'stock-detail', '个股详情', { referencePanel: 'watchlist', direction: 'below', size: 0.42 })
  } else if (id === 'timeframes') {
    add(api, 'watchlist', '自选列表')
    add(api, 'tf-minute', '分时', { referencePanel: 'watchlist', direction: 'right', size: 0.72 })
    add(api, 'tf-5m', '5 分钟', { referencePanel: 'tf-minute', direction: 'below', size: 0.5 }, { period: '5' })
    add(api, 'tf-day', '日 K', { referencePanel: 'tf-5m', direction: 'right', size: 0.5 }, { period: '101' })
    add(api, 'tf-week', '周 K', { referencePanel: 'tf-day', direction: 'below', size: 0.5 }, { period: '102' })
  } else if (id === 'compare') {
    add(api, 'compare-cloud', '多标的归一化比较')
    add(api, 'compare-a', '同步 K 线 A', { referencePanel: 'compare-cloud', direction: 'below', size: 0.5 }, { period: '101' })
    add(api, 'compare-b', '同步 K 线 B', { referencePanel: 'compare-a', direction: 'within' }, { period: '101' })
    add(api, 'compare-c', '同步 K 线 C', { referencePanel: 'compare-cloud', direction: 'right', size: 0.5 }, { period: '101' })
  } else {
    add(api, 'review-pulse', '大盘量能')
    add(api, 'review-cloud', '板块资金与市场云图', { referencePanel: 'review-pulse', direction: 'below', size: 0.42 })
    add(api, 'review-kline', '复盘 K 线', { referencePanel: 'review-cloud', direction: 'right', size: 0.64 })
  }
}
function unpackLayout(saved) {
  const parsed = JSON.parse(saved)
  if (parsed?.schemaVersion && parsed.schemaVersion > 2) throw new Error('布局版本高于当前应用支持版本')
  const layout = parsed?.dockview || parsed?.layout || parsed
  if (!layout?.panels) throw new Error('布局数据格式无效')
  // Migrate older panel names without discarding their geometry.
  for (const [id, panel] of Object.entries(layout.panels)) {
    if (id === 'watch' || id === 'watch-tab') panel.contentComponent = 'watchlist'
    if (id === 'compare-cloud') panel.contentComponent = 'compare'
    if (id === 'tf-minute') panel.contentComponent = 'intraday'
    if (panel.contentComponent === 'watch') panel.contentComponent = 'watchlist'
    if (panel.contentComponent === 'watch-tab') panel.contentComponent = 'watchlist'
    if (panel.contentComponent === 'compare-cloud') panel.contentComponent = 'compare'
    if (!PANEL_SLOT_IDS.includes(panel.contentComponent)) throw new Error(`未知面板类型：${panel.contentComponent}`)
  }
  return layout
}
function restoreLayout(api, saved) { api.fromJSON(unpackLayout(saved)) }
function serializedLayout(api) {
  return JSON.stringify({ schemaVersion: 2, panelRegistryVersion: PANEL_REGISTRY_VERSION, dockview: api.toJSON() })
}
function saveLayout() {
  layoutRevision.value++
  try { if (dock.value) localStorage.setItem(`workspace.layout.${activePreset.value}`, serializedLayout(dock.value)) }
  catch (e) { console.warn('Workspace layout could not be saved.', e) }
}
function onReady(event) {
  layoutSubscription?.dispose()
  dock.value = event.api
  const key = `workspace.layout.${activePreset.value}`
  const saved = localStorage.getItem(key)
  if (saved) {
    try { restoreLayout(event.api, saved) }
    catch (e) { console.warn('Invalid saved workspace layout; using preset.', e); localStorage.removeItem(key); buildPreset(activePreset.value, event.api) }
  } else if (activePreset.value.startsWith('custom-')) buildPreset('panorama', event.api)
  else buildPreset(activePreset.value, event.api)
  layoutSubscription = event.api.onDidLayoutChange(saveLayout)
}
function selectPreset(id) {
  if (id === activePreset.value || !dock.value) return
  saveLayout()
  activePreset.value = id
  const saved = localStorage.getItem(`workspace.layout.${id}`)
  try { if (saved) restoreLayout(dock.value, saved); else if (id.startsWith('custom-')) buildPreset('panorama', dock.value); else buildPreset(id, dock.value) }
  catch (e) { console.warn('Unable to restore layout, using default preset.', e); buildPreset(id.startsWith('custom-') ? 'panorama' : id, dock.value) }
  saveLayout()
}
function resetLayout() {
  if (!dock.value) return
  localStorage.removeItem(`workspace.layout.${activePreset.value}`)
  buildPreset(activePreset.value.startsWith('custom-') ? 'panorama' : activePreset.value, dock.value)
  saveLayout()
  status.value = '已恢复默认布局'
}
function saveAs() {
  const name = window.prompt('为当前工作区命名')
  if (!name?.trim() || !dock.value) return
  const id = `custom-${Date.now()}`
  localStorage.setItem(`workspace.layout.${id}`, serializedLayout(dock.value))
  customPresets.value = [...customPresets.value, { id, name: name.trim() }]
  localStorage.setItem('workspace.customPresets', JSON.stringify(customPresets.value))
  status.value = `已保存：${name.trim()}`
  selectPreset(id)
}
function deleteCustomPreset() {
  if (!activePreset.value.startsWith('custom-')) return
  const id = activePreset.value
  customPresets.value = customPresets.value.filter(item => item.id !== id)
  localStorage.setItem('workspace.customPresets', JSON.stringify(customPresets.value))
  localStorage.removeItem(`workspace.layout.${id}`)
  activePreset.value = 'panorama'
  if (dock.value) buildPreset('panorama', dock.value)
}
function addCatalogPanel(definition) {
  if (!dock.value || !definition) return
  if (definition.id === 'tdxUnusual' && dock.value.panels?.some(panel => panel.id.startsWith('tdxUnusual'))) return
  const id = `${definition.id}-${Date.now()}-${++panelSequence}`
  dock.value.addPanel({ id, component: definition.id, title: definition.title, params: { ...definition.defaultParams, linkGroup: linkGroup.value }, renderer: 'onlyWhenVisible' })
  layoutRevision.value++
  status.value = `已添加：${definition.title}`
}
function handleOpenTerminal(item) {
  const code = item?.symbol || item?.tsCode || linkedSymbol.value
  router.push({ name: 'marketTerminal', query: { code, name: item?.name || linkedName.value } })
}

const PanelRenderer = defineComponent({
  props: { panelType: { type: String, required: true }, api: { type: Object, required: true }, params: { type: Object, default: () => ({}) }, dark: Boolean },
  setup(panelProps) {
    const group = ref(panelProps.params?.linkGroup || links.getPaneGroup(panelProps.api.id, 'global'))
    links.setPaneGroup(panelProps.api.id, group.value)
    const selected = computed(() => group.value === 'none' ? null : links.current(group.value))
    const symbol = computed(() => panelProps.params?.lockSymbol ? panelProps.params.lockedSymbol : (selected.value?.symbol || panelProps.params?.symbol || linkedSymbol.value))
    const name = computed(() => panelProps.params?.lockSymbol ? (panelProps.params.lockedName || symbol.value) : (selected.value?.name || panelProps.params?.name || linkedName.value))
    const maximized = ref(panelProps.api.isMaximized?.() || false)
    const definition = getPanelDefinition(panelProps.panelType)
    const title = computed(() => panelProps.api.title || definition?.title || panelProps.panelType)
    function changeGroup(value) {
      group.value = value
      links.setPaneGroup(panelProps.api.id, value)
      panelProps.api.updateParameters({ ...panelProps.params, linkGroup: value })
    }
    function changePeriod(event) { panelProps.api.updateParameters({ ...panelProps.params, period: event.target.value }) }
    function toggleLock() { panelProps.api.updateParameters({ ...panelProps.params, lockSymbol: !panelProps.params?.lockSymbol, lockedSymbol: panelProps.params?.lockSymbol ? '' : symbol.value, lockedName: panelProps.params?.lockSymbol ? '' : name.value }) }
    function toggleMaximize() { if (panelProps.api.isMaximized?.()) { panelProps.api.exitMaximized?.(); maximized.value = false } else { panelProps.api.maximize?.(); maximized.value = true } }
    function close() { panelProps.api.close() }
    function renderContent() {
      const common = { paneId: panelProps.api.id, params: panelProps.params, linkGroup: group.value, symbol: symbol.value, code: symbol.value, name: name.value, stockName: name.value, darkTheme: panelProps.dark, dark: panelProps.dark }
      if (panelProps.panelType === 'kline') return h('div', { class: 'chart-content' }, [h(StockLightweightKlineChart, { ...common, period: panelProps.params?.period || '101', chartHeight: 540, compact: true, fillContainer: true, realtimeIntervalMs: 60000 })])
      const component = definition?.component
      if (!component) return h('div', { class: 'missing-panel' }, `未注册的面板：${panelProps.panelType}`)
      const childProps = panelProps.panelType === 'pulse' ? {} : common
      const listeners = {}
      if (panelProps.panelType === 'watchlist') listeners.onOpenTerminal = handleOpenTerminal
      if (panelProps.panelType === 'tdxUnusual') listeners.onNavigate = payload => handleOpenTerminal(payload?.selection || payload)
      if (panelProps.panelType === 'customTemplate') listeners['onUpdate:params'] = value => panelProps.api.updateParameters(value)
      return h(component, { ...childProps, ...listeners })
    }
    return () => h('div', { class: 'panel-shell' }, [
      h(PaneHeader, {
        title: title.value,
        paneId: panelProps.api.id,
        linkGroup: group.value,
        closable: panelProps.api.id !== 'pulse',
        locked: !!panelProps.params?.lockSymbol,
        maximized: maximized.value,
        'onUpdate:linkGroup': changeGroup,
        onToggleLock: toggleLock,
        onToggleMaximize: toggleMaximize,
        onClose: close,
      }, panelProps.panelType === 'kline' ? { controls: () => h('select', { value: panelProps.params?.period || '101', onChange: changePeriod, 'aria-label': 'K线周期' }, intervalOptions.map(option => h('option', { value: option.value }, option.label))) } : {}),
      h('div', { class: 'panel-content' }, [renderContent()]),
    ])
  },
})

watch(activePreset, id => localStorage.setItem('workspace.activePreset', id))
watch(linkGroup, id => store.setLinkGroup(id))
onMounted(() => { layoutRef.value?.focus?.(); loadCustomPresets() })
onBeforeUnmount(() => { saveLayout(); layoutSubscription?.dispose() })
</script>
<template>
  <main ref="layoutRef" class="workspace-view" tabindex="0">
    <header class="workspace-toolbar">
      <div class="workspace-brand"><span class="brand-mark">GS</span><span><b>交易工作台</b><small>MARKET TERMINAL</small></span></div>
      <div class="preset-tabs"><button v-for="p in presets" :key="p.id" :class="{active:activePreset===p.id}" @click="selectPreset(p.id)">{{ p.name }}</button><button v-for="p in customPresets" :key="p.id" :class="{active:activePreset===p.id}" @click="selectPreset(p.id)">{{ p.name }}</button></div>
      <div class="workspace-actions">
        <n-select v-model:value="linkGroup" size="small" :options="LINK_GROUPS.map(g => ({ label: g.label, value: g.id }))" style="width:112px"/>
        <n-button size="small" type="primary" secondary @click="showCatalog=true">＋ 添加面板</n-button>
        <n-button size="small" quaternary @click="resetLayout">恢复默认布局</n-button>
        <n-button v-if="activePreset.startsWith('custom-')" size="small" quaternary @click="deleteCustomPreset">删除自定义布局</n-button>
        <n-button size="small" quaternary @click="router.push({ name: 'marketTerminal', query: { code: linkedSymbol, name: linkedName } })">单股看盘</n-button>
        <n-button size="small" quaternary @click="saveLayout">保存布局</n-button>
        <n-button size="small" quaternary @click="saveAs">另存为</n-button>
        <span v-if="status" class="save-status">{{ status }}</span>
      </div>
    </header>
    <section class="workspace-dock"><DockviewVue class="dockview-theme-abyss" :theme="theme" @ready="onReady">
      <template #panel-pulse="{api,params}"><PanelRenderer panel-type="pulse" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-cloud="{api,params}"><PanelRenderer panel-type="cloud" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-intraday="{api,params}"><PanelRenderer panel-type="intraday" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-compare="{api,params}"><PanelRenderer panel-type="compare" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-watchlist="{api,params}"><PanelRenderer panel-type="watchlist" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-stockDetail="{api,params}"><PanelRenderer panel-type="stockDetail" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-signalMonitor="{api,params}"><PanelRenderer panel-type="signalMonitor" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-tdxUnusual="{api,params}"><PanelRenderer panel-type="tdxUnusual" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-sectorFundFlow="{api,params}"><PanelRenderer panel-type="sectorFundFlow" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-customTemplate="{api,params}"><PanelRenderer panel-type="customTemplate" :api="api" :params="params" :dark="dark"/></template>
      <template #panel-kline="{api,params}"><PanelRenderer panel-type="kline" :api="api" :params="params" :dark="dark"/></template>
    </DockviewVue></section>
    <PanelCatalogModal v-model="showCatalog" :existing-panel-ids="existingPanelTypes" :allow-duplicates="false" @select="addCatalogPanel"/>
  </main>
</template>
<style scoped>
.workspace-view{height:100%;min-height:0;display:flex;flex-direction:column;background:var(--app-bg);color:var(--text-primary);overflow:hidden;outline:none}.workspace-toolbar{min-height:46px;flex:none;display:flex;align-items:center;gap:8px;padding:6px 12px;background:var(--panel-bg);border-bottom:1px solid var(--border-subtle);flex-wrap:wrap}.workspace-brand{display:flex;align-items:center;gap:8px;min-width:138px;flex:none}.workspace-brand>span:last-child{display:flex;flex-direction:column}.workspace-brand b{font-size:12px}.workspace-brand small{font-size:8px;letter-spacing:1px;color:var(--text-muted)}.brand-mark{display:grid;place-items:center;width:26px;height:26px;border-radius:6px;background:#2869d8;color:#fff;font-size:10px;font-weight:800}.preset-tabs{display:flex;align-items:center;gap:3px;flex:1 1 280px;min-width:min(100%,280px);overflow-x:auto;scrollbar-width:thin}.preset-tabs button{flex:none;border:0;background:transparent;color:var(--text-muted);font-size:11px;padding:7px 10px;white-space:nowrap;cursor:pointer;border-radius:5px}.preset-tabs button.active{color:var(--accent);background:var(--panel-raised)}.workspace-actions{display:flex;align-items:center;gap:5px;flex:0 1 auto;min-width:0;flex-wrap:wrap;justify-content:flex-end}.workspace-actions :deep(.n-select){flex:none}.workspace-actions :deep(.n-button){flex:none}.save-status{font-size:10px;color:var(--fall);white-space:nowrap}.workspace-dock{flex:1 1 0%;min-height:0;min-width:0;overflow:hidden;position:relative;display:flex;flex-direction:column;box-sizing:border-box}.workspace-view :deep(.panel-shell){height:100%;min-height:0;min-width:0;display:flex;flex-direction:column;overflow:hidden}.workspace-view :deep(.panel-content){flex:1 1 0%;min-height:0;min-width:0;overflow:hidden;padding:6px;box-sizing:border-box}.workspace-view :deep(.chart-content){height:100%;min-height:0;min-width:0;flex:1 1 0%}.workspace-view :deep(.missing-panel){padding:18px;color:var(--text-muted)}.workspace-dock :deep(.dockview-theme-abyss){display:block;width:100%;height:100%;min-height:0;min-width:0;flex:1 1 0%;position:relative}
.workspace-dock :deep(.dockview-theme-abyss .dv-shell){height:100%;min-height:0;min-width:0;display:flex;flex-direction:column}
.workspace-dock :deep(.dockview-theme-abyss .dv-dockview){height:100%;min-height:0;min-width:0;flex:1 1 0%;overflow:hidden}@media(max-width:760px){.workspace-toolbar{gap:6px;padding:6px 8px}.workspace-brand{min-width:0}.preset-tabs{order:3;flex:1 1 100%;min-width:0}.workspace-actions{flex:1 1 100%;justify-content:flex-start}}
</style>