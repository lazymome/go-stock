<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import MarketPulseStrip from '../components/workspace/MarketPulseStrip.vue'
import GlobalSymbolSearch from './workspace/GlobalSymbolSearch.vue'
const props = defineProps({ dark: Boolean })
const route = useRoute()
const router = useRouter()
const searchOpen = ref(false)
const sections = [
  { id: 'workspace', label: '自定义工作台', icon: '▦', route: 'workspace' },
  { id: 'home', label: '市场首页', icon: '⌂', route: 'home' },
  { id: 'market', label: '市场全景', icon: '◉', route: 'market' },
  { id: 'stock', label: '自选盯盘', icon: '☆', route: 'stock' },
  { id: 'klineAnalysis', label: 'K线分析', icon: '⌁', route: 'klineAnalysis' },
  { id: 'compare', label: '多票比较', icon: '⇄', route: 'compare' },
  { id: 'marketTerminal', label: '图表终端', icon: '▥', route: 'marketTerminal' },
]
const activeKey = computed(() => String(route.name || 'workspace'))
const go = name => router.push({ name })
</script>
<template>
  <div v-if="activeKey === 'marketTerminal'" class="terminal-content market-terminal-host"><slot /></div>
  <main v-else class="terminal-shell">
    <aside class="activity-rail"><div class="rail-logo">GS</div><button v-for="item in sections" :key="item.id" :title="item.label" :class="{active:activeKey===item.id}" @click="go(item.id)"><span>{{item.icon}}</span><small>{{item.label}}</small></button><div class="rail-spacer"/><button title="AI 助手" @click="go('agent')"><span>✧</span><small>AI 助手</small></button><button title="设置" @click="go('settings')"><span>⚙</span><small>设置</small></button></aside>
    <section class="terminal-main"><header class="status-strip"><div class="market-status"><i/>A股 / 沪深交易终端</div><MarketPulseStrip/><div class="status-right"><NButton size="tiny" quaternary class="global-search-trigger" aria-label="全局搜索" @click="searchOpen = true"><span>⌕ 搜索</span><kbd>Ctrl K</kbd></NButton><NButton size="tiny" quaternary @click="$emit('toggle-theme')">{{ dark ? '☼ 浅色' : '☾ 暗色' }}</NButton><NButton size="tiny" quaternary @click="$emit('fullscreen')">⛶</NButton></div></header><div class="terminal-content"><slot /></div>
    </section>
  </main>
  <GlobalSymbolSearch v-model="searchOpen" />
</template>
<script>
export default { emits: ['toggle-theme','fullscreen'] }
</script>
<style scoped>
.terminal-shell{height:100%;min-height:0;width:100%;display:grid;grid-template-columns:52px minmax(0,1fr);grid-template-rows:minmax(0,1fr);background:var(--app-bg);color:var(--text-primary);overflow:hidden}.activity-rail{display:flex;flex-direction:column;align-items:center;gap:7px;padding:8px 4px;background:var(--panel-bg);border-right:1px solid var(--border-subtle);z-index:2}.rail-logo{width:31px;height:31px;border-radius:8px;background:linear-gradient(140deg,#3981f5,#2453ae);color:#fff;display:grid;place-items:center;font-size:10px;font-weight:800;margin-bottom:7px}.activity-rail button{width:42px;height:46px;border:0;background:transparent;color:var(--text-muted);display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;border-radius:6px;cursor:pointer}.activity-rail button>span{font-size:20px;line-height:20px}.activity-rail button small{font-size:8px;white-space:nowrap}.activity-rail button.active{color:var(--accent);background:var(--panel-raised);box-shadow:inset 2px 0 var(--accent)}.rail-spacer{flex:1}.terminal-main{display:flex;flex-direction:column;min-width:0;min-height:0}.status-strip{height:40px;flex:none;display:flex;align-items:center;gap:12px;padding:0 9px;background:var(--panel-bg);border-bottom:1px solid var(--border-subtle);overflow:hidden}.market-status{white-space:nowrap;font-size:10px;color:var(--text-secondary);display:flex;align-items:center;gap:6px}.market-status i{width:6px;height:6px;border-radius:50%;background:#38b994;box-shadow:0 0 8px #38b994}.status-strip :deep(.pulse-widget){flex:1;min-width:0;display:flex;flex-direction:row;align-items:center;overflow:hidden}.status-strip :deep(.index-strip){display:none}.status-strip :deep(.selected-index){display:none}.status-strip :deep(.quote-strip){flex:1}.status-strip :deep(.quote-pill){min-width:90px;display:flex;align-items:center;gap:6px;padding:4px 6px}.status-strip :deep(.quote-pill b){display:none}.status-strip :deep(.turnover){display:none}.status-right{display:flex;gap:2px;align-items:center}.global-search-trigger{color:var(--text-secondary)}.global-search-trigger kbd{font-size:9px;color:var(--text-muted);border:1px solid var(--border-subtle);border-radius:3px;padding:1px 4px;margin-left:4px}.terminal-content{flex:1;min-height:0;overflow:hidden}.market-terminal-host{display:block;width:100%;height:100%;}.route-placeholder{padding:40px;color:var(--text-secondary)}@media(max-width:920px){.market-status{display:none}.status-strip{gap:4px}}
</style>

