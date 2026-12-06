/**
 * 统一 A 股/港美股标的编码标准化与市场识别工具
 */

/**
 * 提取 6 位纯数字（A股）或保留原始代码主体
 * @param {string} code
 * @returns {string}
 */
export function normalizePureCode(code) {
  const raw = String(code || '').trim()
  if (!raw) return ''
  const upper = raw.toUpperCase()
  const aMatch = upper.match(/(?:SH|SZ|BJ)?(\d{6})(?:\.(?:SH|SZ|BJ))?/)
  if (aMatch && !upper.includes('.HK') && !upper.startsWith('HK')) {
    return aMatch[1]
  }
  return raw.replace(/^(sh|sz|bj|hk|us)/i, '').replace(/\.(sh|sz|bj|hk|us)$/i, '')
}

/**
 * 推断市场标识：'SH' | 'SZ' | 'BJ' | 'HK' | 'US' | ''
 * @param {string} code
 * @returns {string}
 */
export function inferMarket(code) {
  const raw = String(code || '').trim().toUpperCase()
  if (!raw) return ''
  if (raw.startsWith('SH') || raw.endsWith('.SH')) return 'SH'
  if (raw.startsWith('SZ') || raw.endsWith('.SZ')) return 'SZ'
  if (raw.startsWith('BJ') || raw.endsWith('.BJ')) return 'BJ'
  if (raw.startsWith('HK') || raw.endsWith('.HK')) return 'HK'
  if (raw.startsWith('US') || raw.endsWith('.US') || /^[A-Z.]{1,8}$/.test(raw)) return 'US'

  const pure = normalizePureCode(raw)
  if (/^\d{6}$/.test(pure)) {
    if (pure.startsWith('6') || pure.startsWith('5') || pure.startsWith('9')) return 'SH'
    if (pure.startsWith('4') || pure.startsWith('8') || pure.startsWith('92')) return 'BJ'
    return 'SZ'
  }
  if (/^\d{5}$/.test(pure)) return 'HK'
  return ''
}

/**
 * 转换为前缀格式：sh600519 / sz000001 / bj830799（兼容 K 线、分时、自选等接口）
 * @param {string} code
 * @returns {string}
 */
export function toPrefixedCode(code) {
  const raw = String(code || '').trim()
  if (!raw) return ''
  const market = inferMarket(raw)
  const pure = normalizePureCode(raw)
  if (!pure) return raw.toLowerCase()
  if (market === 'SH' || market === 'SZ' || market === 'BJ') {
    return `${market.toLowerCase()}${pure}`
  }
  if (market === 'HK') return `hk${pure.padStart(5, '0')}`
  if (market === 'US') return `us${pure.toUpperCase()}`
  return raw.toLowerCase()
}

/**
 * 转换为交易所后缀格式：600519.SH / 000001.SZ / 830799.BJ（兼容实时行情、盘口展示）
 * @param {string} code
 * @returns {string}
 */
export function toExchangeSuffix(code) {
  const raw = String(code || '').trim()
  if (!raw) return ''
  const market = inferMarket(raw)
  const pure = normalizePureCode(raw)
  if (!pure) return raw.toUpperCase()
  if (market === 'SH' || market === 'SZ' || market === 'BJ' || market === 'HK' || market === 'US') {
    return `${pure}.${market}`
  }
  return raw.toUpperCase()
}

/**
 * 标准化构造通用标的对象
 * @param {string} code
 * @param {string} [name]
 * @returns {{ symbol: string, pureCode: string, tsCode: string, market: string, name: string }}
 */
export function normalizeSymbolPayload(code, name = '') {
  const symbol = toPrefixedCode(code)
  const pureCode = normalizePureCode(code)
  const tsCode = toExchangeSuffix(code)
  const market = inferMarket(code)
  return {
    symbol,
    pureCode,
    tsCode,
    market,
    name: String(name || '').trim() || tsCode || symbol,
  }
}

/**
 * 判断两个股票代码是否指向同一个标的
 * @param {string} a
 * @param {string} b
 * @returns {boolean}
 */
export function isSameSymbol(a, b) {
  if (!a || !b) return false
  return toPrefixedCode(a) === toPrefixedCode(b)
}
