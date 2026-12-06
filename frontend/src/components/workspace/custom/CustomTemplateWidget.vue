<script setup>
import { computed, ref, watch } from 'vue'
import { LINK_GROUPS, useSymbolLinkStore } from '../../../stores/workspace'
import { usePreferencesStore } from '../../../stores/preferences'
import { toPrefixedCode } from '../../../utils/symbol'

const props = defineProps({
  paneId: { type: String, default: '' },
  params: { type: Object, default: () => ({}) },
  darkTheme: { type: Boolean, default: false },
  linkGroup: { type: String, default: 'global' },
})
const emit = defineEmits(['update:params', 'publish-symbol'])

const links = useSymbolLinkStore()
const preferences = usePreferencesStore()
const draftSymbol = ref('')
const draftName = ref('')
const groupOptions = LINK_GROUPS
const group = computed(() => props.params?.linkGroup || props.linkGroup || 'global')
const current = computed(() => group.value === 'none' ? null : links.current(group.value))
const title = computed(() => props.params?.title || '自定义组件起步模板')
const note = computed(() => props.params?.note || '')
const colorSchemeLabel = computed(() => preferences.preferences.colorScheme === 'intl_green_up' ? '国际配色（绿涨红跌）' : 'A 股配色（红涨绿跌）')
const refreshLabel = computed(() => {
  const interval = Number(preferences.preferences.refreshIntervalMs || 0)
  return interval > 0 ? `${Math.round(interval / 1000)} 秒` : '手动刷新'
})
const isDark = computed(() => props.darkTheme)

function updateParams(patch) {
  emit('update:params', { ...(props.params || {}), ...patch })
}
function publishSymbol() {
  const raw = draftSymbol.value.trim()
  if (!raw) return
  const symbol = toPrefixedCode(raw)
  const payload = links.publish(group.value, {
    symbol,
    name: draftName.value.trim() || symbol,
  }, props.paneId)
  if (payload) emit('publish-symbol', payload)
}
watch(current, (value) => {
  if (!draftSymbol.value && value?.symbol) {
    draftSymbol.value = value.symbol
    draftName.value = value.name || ''
  }
}, { immediate: true })
</script>

<template>
  <section class="custom-widget" :class="{ 'is-dark': isDark }" :data-pane-id="paneId">
    <header class="widget-heading">
      <div>
        <p class="eyebrow">CUSTOM PANEL · STARTER</p>
        <h2>{{ title }}</h2>
        <p class="intro">这是一个可直接嵌入工作台的自定义面板示例。通过面板参数配置标题和说明，订阅联动标的，读取用户偏好，并把新标的发布给同组面板。</p>
      </div>
      <span class="pane-badge">{{ paneId || '未分配面板 ID' }}</span>
    </header>

    <div class="widget-grid">
      <article class="card config-card">
        <div class="card-title"><span class="step">01</span><div><h3>面板参数</h3><p>修改后由宿主保存到当前布局</p></div></div>
        <label class="field">面板标题
          <input :value="params?.title || ''" placeholder="自定义组件起步模板" maxlength="32" @input="updateParams({ title: $event.target.value })">
        </label>
        <label class="field">使用说明
          <textarea :value="params?.note || ''" placeholder="写下这个面板的用途或分析规则…" rows="3" maxlength="180" @input="updateParams({ note: $event.target.value })" />
        </label>
        <label class="field">订阅联动组
          <select :value="group" @change="updateParams({ linkGroup: $event.target.value })">
            <option v-for="item in groupOptions" :key="item.id" :value="item.id">{{ item.label }}</option>
          </select>
        </label>
        <p class="hint">配置保存在 <code>params</code>；切换联动组只影响本面板订阅和发布的目标。</p>
      </article>

      <article class="card symbol-card">
        <div class="card-title"><span class="step">02</span><div><h3>当前联动标的</h3><p>订阅组：{{ groupOptions.find(item => item.id === group)?.label || group }}</p></div></div>
        <div v-if="current" class="symbol-summary">
          <span class="symbol-market">{{ current.market || 'STOCK' }}</span>
          <strong>{{ current.name || current.symbol }}</strong>
          <code>{{ current.symbol }}</code>
          <small>由 {{ current.sourcePaneId || '其他面板' }} 发布 · {{ current.at ? new Date(current.at).toLocaleTimeString() : '默认标的' }}</small>
        </div>
        <div v-else class="empty-state">独立锁定组不会接收其他面板的标的更新。</div>
        <div class="publish-form">
          <label class="field">发布标的代码
            <input v-model="draftSymbol" placeholder="例如 sh600519 或 600519" @keydown.enter="publishSymbol">
          </label>
          <label class="field">显示名称（可选）
            <input v-model="draftName" placeholder="例如 贵州茅台" @keydown.enter="publishSymbol">
          </label>
          <button class="publish-button" type="button" :disabled="!draftSymbol.trim() || group === 'none'" @click="publishSymbol">发布到联动组</button>
          <p v-if="group === 'none'" class="hint">当前为独立锁定，不能向联动组发布。</p>
        </div>
      </article>

      <article class="card preference-card">
        <div class="card-title"><span class="step">03</span><div><h3>用户偏好</h3><p>示范从 Pinia preference store 读取实时设置</p></div></div>
        <dl class="preference-list">
          <div><dt>涨跌配色</dt><dd><i class="color-dot" :style="{ background: preferences.upColor }" />{{ colorSchemeLabel }}</dd></div>
          <div><dt>默认周期</dt><dd>{{ preferences.preferences.defaultPeriod }}</dd></div>
          <div><dt>默认复权</dt><dd>{{ preferences.preferences.defaultAdjust }}</dd></div>
          <div><dt>刷新间隔</dt><dd>{{ refreshLabel }}</dd></div>
        </dl>
        <p class="hint">设置变化会自动反映在这里，无需组件自行读取或写入 localStorage。</p>
      </article>
    </div>

    <footer class="widget-footer">
      <span class="status-dot" /> 组件运行中
      <span v-if="note" class="custom-note">{{ note }}</span>
      <span class="footer-meta">paneId: {{ paneId || '—' }} · 主题：{{ darkTheme ? '深色' : '浅色' }}</span>
    </footer>
  </section>
