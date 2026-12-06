<script setup>
import TerminalShell from "./components/TerminalShell.vue"

for (const key of ["promptPlazaToken", "promptPlazaUsername", "promptPlazaPassword", "promptPlazaUser"]) localStorage.removeItem(key)

import {
  EventsEmit,
  EventsOff,
  EventsOn,
  Quit,Hide ,
  WindowFullscreen,
  WindowUnfullscreen,
  WindowSetTitle
} from '../wailsjs/runtime'
import {defineAsyncComponent, h, onBeforeMount, onBeforeUnmount, onMounted, ref, watch} from "vue";
import {RouterLink, useRoute, useRouter} from 'vue-router'
import {createDiscreteApi,darkTheme,lightTheme , NIcon, NText,NButton,NProgress,dateZhCN,zhCN} from 'naive-ui'
import {
  AlarmOutline,
  AnalyticsOutline,
  BarChartSharp, Bonfire, BonfireOutline, BookOutline, CalendarOutline, DiamondOutline, DocumentTextOutline, EaselSharp,
  ExpandOutline, Flag,
  Flame, FlameSharp, FlaskOutline, GlobeOutline, HomeOutline, InformationOutline,
  LogoGithub,
  ChatbubblesOutline,
  NewspaperOutline,
  NewspaperSharp, Notifications,
  PowerOutline, Pulse,
  ReorderTwoOutline,
  SettingsOutline, ServerOutline, ScaleOutline, Skull, SkullOutline, SkullSharp,
  SparklesOutline, FlashOutline, Star,
  StarOutline,
  StatsChartOutline, SwapHorizontalOutline,
  Wallet, WarningOutline, TimeOutline, SearchOutline, BookmarkOutline,
} from '@vicons/ionicons5'
import { AnalyzeSentiment, GetConfig, GetGroupList, GetVersionInfo, IsTradingTime, IsHKTradingTime, IsUSTradingTime, UpdateConfig } from "../wailsjs/go/main/App";
import {Dragon, Fire, FirefoxBrowser, Gripfire, Robot} from "@vicons/fa";
import {Prompt, ReportAnalytics, ReportMoney, ReportSearch, TrendingUp} from "@vicons/tabler";
import {LocalFireDepartmentRound} from "@vicons/material";
import {AppsList20Regular, BoxSearch20Regular,SlideHide24Filled, CommentNote20Filled} from "@vicons/fluent";
import {FireFilled, MoneyCollectOutlined, NotificationFilled, StockOutlined} from "@vicons/antd";

const FloatingAgentAssistant = defineAsyncComponent(() => import('./components/FloatingAgentAssistant.vue'))
const SignalMonitorPanel = defineAsyncComponent(() => import('./components/SignalMonitorPanel.vue'))

const router = useRouter()
const loading = ref(true)
const loadingMsg = ref("加载数据中...")
const enableNews = ref(false)
const enableFund = ref(false)
// 「合约行情」菜单显隐：custom 编译隐藏（与"关于"页面同方向）；普通编译下
// 受设置页「启用合约行情」开关（enableContracts）控制
const enableContracts = ref(true)
const isCustomBuild = ref(false)
const enableAgent = ref(false)
const enableDarkTheme = ref(darkTheme)
const content = ref('未经授权,禁止商业目的!\n\n数据来源于网络,仅供参考;投资有风险,入市需谨慎')
const isFullscreen = ref(false)
const activeKey = ref('workspace')
const isTerminalRoute = ref(false)
function applyTheme(isDark) {
  enableDarkTheme.value = isDark ? darkTheme : null
  localStorage.setItem('terminal.theme', isDark ? 'dark' : 'light')
  document.documentElement.dataset.theme = isDark ? 'dark' : 'light'
  GetConfig().then(config => UpdateConfig({ ...config, darkTheme: isDark })).catch(err => console.error('Saving theme failed:', err))
}
const route = useRoute()
const TERMINAL_ROUTES = ['workspace', 'compare', 'marketTerminal', 'stockQuote', 'market', 'stock']
function updateRouteMode() { isTerminalRoute.value = TERMINAL_ROUTES.includes(String(route.name || '')); activeKey.value = String(route.name || 'workspace') }
watch(() => route.name, updateRouteMode)
// 路由变化时同步菜单高亮（如重定向、前进/后退）
const containerRef = ref({})
const realtimeProfit = ref(0)
const telegraph = ref([])
const groupList = ref([])
const officialStatement= ref("")
const marketStatus = ref('')
let marketStatusTimer = null

