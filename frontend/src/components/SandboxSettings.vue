<script setup>
// Deferred prototype: intentionally not imported by the current settings page.
// Re-enable only after the integration acceptance in docs/script-analysis-roadmap.md.
import { onMounted, ref } from 'vue'
import { useMessage } from 'naive-ui'
import { GetSandboxStatus, SaveSandboxConfig, ImportSandboxFiles, ListSandboxInputs, RemoveSandboxInput, ListSandboxArtifacts, ExportSandboxArtifact, CleanupSandbox } from '../../wailsjs/go/main/App'
const message = useMessage()
const status = ref(null)
const timeout = ref(60)
const inputs = ref([])
const artifacts = ref([])
const busy = ref(false)
async function refresh() {
  busy.value = true
  try {
    const [s, i, a] = await Promise.all([GetSandboxStatus(), ListSandboxInputs(), ListSandboxArtifacts()])
    status.value = s; timeout.value = s.config.timeoutSeconds; inputs.value = i || []; artifacts.value = a || []
  } catch (e) { message.error(String(e)) } finally { busy.value = false }
}
async function action(fn, success) {
  busy.value = true
  try { await fn(); if (success) message.success(success); await refresh() }
  catch (e) { message.error(String(e)); busy.value = false }
}
onMounted(refresh)
</script>

<template>
  <n-card title="分析沙箱" size="small">
    <n-space vertical>
      <n-alert :type="status?.ready ? 'success' : 'warning'" :show-icon="true">
        {{ status?.message || '正在检查本地沙箱…' }}
      </n-alert>
      <n-text depth="3">DeepAgents 的脚本和通用文件工具在离线容器内运行。导入的数据仅用于分析；缺少沙箱时仍可使用行情工具和普通问答。</n-text>
      <n-text v-if="status?.version" depth="3">Podman {{ status.version }} · {{ status.image }}</n-text>
      <n-space align="center">
        <n-text>单条命令时限（秒）</n-text>
        <n-input-number v-model:value="timeout" :min="1" :max="300" :precision="0" :disabled="busy" style="width:130px" />
        <n-button :disabled="busy" @click="action(() => SaveSandboxConfig({ timeoutSeconds: timeout }), '沙箱设置已保存')">保存</n-button>
        <n-button :loading="busy" @click="refresh">检查环境</n-button>
        <n-button :disabled="busy" @click="action(CleanupSandbox, '遗留沙箱已清理')">清理遗留任务</n-button>
      </n-space>
      <n-collapse><n-collapse-item title="首次准备环境" name="setup">
        <n-text>安装 WSL2 与 Podman，创建并启动 rootless Podman Machine，然后在项目目录执行 scripts/build-analysis-sandbox.ps1。完整步骤及验证命令见 docs/local-development.md。应用不会自动下载运行时或分析镜像。</n-text>
      </n-collapse-item></n-collapse>
      <n-divider>分析输入</n-divider>
      <n-text depth="3">导入的文件用于后续新任务，可在 /inputs/data 中只读访问。最多 1000 个文件、总计 64 MiB。</n-text>
      <n-button :disabled="busy" @click="action(ImportSandboxFiles)">选择本地数据文件</n-button>
      <n-space v-for="name in inputs" :key="name" align="center">
        <n-text>{{ name }}</n-text><n-button size="tiny" :disabled="busy" @click="action(() => RemoveSandboxInput(name))">移除输入</n-button>
      </n-space>
      <n-divider>分析产物</n-divider>
      <n-empty v-if="!artifacts.length" description="尚无分析产物" />
      <n-space v-for="item in artifacts" :key="item.run + '/' + item.path" align="center">
        <n-text>{{ item.path }}（{{ Math.ceil(item.size / 1024) }} KiB）</n-text>
        <n-text depth="3">{{ item.run.slice(-8) }}</n-text>
        <n-button size="small" :disabled="busy" @click="action(() => ExportSandboxArtifact(item.run, item.path))">导出</n-button>
      </n-space>
    </n-space>
  </n-card>
</template>
