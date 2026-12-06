import { createRouter, createWebHashHistory } from 'vue-router'

const homeView = () => import('../components/Home.vue')
const stockView = () => import('../components/stock.vue')
const marketView = () => import('../components/market.vue')
const fundView = () => import('../components/fund.vue')
const settingsView = () => import('../components/settings.vue')
const aboutView = () => import('../components/about.vue')
const agentChat = () => import('../components/agent-chat.vue')
const research = () => import('../components/researchIndex.vue')
const cronTaskManager = () => import('../components/cron-task-manager.vue')
const mcpServerManager = () => import('../components/mcp-server-manager.vue')
const klineAnalysis = () => import('../components/kline-analysis.vue')
const allContracts = () => import('../components/AllContracts.vue')
const aiConfigManager = () => import('../components/ai-config-manager.vue')
const userProfile = () => import('../components/user-profile.vue')
const dailyReview = () => import('../components/DailyReview.vue')
const morningStrategy = () => import('../components/MorningStrategy.vue')
const promptBacktest = () => import('../components/PromptBacktest.vue')
const recommendBacktestStats = () => import('../components/RecommendBacktestStats.vue')
const WorkspaceView = () => import('../views/WorkspaceView.vue')
const StockQuoteView = () => import('../views/StockQuoteView.vue')
const MarketTerminalView = () => import('../views/MarketTerminalView.vue')
const MultiSymbolCompare = () => import('../components/workspace/MultiSymbolCompare.vue')

const routes = [
  { path: '/', redirect: '/workspace' },
  { path: '/workspace', component: WorkspaceView, name: 'workspace' },
  { path: '/compare', component: MultiSymbolCompare, name: 'compare' },
  { path: '/home', component: homeView, name: 'home' },
  { path: '/stock', component: stockView, name: 'stock' },
  { path: '/quote/:code', component: StockQuoteView, name: 'stockQuote' },
  { path: '/terminal', component: MarketTerminalView, name: 'marketTerminal' },
  { path: '/fund', component: fundView, name: 'fund' },
  { path: '/settings', component: settingsView, name: 'settings' },
  { path: '/about', component: aboutView, name: 'about' },
  { path: '/market', component: marketView, name: 'market' },
  { path: '/agent', component: agentChat, name: 'agent' },
  { path: '/research', component: research, name: 'research' },
  { path: '/cron-tasks', component: cronTaskManager, name: 'cronTasks' },
  { path: '/mcp-servers', component: mcpServerManager, name: 'mcpServers' },
  { path: '/kline-analysis', component: klineAnalysis, name: 'klineAnalysis' },
  { path: '/contracts', component: allContracts, name: 'contracts' },
  { path: '/ai-configs', component: aiConfigManager, name: 'aiConfigs' },
  { path: '/user-profile', component: userProfile, name: 'userProfile' },
  { path: '/daily-review', component: dailyReview, name: 'dailyReview' },
  { path: '/morning-strategy', component: morningStrategy, name: 'morningStrategy' },
  { path: '/prompt-backtest', component: promptBacktest, name: 'promptBacktest' },
  { path: '/recommend-backtest-stats', component: recommendBacktestStats, name: 'recommendBacktestStats' },
]
export default createRouter({ history: createWebHashHistory(), routes })