const investmentMottos = [
  "投资有风险，入市需谨慎",
  "别人贪婪我恐惧，别人恐惧我贪婪",
  "股市有风险，投资需谨慎",
  "不要把所有鸡蛋放在一个篮子里",
  "时间是优秀企业的朋友",
  "买股票就是买公司",
  "市场短期是投票机，长期是称重机",
  "保住本金是投资的第一要务",
  "在别人恐慌时贪婪，在别人贪婪时恐慌",
  "风险来自于你不知道自己在做什么",
  "价格是你付出的，价值是你得到的",
  "投资最重要的品质是耐心",
  "机会总是留给有准备的人",
  "知行合一，方能致远",
  "顺势而为，逆势而思",
  "投资是一场马拉松，不是百米冲刺",
  "独立思考是投资成功的关键",
  "市场永远在波动，但价值终将回归",
  "控制风险比追求收益更重要",
  "学习是最好的投资",
]
const currentMotto = ref(investmentMottos[Math.floor(Math.random() * investmentMottos.length)])

function refreshMotto() {
  currentMotto.value = investmentMottos[Math.floor(Math.random() * investmentMottos.length)]
}

function updateMarketStatus() {
  Promise.all([
    IsTradingTime().catch(() => false),
    IsHKTradingTime().catch(() => false),
    IsUSTradingTime().catch(() => false)
  ]).then(([cn, hk, us]) => {
    const parts = []
    parts.push(cn ? 'A股交易中' : 'A股休市')
    parts.push(hk ? '港股交易中' : '港股休市')
    parts.push(us ? '美股交易中' : '美股休市')
    marketStatus.value = parts.join(' | ')
    WindowSetTitle("go-stock " + marketStatus.value + " " + officialStatement.value + "  「" + currentMotto.value + "」  [数据来源于网络，仅供参考；投资有风险，入市需谨慎]")
  })
}

/** 用于功能权限：仅在赞助有效期内为解密等级，否则为 0（与 EffectiveSponsorVipStatus 一致） */

async function handleKlineAnalysisClick() {


  activeKey.value = 'klineAnalysis'
  router.push({ name: 'klineAnalysis' })
}

