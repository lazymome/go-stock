import {
  AddStockGroup,
  Follow,
  GetFollowList,
  GetFollowStockInfos,
  GetGroupList,
  GetIndexQuotes,
  GetMarketCloudSnapshot,
  GetMarketTurnoverStats,
  GetStockKLineWithFallback,
  GetStockList,
  GetStockMinutePriceLineData,
  GetStockRealTimePrice,
  GetStocksRealtimeQuotes,
  GetStocksRealtimeQuoteBatch,
  GetTdxMinuteTimeData,
  IsTradingTime,
  UnFollow,
} from '../../wailsjs/go/main/App'
import {
  inferMarket,
  normalizePureCode,
  toExchangeSuffix,
  toPrefixedCode,
} from '../utils/symbol'

// 短期请求去重缓存（避免多面板同时请求同一标的导致重复打后端）
const inflightCache = new Map()
const shortTtlCache = new Map()

function getWailsAvailable() {
  return typeof window !== 'undefined' && Boolean(window.go?.main?.App)
}

function dedupeRequest(key, ttlMs, fn) {
  const now = Date.now()
  const cached = shortTtlCache.get(key)
  if (cached && now - cached.at < ttlMs) {
    return Promise.resolve(cached.data)
  }
  if (inflightCache.has(key)) {
    return inflightCache.get(key)
  }
  const p = Promise.resolve()
    .then(fn)
    .then((data) => {
      if (ttlMs > 0) {
        shortTtlCache.set(key, { at: Date.now(), data })
      }
      return data
    })
    .finally(() => {
      inflightCache.delete(key)
    })
  inflightCache.set(key, p)
  return p
}

export function normalizeQuoteRecord(raw, fallbackCode = '', fallbackName = '') {
  if (!raw || typeof raw !== 'object') return null
  const code = toPrefixedCode(raw.code || raw.stockCode || raw.StockCode || raw.symbol || fallbackCode)
  const price = Number(raw.price ?? raw['当前价格'] ?? raw.close ?? raw.last ?? 0)
  const preClose = Number(raw.preClose ?? raw['昨收'] ?? raw['昨日收盘价'] ?? 0)
  let changePercent = Number(raw.changePercent ?? raw['涨跌幅'] ?? raw.pct ?? 0)
  if (!changePercent && price > 0 && preClose > 0) {
    changePercent = ((price - preClose) / preClose) * 100
  }
  const changeAmount = price > 0 && preClose > 0 ? price - preClose : Number(raw.changeAmount ?? raw['涨跌额'] ?? 0)
  return {
    symbol: code,
    pureCode: normalizePureCode(code),
    tsCode: toExchangeSuffix(code),
    market: inferMarket(code),
    name: String(raw.name || raw['股票名称'] || fallbackName || code).trim(),
    price,
    preClose,
    open: Number(raw.open ?? raw['今开'] ?? raw['今日开盘价'] ?? 0),
    high: Number(raw.high ?? raw['最高'] ?? raw['今日最高价'] ?? 0),
    low: Number(raw.low ?? raw['最低'] ?? raw['今日最低价'] ?? 0),
    volume: Number(raw.volume ?? raw['成交量'] ?? 0),
    amount: Number(raw.amount ?? raw['成交额'] ?? 0),
    turnoverRate: Number(raw.turnoverRate ?? raw['换手率'] ?? 0),
    pe: Number(raw.pe ?? raw['市盈率'] ?? 0),
    changePercent,
    changeAmount,
    time: raw.time || raw['时间'] || '',
    date: raw.date || raw['日期'] || '',
    source: String(raw.source || ''),
    receivedAt: raw.receivedAt || '',
    raw,
  }
}

export function createLatestRequestGuard() {
  let seq = 0
  return {
    next() {
      seq += 1
      return seq
    },
    isLatest(token) {
      return token === seq
    },
  }
}

export async function searchStocks(keyword, limit = 20) {
  const q = String(keyword || '').trim()
  if (!q) return []
  if (!getWailsAvailable()) {
    throw new Error('Wails 桌面接口尚未就绪')
  }
  const list = await dedupeRequest(`search:${q}`, 1500, () => GetStockList(q))
  return (Array.isArray(list) ? list : []).slice(0, limit).map((item) => {
    const code = toPrefixedCode(item.ts_code || item.symbol)
    return {
      symbol: code,
      pureCode: normalizePureCode(code),
      tsCode: toExchangeSuffix(code),
      market: inferMarket(code),
      name: item.name || item.ts_code || code,
      industry: item.industry || '',
      area: item.area || '',
    }
  })
}

export async function getQuote(stockCode, stockName = '') {
  const prefixed = toPrefixedCode(stockCode)
  if (!prefixed) return null
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')
  const raw = await dedupeRequest(`quote:${prefixed}`, 1500, () => GetStockRealTimePrice(prefixed))
  return normalizeQuoteRecord(raw, prefixed, stockName)
}

export async function getBatchQuotes(codes = []) {
  const normalized = codes.map((c) => toPrefixedCode(c)).filter(Boolean)
  if (!normalized.length) return []
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')
  const list = await GetStocksRealtimeQuotes(normalized)
  return (Array.isArray(list) ? list : []).map((item) => normalizeQuoteRecord(item)).filter(Boolean)
}

