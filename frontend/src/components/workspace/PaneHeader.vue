<script setup>
import { computed } from 'vue'
import { LINK_GROUPS } from '../../stores/workspace'
const props = defineProps({ title: { type: String, required: true }, subtitle: { type: String, default: '' }, paneId: { type: String, default: '' }, linkGroup: { type: String, default: 'global' }, linkGroups: { type: Array, default: () => LINK_GROUPS }, closable: { type: Boolean, default: true }, compact: { type: Boolean, default: false }, locked: { type: Boolean, default: false }, maximized: { type: Boolean, default: false } })
const emit = defineEmits(['update:linkGroup', 'close', 'settings', 'toggle-lock', 'toggle-maximize'])
const selectedGroup = computed(() => props.linkGroups.find(group => group.id === props.linkGroup))
</script>
<template>
  <header class="pane-header" :class="{ compact }">
    <div class="heading"><span class="title">{{ title }}</span><span v-if="subtitle" class="subtitle">{{ subtitle }}</span></div>
    <div class="controls"><slot name="controls" />
      <label v-if="linkGroups.length" class="link-control" :title="`联动分组：${selectedGroup?.label || linkGroup}`"><i :style="{ background: selectedGroup?.color || '#64748b' }"/><select :value="linkGroup" aria-label="联动分组" @change="emit('update:linkGroup', $event.target.value)"><option v-for="group in linkGroups" :key="group.id" :value="group.id">{{ group.shortLabel || group.label }}</option></select></label>
      <button class="icon-button" :title="locked ? '解除标的锁定' : '锁定当前标的'" :aria-label="locked ? '解除标的锁定' : '锁定当前标的'" @click="emit('toggle-lock', paneId)">{{ locked ? '🔒' : '◇' }}</button>
      <button class="icon-button" :title="maximized ? '还原面板' : '最大化面板'" :aria-label="maximized ? '还原面板' : '最大化面板'" @click="emit('toggle-maximize', paneId)">{{ maximized ? '▣' : '□' }}</button>
      <button v-if="$slots.actions" class="icon-button" title="面板设置" aria-label="面板设置" @click="emit('settings', paneId)">⋯</button><slot name="actions"/><button v-if="closable" class="icon-button" title="关闭面板" aria-label="关闭面板" @click="emit('close', paneId)">×</button>
    </div>
  </header>
</template>
<style scoped>
.pane-header{height:32px;min-width:0;display:flex;align-items:center;justify-content:space-between;gap:8px;padding:0 8px;background:var(--panel-bg,#151b25);border-bottom:1px solid var(--border-subtle,#293241);color:var(--text-primary,#e5eaf2);box-sizing:border-box}.pane-header.compact{height:26px}.heading,.controls{display:flex;align-items:center;min-width:0;gap:7px}.title{font-size:11px;font-weight:650;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.subtitle{font-size:9px;color:var(--text-muted,#8b96a8);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.controls{flex:none}.link-control{display:flex;align-items:center;gap:4px;color:var(--text-muted,#8b96a8)}.link-control i{width:7px;height:7px;border-radius:50%}.link-control select{max-width:64px;border:0;background:transparent;color:inherit;font-size:9px;outline:none}.link-control option{background:#151b25}.icon-button{width:22px;height:22px;border:0;border-radius:4px;background:transparent;color:var(--text-muted,#8b96a8);font-size:13px;cursor:pointer}.icon-button:hover{background:var(--panel-raised,#202938);color:var(--text-primary,#e5eaf2)}
</style>