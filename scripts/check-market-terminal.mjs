import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { mkdir, writeFile } from 'node:fs/promises'
import { resolve } from 'node:path'

const endpoint = process.env.DESKTOP_CDP_URL ?? 'http://127.0.0.1:19323'
assert.equal(new URL(endpoint).hostname, '127.0.0.1', 'Use an isolated local Wails test instance')
const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE)
const out = resolve(process.env.DESKTOP_SMOKE_OUTPUT ?? 'outputs/market-terminal-regression')
await mkdir(out, { recursive: true })
const browser = await chromium.connectOverCDP(endpoint)
const [page] = browser.contexts().flatMap(context => context.pages()).filter(p => p.url().startsWith('http://wails.localhost'))
assert.ok(page, 'Wails desktop page must be open')
const report = { viewport: { width: 1280, height: 640 }, checks: [], errors: [] }
page.on('pageerror', error => report.errors.push(error.message))
page.setDefaultTimeout(20000)
try {
  await page.locator('.app-route-page').waitFor()
const view = await page.context().newCDPSession(page)
  await view.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 640, deviceScaleFactor: 1, mobile: false })
  await page.evaluate(() => {
    document.documentElement.style.setProperty('height', '640px', 'important')
    document.body.style.setProperty('height', '640px', 'important')
    document.querySelector('#app').style.setProperty('height', '640px', 'important')
  })
  const fixture = await page.evaluate(async () => {
    const api = window.go.main.App
    const codes = ['sh601888', 'sh600570', 'sh601066', 'sh603214', 'sh605338', 'sz000955', 'sz002758']
    const results = []
    for (const code of codes) results.push([code, await api.Follow(code)])
    return { results, followed: await api.GetFollowList(0) }
  })
  report.fixture = fixture.results.map(([code, result]) => ({ code, result }))
  await page.evaluate(() => document.getElementById('app').__vue_app__.config.globalProperties.$router.push('/terminal?code=000791&name=甘肃能源'))
  await page.locator('.market-terminal').waitFor()
  await page.locator('.right-panel').waitFor()
  await page.waitForTimeout(1600)
  await page.locator('button[title="刷新自选"]').click()
  await page.waitForFunction(() => document.querySelectorAll('.watch-row').length >= 5)
  const result = await page.evaluate(() => {
    const root = document.querySelector('.market-terminal')
    const chart = document.querySelector('.lw-kline-chart')
    const canvas = chart?.querySelector('canvas')
    const right = document.querySelector('.right-panel')
    const rootRect = root.getBoundingClientRect()
    const chartRect = chart?.getBoundingClientRect()
    return { root: { width: rootRect.width, height: rootRect.height }, chart: chartRect && { width: chartRect.width, height: chartRect.height }, canvasHeight: canvas?.getBoundingClientRect().height || 0, watchRows: document.querySelectorAll('.watch-row').length, rightPanelWidth: right?.getBoundingClientRect().width || 0, horizontalOverflow: root.scrollWidth - root.clientWidth }
  })
  report.layout = result
  await page.screenshot({ path: resolve(out, 'implemented-1280x640.png'), scale: 'css' })
  assert.ok(result.root.width >= 1100 && result.root.height >= 550, 'terminal viewport dimensions')
  assert.ok(result.chart?.width > 500 && result.chart.height > 300, 'main chart occupies the center region')
  assert.ok(result.canvasHeight > 200, 'actual chart canvas renders')
  assert.ok(result.rightPanelWidth >= 240, 'watchlist/details sidebar remains visible')
  assert.ok(result.watchRows >= 5, 'real quote watchlist fixture renders')
  assert.ok(result.horizontalOverflow <= 2, 'no horizontal overflow')
  assert.equal(await page.locator('.detail-cell').count(), 10, 'expanded live quote details')
  report.checks.push('terminal geometry, chart canvas, real quote watchlist, and ten quote fields')
  await page.locator('.tool[title^="趋势线"]').click()
  assert.ok(await page.locator('.chart-host').evaluate(el => el.classList.contains('chart-tools-open')), 'chart tools can be opened')
  await page.locator('.tool[title="指标工具栏"]').click()
  report.checks.push('drawing tool actions and indicator sidebar toggle')
  await page.locator('.chart-host').evaluate(el => el.classList.remove('chart-tools-open'))
  await page.locator('.market-terminal').evaluate(el => el.classList.add('is-fullscreen'))
  await page.waitForTimeout(250)
  const fullscreen = await page.locator('.market-terminal').evaluate(el => ({ height: el.getBoundingClientRect().height, chartHeight: el.querySelector('.lw-kline-chart')?.getBoundingClientRect().height || 0, viewport: window.innerHeight }))
  report.fullscreen = fullscreen
  assert.ok(fullscreen.height >= fullscreen.viewport - 1 && fullscreen.chartHeight > 350, 'fullscreen expands chart without empty lower region')
  await page.locator('.market-terminal').evaluate(el => el.classList.remove('is-fullscreen'))
  report.checks.push('fullscreen viewport and chart fill')
  for (const label of ['15分', '周K', '月K', '日K']) {
    await page.locator('.period-tabs').getByRole('button', { name: label, exact: true }).click()
    assert.ok(await page.locator('.period-tabs').getByRole('button', { name: label, exact: true }).evaluate(el => el.classList.contains('selected')))
  }
  report.checks.push('period selection')
  await page.screenshot({ path: resolve(out, 'implemented-1280x640.png'), scale: 'css' })
  assert.deepEqual(report.errors, [])
  report.checks.push('reference-sized screenshot saved; no page errors')
  report.passed = true
} finally {
  await writeFile(resolve(out, 'report.json'), JSON.stringify(report, null, 2) + '\n')
  await browser.close()
}