export async function getWatchlistQuoteBatch(codes = []) {
  const normalized = codes.map((c) => toPrefixedCode(c)).filter(Boolean)
  if (!normalized.length) return { items: [], status: 'empty', error: '' }
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')
  const batch = await GetStocksRealtimeQuoteBatch(normalized)
  return {
    items: (Array.isArray(batch?.items) ? batch.items : []).map((item) => normalizeQuoteRecord(item)).filter(Boolean),
    status: String(batch?.status || 'unavailable'),
    error: String(batch?.error || ''),
  }
}

export async function getMinuteLine(stockCode, stockName = '') {
  const prefixed = toPrefixedCode(stockCode)
  if (!prefixed) return { items: [], preClose: 0, date: '', source: 'none' }
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')

  return dedupeRequest(`minute:${prefixed}`, 2500, async () => {
    // 优先尝试 GetTdxMinuteTimeData（结构化含均价/昨收），失败或空再回退 GetStockMinutePriceLineData
    try {
      const tdx = await GetTdxMinuteTimeData(prefixed)
      if (tdx && Array.isArray(tdx.items) && tdx.items.length > 0) {
        return {
          symbol: prefixed,
          date: tdx.date || '',
          preClose: Number(tdx.preClose || 0),
          open: Number(tdx.open || 0),
          high: Number(tdx.high || 0),
          low: Number(tdx.low || 0),
          close: Number(tdx.close || 0),
          items: tdx.items.map((pt) => ({
            time: pt.time || '',
            price: Number(pt.price || 0),
            avgPrice: Number(pt.avgPrice || pt.avg || 0),
            volume: Number(pt.vol ?? pt.volume ?? 0),
            amount: Number(pt.amount || 0),
          })),
          source: tdx.source || '通达信行情',
          receivedAt: tdx.receivedAt || '',
          latestSampleTime: tdx.items.at(-1)?.time || '',
        }
      }
    } catch {
      // fallback below
    }

    const res = await GetStockMinutePriceLineData(prefixed, stockName || prefixed)
    const rawList = Array.isArray(res?.priceData) ? res.priceData : []
    const items = rawList
      .map((pt) => {
        if (Array.isArray(pt)) {
          return {
            time: String(pt[0] || ''),
            price: Number(pt[1] || 0),
            avgPrice: Number(pt[2] || pt[1] || 0),
            volume: Number(pt[3] || 0),
          }
        }
        return {
          time: String(pt.time || pt.Time || ''),
          price: Number(pt.price ?? pt.Price ?? 0),
          avgPrice: Number(pt.avgPrice ?? pt.avg ?? pt.price ?? 0),
          volume: Number(pt.volume ?? pt.vol ?? 0),
        }
      })
      .filter((pt) => pt.time && pt.price > 0)

    return {
      symbol: prefixed,
      date: res?.date || '',
      preClose: Number(res?.preClose || 0),
      items,
      source: res?.source || (items.length ? '未知行情源' : 'none'),
      receivedAt: res?.receivedAt || '',
      latestSampleTime: items.at(-1)?.time || '',
    }
  })
}

export async function getKline(stockCode, stockName = '', klt = '101', limit = 240, adjustFlag = 'qfq') {
  const prefixed = toPrefixedCode(stockCode)
  if (!prefixed) return { data: [], source: 'none' }
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')
  const result = await GetStockKLineWithFallback(prefixed, stockName || prefixed, String(klt), limit, adjustFlag)
  return result || { data: [], source: '', latestBarTime: '', receivedAt: '' }
}

export async function getGroups() {
  if (!getWailsAvailable()) return []
  const list = await GetGroupList()
  return Array.isArray(list) ? list : []
}

export async function getWatchlist(groupId = 0) {
  if (!getWailsAvailable()) return []
  try {
    const infos = await GetFollowStockInfos(Number(groupId || 0))
    if (Array.isArray(infos) && infos.length > 0) {
      return infos.map((item) => normalizeQuoteRecord(item)).filter(Boolean)
    }
  } catch {
    // fallback to basic follow list
  }
  const basic = await GetFollowList(Number(groupId || 0))
  return (Array.isArray(basic) ? basic : [])
    .map((item) =>
      normalizeQuoteRecord(
        {
          code: item.StockCode || item.stockCode,
          name: item.Name || item.name,
          price: item.Price || 0,
          preClose: item.PreClose || 0,
        },
        item.StockCode || item.stockCode,
        item.Name || item.name,
      ),
    )
    .filter(Boolean)
}

export async function followStock(stockCode) {
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')
  return Follow(toPrefixedCode(stockCode))
}

export async function unfollowStock(stockCode) {
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')
  return UnFollow(toPrefixedCode(stockCode))
}

export async function addStockToGroup(groupId, stockCode) {
  if (!getWailsAvailable()) throw new Error('Wails 桌面接口尚未就绪')
  return AddStockGroup(Number(groupId), toPrefixedCode(stockCode))
}

export async function getMarketOverview() {
  if (!getWailsAvailable()) return { indices: [], turnover: null }
  const [indices, turnover] = await Promise.all([
    GetIndexQuotes().catch(() => []),
    GetMarketTurnoverStats().catch(() => null),
  ])
  return { indices: Array.isArray(indices) ? indices : [], turnover }
}

export async function getMarketCloud(scope = 'all') {
  if (!getWailsAvailable()) return null
  return dedupeRequest(`cloud:${scope}`, 4000, () => GetMarketCloudSnapshot(scope))
}

export async function checkIsTradingTime() {
  if (!getWailsAvailable()) return false
  return IsTradingTime().catch(() => false)
}