const menuOptions = ref([
  {
    label: () => h(RouterLink, { to: { name: 'workspace' } }, { default: () => '工作台' }),
    key: 'workspace',
    icon: renderIcon(AppsList20Regular),
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              to: {
                name: 'home',
                params: {},
              },
              onClick: () => {
                activeKey.value = 'home'
              },
            },
            {default: () => '首页',}
        ),
    key: 'home',
    icon: renderIcon(HomeOutline),
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              to: {
                name: 'stock',
                query: {
                  groupName: '全部',
                  groupId: 0,
                },
                params: {},
              },
              onClick: () => {
                activeKey.value = 'stock'
              },
            },
            {default: () => '股票自选',}
        ),
    key: 'stock',
    icon: renderIcon(StarOutline),
    children: [
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'stock',
                    query: {
                      groupName: '全部',
                      groupId: 0,
                    },
                  },
                  onClick: () => {
                    activeKey.value = 'stock'
                    EventsEmit("changeTab", {ID: 0, name: '全部'})
                  },
                },
                {default: () => '全部',}
            ),
        key: 0,
      }
    ],
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              href: '#',
              to: {
                name: 'market',
                params: {}
              },
              onClick: () => {
                activeKey.value = 'market'
                EventsEmit("changeMarketTab", {ID: 0, name: '市场快讯'})
              },
            },
            {default: () => '市场行情'}
        ),
    key: 'market',
    icon: renderIcon(NewspaperOutline),
    children: [
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "市场快讯",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '市场快讯'})
                  },
                },
                {default: () => '市场快讯',}
            ),
        key: 'market1',
        icon: renderIcon(NewspaperSharp),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "政策新闻",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '政策新闻'})
                  },
                },
                {default: () => '政策新闻',}
            ),
        key: 'market1_1',
        icon: renderIcon(DocumentTextOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {name: 'market', query: {name: '彭博市场'}},
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '彭博市场'})
                  },
                },
                {default: () => '彭博市场'}
            ),
        key: 'market_bloomberg',
        icon: renderIcon(NewspaperSharp),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "全球股指",
                    },
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '全球股指'})
                  },
                },
                {default: () => '全球股指',}
            ),
        key: 'market2',
        icon: renderIcon(BarChartSharp),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "重大指数",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '重大指数'})
                  },
                },
                {default: () => '重大指数',}
            ),
        key: 'market3',
        icon: renderIcon(AnalyticsOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "期指多空",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '期指多空'})
                  },
                },
                {default: () => '期指多空',}
            ),
        key: 'market3_1',
        icon: renderIcon(ScaleOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "行业排名",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '行业排名'})
                  },
                },
                {default: () => '行业排名',}
            ),
        key: 'market4',
        icon: renderIcon(Flag),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "个股资金流向",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '个股资金流向'})
                  },
                },
                {default: () => '个股资金流向',}
            ),
        key: 'market5',
        icon: renderIcon(Pulse),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "板块资金流向",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '板块资金流向'})
                  },
                },
                {default: () => '板块资金流向',}
            ),
        key: 'market5_1',
        icon: renderIcon(ReportMoney),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "概念资金流向",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '概念资金流向'})
                  },
                },
                {default: () => '概念资金流向',}
            ),
        key: 'market5_2',
        icon: renderIcon(TrendingUp),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "龙虎榜",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '龙虎榜'})
                  },
                },
                {default: () => '龙虎榜',}
            ),
        key: 'market6',
        icon: renderIcon(Dragon),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "游资动向",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '游资动向'})
                  },
                },
                {default: () => '游资动向',}
            ),
        key: 'market6_1',
        icon: renderIcon(Fire),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "个股研报",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '个股研报'})
                  },
                },
                {default: () => '个股研报',}
            ),
        key: 'market7',
        icon: renderIcon(StockOutlined),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "公司公告",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '公司公告'})
                  },
                },
                {default: () => '公司公告',}
            ),
        key: 'market8',
        icon: renderIcon(NotificationFilled),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "行业研究",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '行业研究'})
                  },
                },
                {default: () => '行业研究',}
            ),
        key: 'market9',
        icon: renderIcon(ReportSearch),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "当前热门",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '当前热门'})
                  },
                },
                {default: () => '当前热门',}
            ),
        key: 'market10',
        icon: renderIcon(Gripfire),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "名站优选",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '名站优选'})
                  },
                },
                {default: () => '名站优选',}
            ),
        key: 'market11',
        icon: renderIcon(FirefoxBrowser),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  href: '#',
                  to: {
                    name: 'market',
                    query: {
                      name: "融资融券",
                    }
                  },
                  onClick: () => {
                    activeKey.value = 'market'
                    EventsEmit("changeMarketTab", {ID: 0, name: '融资融券'})
                  },
                },
                {default: () => '融资融券',}
            ),
        key: 'market12',
        icon: renderIcon(Wallet),
      },
    ]
  },
  {
    label: () =>
        h(
            'div',
            {
              style: 'cursor: pointer; width: 100%;',
              onClick: () => { handleKlineAnalysisClick() },
            },
            {default: () => 'K线分析'}
        ),
    key: 'klineAnalysis',
    icon: renderIcon(StatsChartOutline),
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              to: {name: 'contracts'},
              onClick: () => {
                activeKey.value = 'contracts'
              },
            },
            {default: () => '合约行情'}
        ),
    show: !isCustomBuild.value && enableContracts.value,
    key: 'contracts',
    icon: renderIcon(SwapHorizontalOutline),
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              to: {
                name: 'fund',
                query: {
                  name: '基金自选',
                },
              },
              onClick: () => {
                activeKey.value = 'fund'
              },
            },
            {default: () => '基金自选',}
        ),
    show: enableFund.value,
    key: 'fund',
    icon: renderIcon(SparklesOutline),
    children: [
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {name: 'fund', query: {name: '基金自选'}},
                  onClick: () => {
                    activeKey.value = 'fund'
                    EventsEmit("changeFundTab", {name: '基金自选'})
                  },
                },
                {default: () => '基金自选'}
            ),
        key: 'fundFollow',
        icon: renderIcon(StarOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {name: 'fund', query: {name: '基金排行'}},
                  onClick: () => {
                    activeKey.value = 'fund'
                    EventsEmit("changeFundTab", {name: '基金排行'})
                  },
                },
                {default: () => '基金排行'}
            ),
        key: 'fundRanking',
        icon: renderIcon(TrendingUp),
      },
    ]
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              to: {
                name: 'dailyReview',
                params: {},
              },
              onClick: () => {
                activeKey.value = 'dailyReview'
              },
            },
            {default: () => '复盘策略'}
        ),
    key: 'reviewStrategy',
    icon: renderIcon(CalendarOutline),
    children: [
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'dailyReview',
                    params: {},
                  },
                  onClick: () => {
                    activeKey.value = 'dailyReview'
                  },
                },
                {default: () => '每日复盘'}
            ),
        key: 'dailyReview',
        icon: renderIcon(AnalyticsOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'morningStrategy',
                    params: {},
                  },
                  onClick: () => {
                    activeKey.value = 'morningStrategy'
                  },
                },
                {default: () => '盘前策略'}
            ),
        key: 'morningStrategy',
        icon: renderIcon(TimeOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'promptBacktest',
                    params: {},
                  },
                  onClick: () => {
                    activeKey.value = 'promptBacktest'
                  },
                },
                {default: () => '提示词回测(beta)'}
            ),
        key: 'promptBacktest',
        icon: renderIcon(StatsChartOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'recommendBacktestStats',
                    params: {},
                  },
                  onClick: () => {
                    activeKey.value = 'recommendBacktestStats'
                  },
                },
                {default: () => '推荐回测统计'}
            ),
        key: 'recommendBacktestStats',
        icon: renderIcon(AnalyticsOutline),
      },
    ]
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              to: {
                name: 'agent',
                query: {
                  name:"Ai智能体",
                },
                onClick: () => {
                  activeKey.value = 'agent'
                },
              }
            },
            {default: () => 'Ai智能体'}
        ),
    key: 'agent',
    show:enableAgent.value,
    icon: renderIcon(Robot),
  },
    {
      label: () =>
          h(
              RouterLink,
              {
                to: {
                  name: 'research',
                  query: {
                    name:"研究中心",
                  },
                },
                onClick: () => {
                  activeKey.value = 'research'
                  setTimeout(() => {
                    EventsEmit("changeResearchTab", {ID: 0, name: 'AI分析报告'})
                  }, 100)
                },
              },
              {default: () => '研究中心'}
          ),
      key: 'research',
      icon: renderIcon(FlaskOutline),
      children:[
          {
            label: () =>
                h(
                    RouterLink,
                    {
                      to: {
                        name: 'research',
                        query: {
                          name:"AI分析报告",
                        },
                      },
                      onClick: () => {
                        activeKey.value = 'research'
                        setTimeout(() => {
                          EventsEmit("changeResearchTab", {ID: 0, name: 'AI分析报告'})
                        }, 100)
                      },
                    },
                    {default: () => 'AI分析报告'}
                ),
            key: 'research1',
            icon: renderIcon(ReportAnalytics),
          },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"股票推荐记录",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 1, name: '股票推荐记录'})
                      }, 100)
                    },
                  },
                  {default: () => '股票推荐记录'}
              ),
          key: 'research2',
          icon: renderIcon(Star),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"异动监控",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 2, name: '异动监控'})
                      }, 100)
                    },
                  },
                  {default: () => '异动监控'}
              ),
          key: 'stockChanges',
          icon: renderIcon(TrendingUp),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"通达信异动",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 2, name: '通达信异动'})
                      }, 100)
                    },
                  },
                  {default: () => '通达信异动'}
              ),
          key: 'tdxUnusual',
          icon: renderIcon(FlashOutline),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"涨停梯队",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 9, name: '涨停梯队'})
                      }, 100)
                    },
                  },
                  {default: () => '涨停梯队'}
              ),
          key: 'uplimitLadder',
          icon: renderIcon(LocalFireDepartmentRound),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"提示词模板",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 3, name: '提示词模板'})
                      }, 100)
                    },
                  },
                  {default: () => '提示词模板'}
              ),
          key: 'research3',
          icon: renderIcon(Prompt),
        },


        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"形态选股",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 3, name: '形态选股'})
                      }, 100)
                    },
                  },
                  {default: () => '形态选股'}
              ),
          key: 'research4',
          icon: renderIcon(SearchOutline),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"指标选股",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 0, name: '指标选股'})
                      }, 100)
                    },
                  },
                  {default: () => '指标选股'}
              ),
          key: 'research_select_stock',
          icon: renderIcon(BoxSearch20Regular),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"定时任务",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 5, name: '定时任务'})
                      }, 100)
                    },
                  },
                  {default: () => '定时任务'}
              ),
          key: 'research5',
          icon: renderIcon(TimeOutline),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"交易日志",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 6, name: '交易日志'})
                      }, 100)
                    },
                  },
                  {default: () => '交易日志(beta)'}
              ),
          key: 'research6',
          icon: renderIcon(MoneyCollectOutlined),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                      query: {
                        name:"每日操作计划",
                      },
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 7, name: '每日操作计划'})
                      }, 100)
                    },
                  },
                  {default: () => '每日操作计划'}
              ),
          key: 'dailyOperationPlan',
          icon: renderIcon(CalendarOutline),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 7, name: 'MCP服务'})
                      }, 100)
                    },
                  },
                  {default: () => 'MCP服务'}
              ),
          key: 'mcpServers',
          icon: renderIcon(ServerOutline),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 8, name: '技能管理'})
                      }, 100)
                    },
                  },
                  {default: () => '技能管理'}
              ),
          key: 'skills',
          icon: renderIcon(FlashOutline),
        },
        {
          label: () =>
              h(
                  RouterLink,
                  {
                    to: {
                      name: 'research',
                    },
                    onClick: () => {
                      activeKey.value = 'research'
                      setTimeout(() => {
                        EventsEmit("changeResearchTab", {ID: 9, name: '知识库管理'})
                      }, 100)
                    },
                  },
                  {default: () => '知识库管理'}
              ),
          key: 'knowledgeBase',
          icon: renderIcon(BookOutline),
        },
      ],
    },
  {
    label: '设置',
    key: 'settings',
    icon: renderIcon(SettingsOutline),
    children: [
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'settings',
                    query: {
                      name:"设置",
                    },
                  },
                  onClick: () => {
                    activeKey.value = 'settings'
                  },
                },
                {default: () => '基础设置'}
            ),
        key: 'settings',
        icon: renderIcon(SettingsOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'aiConfigs',
                    query: {
                      name:"AI模型服务",
                    },
                  },
                  onClick: () => {
                    activeKey.value = 'aiConfigs'
                  },
                },
                {default: () => 'AI模型服务'}
            ),
        key: 'aiConfigs',
        icon: renderIcon(SparklesOutline),
      },
      {
        label: () =>
            h(
                RouterLink,
                {
                  to: {
                    name: 'userProfile',
                    query: {
                      name:"我的画像",
                    },
                  },
                  onClick: () => {
                    activeKey.value = 'userProfile'
                  },
                },
                {default: () => '我的画像'}
            ),
        key: 'userProfile',
        icon: renderIcon(BookmarkOutline),
      },
    ],
  },
  {
    label: () =>
        h(
            RouterLink,
            {
              to: {
                name: 'about',
                query: {
                  name:"关于",
                }
              },
              onClick: () => {
                activeKey.value = 'about'
              },
            },
            {default: () => '关于'}
        ),
    key: 'about',
    icon: renderIcon(LogoGithub),
    show: true,
  },
  {
    show:false,
    label: () => h("a", {
      href: '#',
      onClick: toggleFullscreen,
      title: '全屏 Ctrl+F 退出全屏 Esc',
    }, {default: () => isFullscreen.value ? '取消全屏' : '全屏'}),
    key: 'full',
    icon: renderIcon(ExpandOutline),
  },
  // {
  //   label: ()=> h("a", {
  //     href: 'javascript:void(0)',
  //     style: 'cursor: move;',
  //     onClick: toggleStartMoveWindow,
  //   }, { default: () => '移动' }),
  //   key: 'move',
  //   icon: renderIcon(MoveOutline),
  // },
  {
    label: () => h("a", {
      href: '#',
      onClick: Hide,
    }, {default: () => '隐藏至托盘区'}),
    key: 'hide',
    icon: renderIcon(SlideHide24Filled),
  },
  {
    label: () => h("a", {
      href: '#',
      onClick: Quit,
    }, {default: () => '退出程序'}),
    key: 'exit',
    icon: renderIcon(PowerOutline),
  },
])