</template>

<style scoped>
.custom-widget{--bg:#f5f7fb;--card:#fff;--text:#182230;--muted:#667085;--border:#e4e9f0;--accent:#536dfe;box-sizing:border-box;height:100%;min-height:360px;overflow:auto;padding:20px;background:var(--bg);color:var(--text);font:13px/1.5 Inter,"PingFang SC","Microsoft YaHei",sans-serif}.custom-widget.is-dark{--bg:#151922;--card:#1d2430;--text:#e7ecf5;--muted:#9aa7ba;--border:#303a49;--accent:#91a2ff}.widget-heading{display:flex;justify-content:space-between;gap:16px;align-items:flex-start;margin-bottom:20px}.eyebrow{margin:0 0 5px;color:var(--accent);font-size:10px;font-weight:800;letter-spacing:.12em}.widget-heading h2{margin:0;font-size:19px;letter-spacing:-.02em}.intro{max-width:720px;margin:7px 0 0;color:var(--muted)}.pane-badge{flex:none;padding:5px 9px;border:1px solid var(--border);border-radius:7px;color:var(--muted);font:11px ui-monospace,monospace}.widget-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,270px),1fr));gap:13px}.card{min-width:0;padding:15px;border:1px solid var(--border);border-radius:11px;background:var(--card)}.card-title{display:flex;gap:10px;align-items:center;margin-bottom:15px}.step{display:grid;place-items:center;width:27px;height:27px;border-radius:8px;background:color-mix(in srgb,var(--accent) 13%,transparent);color:var(--accent);font-size:11px;font-weight:800}.card-title h3{margin:0;font-size:13px}.card-title p{margin:2px 0 0;color:var(--muted);font-size:11px}.field{display:grid;gap:5px;margin:10px 0;color:var(--muted);font-size:11px;font-weight:600}.field input,.field textarea,.field select{box-sizing:border-box;width:100%;padding:8px 9px;border:1px solid var(--border);border-radius:7px;background:var(--bg);color:var(--text);font:12px inherit;outline:none}.field input:focus,.field textarea:focus,.field select:focus{border-color:var(--accent);box-shadow:0 0 0 2px color-mix(in srgb,var(--accent) 16%,transparent)}.field textarea{resize:vertical}.hint{margin:9px 0 0;color:var(--muted);font-size:10px}.hint code,.symbol-summary code{font-family:ui-monospace,monospace}.symbol-summary{display:grid;gap:5px;padding:12px;border-radius:8px;background:var(--bg)}.symbol-market{width:max-content;padding:2px 6px;border-radius:4px;background:color-mix(in srgb,var(--accent) 14%,transparent);color:var(--accent);font-size:9px;font-weight:800}.symbol-summary strong{font-size:16px}.symbol-summary code{color:var(--muted);font-size:12px}.symbol-summary small{color:var(--muted);font-size:10px}.empty-state{padding:14px;border:1px dashed var(--border);border-radius:8px;color:var(--muted);font-size:11px}.publish-form{margin-top:12px}.publish-button{width:100%;padding:9px;border:0;border-radius:7px;background:var(--accent);color:white;font:inherit;font-weight:700;cursor:pointer}.publish-button:disabled{opacity:.45;cursor:not-allowed}.preference-list{display:grid;gap:0;margin:0}.preference-list>div{display:flex;justify-content:space-between;gap:12px;padding:9px 0;border-bottom:1px solid var(--border)}.preference-list>div:last-child{border:0}.preference-list dt{color:var(--muted)}.preference-list dd{display:flex;align-items:center;gap:6px;margin:0;text-align:right;font-weight:600}.color-dot,.status-dot{width:8px;height:8px;border-radius:50%}.widget-footer{display:flex;align-items:center;gap:7px;margin-top:14px;color:var(--muted);font-size:10px}.status-dot{background:#22c55e;box-shadow:0 0 0 3px #22c55322}.custom-note{padding-left:9px;border-left:1px solid var(--border);color:var(--text)}.footer-meta{margin-left:auto}@media(max-width:520px){.custom-widget{padding:13px}.widget-heading{flex-direction:column}.footer-meta{display:none}}
</style>
