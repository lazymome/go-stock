<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import TdxUnusualStatsPanel from '../../TdxUnusualStatsPanel.vue'
import { useSymbolLinkStore } from '../../../stores/workspace'
import { toPrefixedCode } from '../../../utils/symbol'

const props = defineProps({
  paneId: { type: String, default: 'tdx-unusual-widget' },
  params: { type: Object, default: () => ({}) },
  darkTheme: { type: Boolean, default: false },
  linkGroup: { type: String, default: 'global' },
})
const emit = defineEmits(['select', 'navigate'])
const linkStore = useSymbolLinkStore()
const root = ref(null)
const effectiveGroup = computed(() => props.linkGroup || linkStore.getPaneGroup(props.paneId, 'global'))

function onPanelClick(event) {
  // The existing dashboard owns its data fetching/polling and row actions. Observe
  // table row clicks at the DOM boundary without adding another poll or changing it.
  const row = event.target?.closest?.('.n-data-table-tr')
  if (!row || !root.value?.contains(row)) return
  const cells = Array.from(row.querySelectorAll('.n-data-table-td')).map(cell => cell.innerText.trim())
  const code = cells.find(text => /^(?:sh|sz|bj)?\d{6}$/.test(text))
  if (!code) return
  const symbol = toPrefixedCode(code)
  if (!symbol) return
  const name = cells.find((text, index) => index > 0 && index < cells.length && text && !/^(?:sh|sz|bj)?\d{6}$/.test(text)) || symbol
  const selection = { symbol, code: symbol, name, paneId: props.paneId, linkGroup: effectiveGroup.value }
  linkStore.publish(effectiveGroup.value, selection, props.paneId)
  emit('select', selection)
  emit('navigate', { name: 'market-terminal', params: { symbol }, selection })
}

onMounted(() => linkStore.setPaneGroup(props.paneId, effectiveGroup.value))
onBeforeUnmount(() => {
  // Pane IDs may be reused; don't leave stale ownership behind.
  if (linkStore.paneGroups[props.paneId] === effectiveGroup.value) delete linkStore.paneGroups[props.paneId]
})
</script>

<template>
  <section ref="root" class="tdx-unusual-widget" @click.capture="onPanelClick">
    <TdxUnusualStatsPanel />
  </section>
</template>

<style scoped>
.tdx-unusual-widget {
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: auto;
}
.tdx-unusual-widget :deep(.tdx-unusual-stats) {
  height: 100%;
  min-height: 0;
}
</style>