// 重建"股票自选"菜单的分组子项（保留"全部"，用最新分组列表替换其余子项）
function refreshStockGroupMenu() {
  GetGroupList().then(result => {
    groupList.value = result
    menuOptions.value.forEach((item) => {
      if (item.key === 'stock') {
        const allItem = item.children.find(c => c.key === 0)
        item.children = allItem ? [allItem] : []
        item.children.push(...groupList.value.map(g => {
          return {
            label: () =>
                h(
                    RouterLink,
                    {
                      to: {
                        name: 'stock',
                        query: {
                          groupName: g.name,
                          groupId: g.ID,
                        },
                      },
                      onClick: () => {
                        activeKey.value = 'stock'
                        setTimeout(() => {
                          EventsEmit("changeTab", g)
                        }, 100)
                      },
                    },
                    {default: () => g.name,}
                ),
            key: g.ID,
          }
        }))
      }
    })
  }).catch(err => {
    console.error("refreshStockGroupMenu error:", err)
  })
}

function renderIcon(icon) {
  return () => h(NIcon, null, {default: () => h(icon)})
}

function toggleFullscreen(e) {
  activeKey.value = 'full'
  //console.log(e)
  if (isFullscreen.value) {
    WindowUnfullscreen()
    //e.target.innerHTML = '全屏'
  } else {
    WindowFullscreen()
    // e.target.innerHTML = '取消全屏'
  }
  isFullscreen.value = !isFullscreen.value
}

