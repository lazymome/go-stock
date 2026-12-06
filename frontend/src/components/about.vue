<script setup>
import { MdPreview } from 'md-editor-v3'
import 'md-editor-v3/lib/preview.css'
import { computed, nextTick, onMounted, ref } from 'vue'
import { GetUserManual, GetVersionInfo } from '../../wailsjs/go/main/App'
import { useMessage } from 'naive-ui'

const message = useMessage()
const version = ref('')
const icon = ref('https://raw.githubusercontent.com/ArvinLovegood/go-stock/master/build/appicon.png')
const showManual = ref(false)
const manualContent = ref('')
const manualLoading = ref(false)
const manualScrollRef = ref(null)
const catalogList = ref([])
const manualId = 'manual-preview'
const theme = computed(() => document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')

const buildCatalogTree = headings => {
  const roots = []
  const stack = []
  for (const heading of headings) {
    const node = { key: heading.text, label: heading.text, level: heading.level, children: [] }
    while (stack.length && stack[stack.length - 1].level >= heading.level) stack.pop()
    if (stack.length) stack[stack.length - 1].children.push(node)
    else roots.push(node)
    stack.push(node)
  }
  const clean = nodes => nodes.forEach(node => {
    if (node.children.length) clean(node.children)
    else delete node.children
  })
  clean(roots)
  return roots
}
const catalogTree = computed(() => buildCatalogTree(catalogList.value))

function slugifyHeading({ text }) {
  return String(text ?? '').trim().replace(/[^\w\u4e00-\u9fff]/g, '-').replace(/-+/g, '-').replace(/^-|-$/g, '')
}
function extractCatalog() {
  if (!manualScrollRef.value) return
  catalogList.value = Array.from(manualScrollRef.value.querySelectorAll('h1,h2,h3,h4,h5,h6')).map(el => ({
    text: el.textContent?.trim() || '',
    level: Number(el.tagName.slice(1)),
  })).filter(item => item.text)
}
function scrollToHeading(text) {
  if (!manualScrollRef.value) return
  const container = manualScrollRef.value
  const heading = Array.from(container.querySelectorAll('h1,h2,h3,h4,h5,h6')).find(el => el.textContent?.trim() === text)
  if (heading) container.scrollTop += heading.getBoundingClientRect().top - container.getBoundingClientRect().top - 10
}
function onTreeSelect(keys) {
  if (keys.length) scrollToHeading(keys[0])
}
async function openManual() {
  if (!manualContent.value) {
    manualLoading.value = true
    try {
      manualContent.value = await GetUserManual()
    } catch (error) {
      message.error(`加载用户手册失败：${String(error)}`)
      return
    } finally {
      manualLoading.value = false
    }
  }
  showManual.value = true
  await nextTick()
  setTimeout(extractCatalog, 300)
}

onMounted(async () => {
  document.title = '关于软件'
  try {
    const info = await GetVersionInfo()
    version.value = info?.version || ''
    icon.value = info?.icon || icon.value
  } catch (error) {
    console.error('GetVersionInfo error:', error)
  }
})
</script>

<template>
  <div class="about-page" style="--wails-draggable:no-drag">
    <n-card size="large" :bordered="false" class="hero-card">
      <div class="hero">
        <div class="hero-icon"><n-image width="72" :src="icon" :preview-disabled="true" /></div>
        <div class="hero-title">
          <n-gradient-text type="info" :size="34" class="app-name">go-stock</n-gradient-text>
          <n-tag v-if="version" :bordered="false" type="success" size="small" round>{{ version }}</n-tag>
        </div>
        <n-flex justify="center" :size="12" class="hero-actions">
          <n-button size="small" :loading="manualLoading" type="success" tertiary round @click="openManual">📖 查看用户手册</n-button>
          <n-button size="small" tag="a" href="https://github.com/ArvinLovegood/go-stock" target="_blank" rel="noopener noreferrer" tertiary round>⭐ GitHub</n-button>
        </n-flex>
      </div>
    </n-card>

    <n-modal v-model:show="showManual" preset="card" title="用户手册" style="width:90vw;max-height:90vh" :bordered="false" :segmented="{ content: true, footer: true }">
      <div class="manual-layout">
        <div v-if="catalogList.length" class="manual-catalog">
          <div class="manual-catalog-title">目录</div>
          <n-tree :data="catalogTree" :block-line="true" :block-node="true" :selectable="true" :cancelable="false" default-expand-all key-field="key" label-field="label" children-field="children" @update:selected-keys="onTreeSelect" />
        </div>
        <div ref="manualScrollRef" class="manual-content">
          <MdPreview :id="manualId" v-model="manualContent" :theme="theme" preview-theme="github" :md-heading-id="slugifyHeading" @on-html-changed="extractCatalog" />
        </div>
      </div>
    </n-modal>
  </div>
</template>

<style scoped>
.about-page{width:100%;height:100%;min-height:0;display:flex;flex-direction:column;gap:16px;max-width:1080px;margin:0 auto;overflow:auto}.hero-card{flex:none;border-radius:12px}.hero{display:flex;flex-direction:column;align-items:center;gap:10px;padding:8px 0 4px}.hero-icon{width:76px;height:76px;border-radius:20px;overflow:hidden;box-shadow:0 4px 16px rgba(24,160,88,.25)}.hero-title{display:flex;align-items:center;gap:10px;flex-wrap:wrap;justify-content:center}.app-name{font-weight:600;letter-spacing:1px}.hero-actions{margin-top:4px}.manual-layout{display:flex;height:75vh;max-height:75vh;min-height:300px}.manual-catalog{width:240px;min-width:240px;border-right:1px solid var(--n-border-color);padding:8px 4px;overflow-y:auto}.manual-catalog-title{font-weight:bold;margin-bottom:8px;padding:0 8px}.manual-content{flex:1;overflow-y:auto;padding:0 16px}h1,h2{margin:0;padding:6px 0}.manual-catalog>div:hover{color:#18a058}.manual-catalog :deep(.n-tree-node-content){text-align:left;justify-content:flex-start}.manual-catalog :deep(.n-tree-node){text-align:left}
</style>
