import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router/router'
import './styles/tokens.css'

const app = createApp(App)
app.config.errorHandler = err => {
  if (err.message?.includes('ResizeObserver')) return
  console.error(err)
}
window.addEventListener('error', event => {
  if (event.message?.includes('ResizeObserver')) { event.preventDefault(); return true }
})
window.addEventListener('unhandledrejection', event => {
  if (event.reason?.message?.includes('ResizeObserver')) event.preventDefault()
})
app.use(createPinia())
app.use(router)
app.mount('#app')