// const drag = ref(false)
// const lastPos= ref({x:0,y:0})
// function toggleStartMoveWindow(e) {
//   drag.value=!drag.value
//   lastPos.value={x:e.clientX,y:e.clientY}
// }
// function dragstart(e) {
//   if (drag.value) {
//     let x=e.clientX-lastPos.value.x
//     let y=e.clientY-lastPos.value.y
//     WindowGetPosition().then((pos) => {
//       WindowSetPosition(pos.x+x,pos.y+y)
//     })
//   }
// }
// window.addEventListener('mousemove', dragstart)

EventsOn("realtime_profit", (data) => {
  realtimeProfit.value = data
})
EventsOn("telegraph", (data) => {
  telegraph.value = data
})

EventsOn("loadingMsg", (data) => {
  if(data==="done"){
    loadingMsg.value = "加载完成..."
    EventsEmit("loadingDone", "app")
    loading.value  = false
  }else{
    loading.value  = true
    loadingMsg.value = data
  }
})

setTimeout(() => {
  if (loading.value) {
    loading.value = false
    loadingMsg.value = "加载完成..."
    EventsEmit("loadingDone", "app")
  }
}, 8000)

onBeforeUnmount(() => {
  if (marketStatusTimer) {
    clearInterval(marketStatusTimer)
    marketStatusTimer = null
  }
  EventsOff("realtime_profit")
  EventsOff("loadingMsg")
  EventsOff("telegraph")
  EventsOff("newsPush")
  EventsOff("dailyReviewGenerated")
  EventsOff("morningStrategyGenerated")
  EventsOff("groupListChanged")

})

