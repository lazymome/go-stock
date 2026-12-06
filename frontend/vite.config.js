import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { NaiveUiResolver } from 'unplugin-vue-components/resolvers'
import { TDesignResolver } from '@tdesign-vue-next/auto-import-resolver'

export default defineConfig({
  build: {
    rollupOptions: {
      output: {
        // Assign only selected libraries, not their transitive dependencies. Let
        // Rollup place shared dependencies and preserve lazy route boundaries.
        manualChunks(id) {
          if (id.includes('/wailsjs/go/models.ts')) return 'desktop-models'
          if (id.includes('/wailsjs/go/main/App.js')) return 'desktop-bindings'
          const path = id.split('/node_modules/').pop()
          if (/^(vue|@vue\/(?:runtime-core|runtime-dom|reactivity|shared)|vue-router|pinia)\//.test(path)) return 'vue-runtime'
          if (/^(lightweight-charts(?:-drawing)?|fancy-canvas)\//.test(path)) return 'lightweight-charts'
          if (/^zrender\//.test(path)) return 'zrender'
          const iconPackage = path.match(/^@vicons\/([^/]+)\//)?.[1]
          if (iconPackage) return `icons-${iconPackage.replace(/[^a-z0-9-]/gi, '-')}`
          if (/^(@codemirror\/(?:view|state)|style-mod|w3c-keyname|crelt|@marijn\/find-cluster-break)\//.test(path)) return 'codemirror-core'
          if (/^@lezer\/(?:common|lr|highlight)\//.test(path)) return 'codemirror-parser-runtime'
          const lang = path.match(/^highlight\.js\/lib\/languages\/([a-z0-9])/)?.[1]
          if (lang) {
            const group = 'dipsw'.split('').findIndex(end => lang <= end)
            return `highlight-languages-${group < 0 ? 6 : group + 1}`
          }
        },
      },
    },
  },
  plugins: [
    vue(),
    AutoImport({ resolvers: [TDesignResolver({ library: 'chat' })] }),
    Components({
      resolvers: [NaiveUiResolver(), TDesignResolver({ library: 'chat' })],
    }),
  ],
})
