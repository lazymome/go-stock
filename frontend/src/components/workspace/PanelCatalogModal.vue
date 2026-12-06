<script setup>
import { computed, ref, watch } from 'vue'
import { getPanelDefinitions } from '../../config/panelRegistry'
const props = defineProps({ modelValue: { type: Boolean, default: false }, panels: { type: Array, default: getPanelDefinitions }, existingPanelIds: { type: Array, default: () => [] }, allowDuplicates: { type: Boolean, default: true } })
const emit = defineEmits(['update:modelValue', 'select', 'close'])
const query = ref('')
const filteredPanels = computed(() => { const q = query.value.trim().toLocaleLowerCase(); return props.panels.filter(panel => !q || `${panel.title} ${panel.description || ''} ${panel.category || ''}`.toLocaleLowerCase().includes(q)) })
function choose(panel) { if (!props.allowDuplicates && props.existingPanelIds.includes(panel.id)) return; emit('select', panel); emit('update:modelValue', false) }
function close() { emit('update:modelValue', false); emit('close') }
watch(() => props.modelValue, open => { if (open) query.value = '' })
</script>
<template>
  <Teleport to="body"><div v-if="modelValue" class="catalog-backdrop" @click.self="close" @keydown.esc="close"><section class="catalog" role="dialog" aria-modal="true" aria-labelledby="catalog-title">
    <header><div><h2 id="catalog-title">添加面板</h2><p>选择一个面板加入当前工作台</p></div><button aria-label="关闭" @click="close">×</button></header>
    <input v-model="query" class="search" type="search" placeholder="搜索面板名称或分类" aria-label="搜索面板">
    <div v-if="filteredPanels.length" class="panel-list"><button v-for="panel in filteredPanels" :key="panel.id" class="panel-option" :disabled="!allowDuplicates && existingPanelIds.includes(panel.id)" @click="choose(panel)"><span class="panel-icon">{{ panel.icon || '▦' }}</span><span class="panel-copy"><b>{{ panel.title }}</b><small>{{ panel.description || panel.category || '工作台面板' }}</small></span><span class="panel-category">{{ panel.category || '其他' }}</span><span class="add-mark">＋</span></button></div><div v-else class="empty">没有匹配的面板</div>
    <footer><span>{{ filteredPanels.length }} 个可用面板</span><button @click="close">取消</button></footer>
  </section></div></Teleport>
</template>
<style scoped>
.catalog-backdrop{position:fixed;inset:0;z-index:3000;display:grid;place-items:center;padding:20px;background:rgba(4,8,15,.62);backdrop-filter:blur(3px)}.catalog{width:min(520px,100%);max-height:min(680px,90vh);display:flex;flex-direction:column;overflow:hidden;border:1px solid var(--border-subtle,#303a4b);border-radius:10px;background:var(--panel-bg,#151b25);color:var(--text-primary,#e5eaf2);box-shadow:0 24px 80px #0008}.catalog>header{display:flex;justify-content:space-between;align-items:flex-start;padding:18px 20px 12px}.catalog h2{margin:0;font-size:15px}.catalog p{margin:5px 0 0;color:var(--text-muted,#8b96a8);font-size:11px}.catalog>header button{border:0;background:none;color:inherit;font-size:22px;cursor:pointer}.search{margin:0 20px 12px;padding:9px 10px;border:1px solid var(--border-subtle,#303a4b);border-radius:6px;background:var(--app-bg,#0f141d);color:inherit;outline:none}.search:focus{border-color:var(--accent,#4b8cf5)}.panel-list{overflow:auto;padding:0 12px}.panel-option{width:100%;display:flex;align-items:center;gap:10px;padding:10px 8px;border:0;border-radius:6px;background:transparent;color:inherit;text-align:left;cursor:pointer}.panel-option:hover:not(:disabled){background:var(--panel-raised,#202938)}.panel-option:disabled{opacity:.45;cursor:not-allowed}.panel-icon{width:30px;height:30px;display:grid;place-items:center;border-radius:6px;background:var(--panel-raised,#202938);color:var(--accent,#4b8cf5);font-size:16px}.panel-copy{display:flex;flex:1;flex-direction:column;gap:3px;min-width:0}.panel-copy b{font-size:11px}.panel-copy small,.panel-category{font-size:9px;color:var(--text-muted,#8b96a8)}.add-mark{font-size:17px;color:var(--accent,#4b8cf5)}.empty{padding:34px;text-align:center;color:var(--text-muted,#8b96a8);font-size:11px}footer{display:flex;align-items:center;justify-content:space-between;margin-top:auto;padding:12px 20px;border-top:1px solid var(--border-subtle,#303a4b);font-size:10px;color:var(--text-muted,#8b96a8)}footer button{padding:6px 12px;border:1px solid var(--border-subtle,#303a4b);border-radius:5px;background:transparent;color:inherit;cursor:pointer}
</style>