window.onerror = function (msg, source, lineno, colno, error) {
  // Chromium emits this expected warning when a ResizeObserver callback causes another layout pass.
  // It is already prevented in main.js; do not forward it as an application error.
  if (String(msg || '').includes('ResizeObserver loop completed with undelivered notifications')) return true
  // 将错误信息发送给后端
  EventsEmit("frontendError", {
    page: "App.vue",
    message: msg,
    source: source,
    lineno: lineno,
    colno: colno,
    error: error ? error.stack : null,
  });
  return true;
};

onBeforeMount(() => {
  GetVersionInfo().then(result => {
    if(result.officialStatement){
      content.value = result.officialStatement+"\n\n"+content.value
    }
    officialStatement.value = result.officialStatement || ""
    isCustomBuild.value = result.customBuild === true
    if (result.customBuild) {
      // 定制版本编译（wails build -tags custom）：隐藏"关于"与"合约行情"菜单
      menuOptions.value.forEach((item) => {
        if (item.key === 'about' || item.key === 'contracts') {
          item.show = false
        }
      })
    }
    updateMarketStatus()
  }).catch(err => {
    console.error("GetVersionInfo error:", err)
  })

  refreshStockGroupMenu()
  // 监听分组变化（新增/改名/删除），实时刷新菜单栏
  EventsOn("groupListChanged", () => {
    refreshStockGroupMenu()
  })


  GetConfig().then((res) => {
    enableFund.value = res.enableFund
    enableAgent.value = res.enableAgent
    enableContracts.value = res.enableContracts !== false

    menuOptions.value.filter((item) => {
      if (item.key === 'fund') {
        item.show = res.enableFund
      }
      if (item.key === 'agent') {
        item.show = res.enableAgent
      }
      if (item.key === 'contracts') {
        item.show = !isCustomBuild.value && enableContracts.value
      }
    })

    const savedTheme = localStorage.getItem('terminal.theme')
    const dark = savedTheme === null ? (res.darkTheme !== false) : savedTheme === 'dark'
    enableDarkTheme.value = dark ? darkTheme : null
    document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  }).catch(err => {
    console.error("GetConfig error:", err)
  })
})

