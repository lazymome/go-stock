import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { inferMarket, normalizePureCode, toExchangeSuffix, toPrefixedCode } from '../utils/symbol'

export const LINK_GROUPS = [
  { id: 'global', label: '全局联动', shortLabel: '全局', color: '#3b82f6' },
  { id: 'red', label: '红组 A', shortLabel: '红组', color: '#ef4444' },
  { id: 'blue', label: '蓝组 B', shortLabel: '蓝组', color: '#06b6d4' },
  { id: 'green', label: '绿组 C', shortLabel: '绿组', color: '#22c55e' },
  { id: 'amber', label: '黄组 D', shortLabel: '黄组', color: '#f59e0b' },
  { id: 'none', label: '独立锁定', shortLabel: '独立', color: '#64748b' },
]

export const useSymbolLinkStore = defineStore('symbol-link', () => {
  const defaultPayload = {
    symbol: 'sh000001',
    pureCode: '000001',
    tsCode: '000001.SH',
    name: '上证指数',
    market: 'SH',
    sourcePaneId: 'init',
    at: 0,
  }

  const groups = ref({
    global: { ...defaultPayload },
    red: null,
    blue: null,
    green: null,
    amber: null,
  })
  const paneGroups = ref({})

  function setPaneGroup(paneId, group) {
    if (!paneId) return
    paneGroups.value[paneId] = group || 'global'
  }

  function getPaneGroup(paneId, fallback = 'global') {
    return (paneId && paneGroups.value[paneId]) || fallback || 'global'
  }

  function publish(group, quote, sourcePaneId = '') {
    const rawCode = quote?.symbol || quote?.code || quote?.tsCode
    if (!rawCode) return null
    const target = group || 'global'
    const symbol = toPrefixedCode(rawCode)
    const payload = {
      symbol,
      pureCode: normalizePureCode(symbol),
      tsCode: toExchangeSuffix(symbol),
      name: String(quote?.name || symbol).trim(),
      market: quote?.market || inferMarket(symbol),
      sourcePaneId,
      at: Date.now(),
    }
    if (target === 'none') return payload
    groups.value[target] = payload
    return payload
  }

  function current(group = 'global') {
    if (group === 'none') return null
    return groups.value[group || 'global'] || groups.value.global
  }

  return {
    groups,
    paneGroups,
    setPaneGroup,
    getPaneGroup,
    publish,
    current,
  }
})

export const useWorkspaceStore = defineStore('workspace', () => {
  const activePreset = ref(localStorage.getItem('workspace.activePreset') || 'panorama')
  const linkedSymbol = ref(toPrefixedCode(localStorage.getItem('workspace.symbol') || 'sh000001'))
  const linkedName = ref(localStorage.getItem('workspace.symbolName') || '上证指数')
  const linkGroup = ref(localStorage.getItem('workspace.linkGroup') || 'global')

  const presets = [
    { id: 'panorama', name: '核心看盘' },
    { id: 'timeframes', name: '多周期共振' },
    { id: 'compare', name: '龙头比对' },
    { id: 'review', name: '极简复盘' },
  ]

  const linkedTsCode = computed(() => toExchangeSuffix(linkedSymbol.value))

  function setSymbol(quote, targetGroup = null) {
    const rawCode = quote?.symbol || quote?.code || quote?.tsCode
    if (!rawCode) return
    const symbol = toPrefixedCode(rawCode)
    const name = String(quote?.name || symbol).trim()
    linkedSymbol.value = symbol
    linkedName.value = name
    localStorage.setItem('workspace.symbol', symbol)
    localStorage.setItem('workspace.symbolName', name)

    const linkStore = useSymbolLinkStore()
    linkStore.publish(targetGroup || linkGroup.value || 'global', { symbol, name, market: quote?.market }, 'workspace')
  }

  function setPreset(id) {
    activePreset.value = id
    localStorage.setItem('workspace.activePreset', id)
  }

  function setLinkGroup(id) {
    linkGroup.value = id
    localStorage.setItem('workspace.linkGroup', id)
  }

  return {
    activePreset,
    linkedSymbol,
    linkedName,
    linkedTsCode,
    linkGroup,
    presets,
    setSymbol,
    setPreset,
    setLinkGroup,
  }
})