onMounted(() => {
  updateRouteMode()
  updateMarketStatus()
  marketStatusTimer = setInterval(() => {
    refreshMotto()
    updateMarketStatus()
  }, 60000)
  GetConfig().then((res) => {
    if (res.enableNews) {
      enableNews.value = true
    }
    enableFund.value = res.enableFund
    enableAgent.value = res.enableAgent
    enableContracts.value = res.enableContracts !== false
    const {notification, dialog } =createDiscreteApi(["notification","dialog"], {
      configProviderProps: {
        theme: enableDarkTheme.value ? darkTheme : lightTheme ,
        max: 3,
      },
    })
    EventsOn("newsPush", (data) => {
      //console.log(data)
      // 多行内容（如通达信异动每条一行）：不折行，卡片宽度自适应最长一行，限高滚动；
      // 携带 lines（text+trend）时按行着色：利好红字、利空绿字
      const isMultiLine = data.content && String(data.content).includes("\n")
      const renderContent = (color, source) => () => {
        const baseStyle = {
          "text-align": "left",
          "font-size": "14px",
          "color": color,
          "white-space": isMultiLine ? "pre" : "pre-line",
          // 多行（如通达信异动每条一行）不折行、按最长一行撑开卡片并限高滚动；
          // 单段新闻限宽折行，避免 width:max-content 把通知卡片撑满整屏
          ...(isMultiLine ? {"max-height": "260px", "overflow": "auto"} : {"max-width": "480px"}),
        }
        if (Array.isArray(data.lines) && data.lines.length > 0) {
          const lineColor = (trend) => trend === 1 ? "#ef4444" : trend === -1 ? "#22c55e" : color
          return h('div', {style: baseStyle},
            {default: () => data.lines.map(l => h('div', {style: {"white-space": "pre", "color": lineColor(l.trend)}}, {default: () => l.text}))})
        }
        return h('div', {style: baseStyle}, {default: () => data.content})
      }
      if(data.isRed){
        notification.create({
          //type:"error",
         // avatar: () => h(NIcon,{component:Notifications,color:"red"}),
          title: data.time,
          content: renderContent("#f67979"),
          meta: () => h(NText,{type:"warning"}, { default: () => data.source}),
          duration:1000*40,
        })
      }else{
         notification.create({
          //type:"info",
          //avatar: () => h(NIcon,{component:Notifications}),
          title: data.time,
          content: renderContent(data.source==="go-stock"?"#F98C24":"#549EC8"),
          meta: () => h(NText,{type:"warning"}, { default: () => data.source}),
          duration:1000*30 ,
        })
      }
    })

    EventsOn("dailyReviewGenerated", (data) => {
      if (!data) return
      if (data.status === 'failed') {
        notification.create({
          title: `每日复盘生成失败（${data.date}）`,
          content: () => h('div', {style: {"text-align": "left", "font-size": "14px", "color": "#f67979"}},
              {default: () => data.errorMessage || '未知错误'}),
          duration: 1000 * 30,
        })
      } else if (data.status === 'success') {
        notification.create({
          title: `每日复盘已生成（${data.date}）`,
          content: () => h('div', {style: {"text-align": "left", "font-size": "14px"}},
              {default: () => data.summary || ''}),
          duration: 1000 * 30,
        })
      }
    })

    EventsOn("morningStrategyGenerated", (data) => {
      if (!data) return
      if (data.status === 'failed') {
        notification.create({
          title: `盘前策略生成失败（${data.date}）`,
          content: () => h('div', {style: {"text-align": "left", "font-size": "14px", "color": "#f67979"}},
              {default: () => data.errorMessage || '未知错误'}),
          duration: 1000 * 30,
        })
      } else if (data.status === 'success') {
        notification.create({
          title: `盘前策略已生成（${data.date}）`,
          content: () => h('div', {style: {"text-align": "left", "font-size": "14px"}},
              {default: () => data.summary || ''}),
          duration: 1000 * 30,
        })
      }
    })

    // 更新安装就绪，弹出对话框让用户选择是否立即重启生效

  }).catch(err => {
    console.error("GetConfig(onMounted) error:", err)
  })
})
</script>
<template>
  <n-config-provider ref="containerRef" class="app-config-provider" :theme="enableDarkTheme" :locale="zhCN" :date-locale="dateZhCN">
    <n-message-provider>
      <n-notification-provider>
        <n-modal-provider>
          <n-dialog-provider>
            <n-watermark
                class="app-shell" :class="{ 'app-shell--terminal': isTerminalRoute }"
                :content="''"
                cross
                selectable
                :font-size="16"
                :line-height="16"
                :width="500"
                :height="400"
                :x-offset="50"
                :y-offset="150"
                :rotate="-15"
            >
              <FloatingAgentAssistant v-if="route.name !== 'marketTerminal'" />
              <!-- 信号监控面板在 custom 编译中保留（面板内部自行隐藏 OKX 双池页签与自动交易流水）；
                   普通编译完整显示 -->
              <SignalMonitorPanel v-if="route.name !== 'marketTerminal'" />
              <div class="app-layout" :class="{ 'app-layout--terminal': isTerminalRoute }">
                <n-spin :show="loading" class="app-main">
                  <template #description>
                    {{ loadingMsg }}
                  </template>
                  <n-marquee :speed="100" class="app-marquee"
                             v-if="(telegraph.length>0)&&(enableNews)">
                    <n-tag type="warning" v-for="item in telegraph" style="margin-right: 10px">
                      {{ item }}
                    </n-tag>
                  </n-marquee>
                  <div class="app-content" :class="{ 'app-content--fixed': route.name === 'klineAnalysis' }">
                    <div class="app-route-host">
                      <n-skeleton v-if="loading" height="100%" />
                      <div v-else class="app-route-page">
                        <TerminalShell v-if="isTerminalRoute" :dark="!!enableDarkTheme" @toggle-theme="applyTheme(!enableDarkTheme)" @fullscreen="toggleFullscreen">
                          <RouterView v-bind="route.name === 'workspace' ? { dark: !!enableDarkTheme } : { darkTheme: !!enableDarkTheme }" />
                        </TerminalShell>
                        <RouterView v-else/>
                      </div>
                    </div>
                  </div>
                </n-spin>
                <div class="app-navigation">
                  <n-card size="small" style="--wails-draggable:no-drag">
                    <n-menu style="font-size: 18px;"
                            v-model:value="activeKey"
                            mode="horizontal"
                            :options="menuOptions"
                            :dropdown-props="{ menuProps: () => ({ style: 'max-height: 60vh; overflow-y: auto;' }) }"
                            responsive
                    />
                  </n-card>
                </div>
              </div>
            </n-watermark>
          </n-dialog-provider>
        </n-modal-provider>
      </n-notification-provider>
    </n-message-provider>
  </n-config-provider>
</template>
<style>
/* newsPush 通知卡片宽度自适应内容长度：多行通知（如通达信异动）不折行、按最长一行撑开 */
.n-notification-container .n-notification {
  width: max-content !important;
  max-width: calc(100vw - 48px);
}
.app-shell,
.app-config-provider,
.app-layout {
  width: 100%;
  height: 100%;
  min-height: 0;
}
.app-layout {
  display: grid;
  grid-template-rows: minmax(0, 1fr) auto;
  overflow: hidden;
}
.app-layout--terminal { grid-template-rows: minmax(0, 1fr); }
.app-shell--terminal .edge-trigger { display: none !important; }
.app-layout--terminal .app-navigation { display: none; }
.app-layout--terminal .app-content, .app-layout--terminal .app-route-page { overflow: hidden; }
.app-main {
  min-height: 0;
  height: 100%;
  overflow: hidden;
}
.app-main > .n-spin-content {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.app-marquee {
  position: relative;
  flex: 0 0 auto;
  top: 0;
  z-index: 19;
  width: 100%;
}
.app-content {
  flex: 1 1 0;
  width: 100%;
  height: auto;
  min-height: 0;
  overflow: hidden;
}
.app-route-host {
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  overscroll-behavior: contain;
}
.app-route-page {
  width: 100%;
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
  overflow-x: hidden;
  overflow-y: auto;
  scrollbar-width: none;
}
.app-route-page::-webkit-scrollbar {
  display: none;
}
.app-content--fixed .app-route-page {
  overflow: hidden;
}
.app-route-page > .n-card {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.app-route-page > .n-card > .n-card-content,
.app-route-page > .n-tabs {
  flex: 1 1 0;
  min-height: 0;
}
.app-route-page > .n-card > .n-card-content {
  overflow: auto;
  scrollbar-width: none;
}
.app-route-page > .n-card > .n-card-content::-webkit-scrollbar {
  display: none;
}
.app-route-page > .n-tabs,
.app-route-page > .n-card > .n-card-content > .n-tabs {
  height: 100%;
  display: flex;
  flex-direction: column;
}
.app-route-page > .n-tabs > .n-tabs-nav,
.app-route-page > .n-card > .n-card-content > .n-tabs > .n-tabs-nav {
  flex: 0 0 auto;
}
.app-route-page > .n-tabs > .n-tabs-pane-wrapper,
.app-route-page > .n-card > .n-card-content > .n-tabs > .n-tabs-pane-wrapper {
  flex: 1 1 0;
  min-height: 0;
}
.app-route-page .n-tabs-pane-wrapper > .n-tab-pane {
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
  overflow-x: hidden;
  overflow-y: auto;
}
.app-navigation {
  position: relative;
  z-index: 9;
  width: 100%;
  min-width: 0;
}

/* 全局滚动条美化：细滚动条 + 半透明圆角滑块，明暗主题通用 */
* {
  scrollbar-width: thin;
  scrollbar-color: rgba(128, 128, 128, 0.4) transparent;
}
*::-webkit-scrollbar {
  width: 8px;
  height: 8px;
}
*::-webkit-scrollbar-track {
  background: transparent;
}
*::-webkit-scrollbar-thumb {
  background-color: rgba(128, 128, 128, 0.4);
  border-radius: 8px;
  border: 2px solid transparent;
  background-clip: padding-box;
}
*::-webkit-scrollbar-thumb:hover {
  background-color: rgba(128, 128, 128, 0.75);
}
*::-webkit-scrollbar-corner {
  background: transparent;
}

/* 菜单/下拉弹出层滚动条样式（naive-ui 弹出层渲染到 body，需全局作用域） */
.n-dropdown-menu,
.n-dropdown-menu .n-vm-list,
.n-base-select-menu,
.n-base-select-menu .n-vm-list {
  scrollbar-width: thin;
  scrollbar-color: rgba(128, 128, 128, 0.45) transparent;
}
.n-dropdown-menu::-webkit-scrollbar,
.n-dropdown-menu .n-vm-list::-webkit-scrollbar,
.n-dropdown-menu .n-scrollbar-container::-webkit-scrollbar,
.n-base-select-menu::-webkit-scrollbar,
.n-base-select-menu .n-vm-list::-webkit-scrollbar,
.n-base-select-menu .n-scrollbar-container::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}
.n-dropdown-menu::-webkit-scrollbar-thumb,
.n-dropdown-menu .n-vm-list::-webkit-scrollbar-thumb,
.n-dropdown-menu .n-scrollbar-container::-webkit-scrollbar-thumb,
.n-base-select-menu::-webkit-scrollbar-thumb,
.n-base-select-menu .n-vm-list::-webkit-scrollbar-thumb,
.n-base-select-menu .n-scrollbar-container::-webkit-scrollbar-thumb {
  background-color: rgba(128, 128, 128, 0.45);
  border-radius: 3px;
}
.n-dropdown-menu::-webkit-scrollbar-thumb:hover,
.n-dropdown-menu .n-vm-list::-webkit-scrollbar-thumb:hover,
.n-dropdown-menu .n-scrollbar-container::-webkit-scrollbar-thumb:hover,
.n-base-select-menu::-webkit-scrollbar-thumb:hover,
.n-base-select-menu .n-vm-list::-webkit-scrollbar-thumb:hover,
.n-base-select-menu .n-scrollbar-container::-webkit-scrollbar-thumb:hover {
  background-color: rgba(128, 128, 128, 0.7);
}
.n-dropdown-menu::-webkit-scrollbar-track,
.n-dropdown-menu .n-vm-list::-webkit-scrollbar-track,
.n-dropdown-menu .n-scrollbar-container::-webkit-scrollbar-track,
.n-base-select-menu::-webkit-scrollbar-track,
.n-base-select-menu .n-vm-list::-webkit-scrollbar-track,
.n-base-select-menu .n-scrollbar-container::-webkit-scrollbar-track {
  background: transparent;
}
</style>


