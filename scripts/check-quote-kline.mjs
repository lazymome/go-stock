import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { mkdir, writeFile } from 'node:fs/promises'
import { resolve } from 'node:path'

// Point this at an isolated desktop test instance with real Wails bindings.
const endpoint = process.env.DESKTOP_CDP_URL ?? 'http://127.0.0.1:19323'
assert.equal(new URL(endpoint).hostname, '127.0.0.1')
const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE)
const out = resolve(process.env.DESKTOP_SMOKE_OUTPUT ?? 'outputs/quote-kline-regression')
await mkdir(out, { recursive: true })
const browser = await chromium.connectOverCDP(endpoint)
const [page] = browser.contexts().flatMap(context => context.pages()).filter(p => p.url().startsWith('http://wails.localhost'))
assert.ok(page, 'Wails desktop page must be open')
const report = { checks: [], layouts: [], pageErrors: [], consoleErrors: [] }
page.on('pageerror', error => report.pageErrors.push(error.message))
page.on('console', message => {
  if (message.type() === 'error') report.consoleErrors.push(message.text())
})
page.setDefaultTimeout(15000)
const go = path => page.evaluate(target => document.getElementById('app').__vue_app__.config.globalProperties.$router.push(target), path)
const loaded = () => page.waitForFunction(() => {
  const strip = document.querySelector('.lw-kline-crosshair-strip')
  return strip && /\d{4}[-/]\d{2}[-/]\d{2}/.test(strip.textContent) && document.querySelector('.lw-kline-chart canvas')
}, {}, { timeout: 60000 })
async function checkChart(name) {
  await loaded()
  await page.waitForTimeout(300)
  const result = await page.evaluate(() => {
    const chart = document.querySelector('.lw-kline-chart')
    const main = document.querySelector('.lw-kline-main')
    const r = chart.getBoundingClientRect()
    let coloredPixels = 0
    for (const canvas of chart.querySelectorAll('canvas')) {
      const pixels = canvas.getContext('2d')?.getImageData(0, 0, canvas.width, canvas.height).data
      for (let i = 0; pixels && i < pixels.length; i += 4) {
        const [red, green, blue, alpha] = pixels.subarray(i, i + 4)
        if (alpha > 100 && ((red > 150 && red > green * 1.3 && red > blue * 1.3) || (green > 90 && green > red * 1.3 && blue < green * 1.3))) coloredPixels++
      }
    }
    return {
      width: r.width, height: r.height, coloredPixels,
      visibleHeight: Math.max(0, Math.min(r.bottom, main.getBoundingClientRect().bottom) - Math.max(r.top, main.getBoundingClientRect().top)),
      horizontalOverflow: main.scrollWidth - main.clientWidth,
      canvasHeight: chart.querySelector('canvas')?.getBoundingClientRect().height,
    }
  })
  report.layouts.push({ name, ...result })
  assert.ok(result.width > 250, `${name}: price pane width`)
  assert.ok(result.height >= 219, `${name}: price pane must not collapse`)
  assert.ok(result.canvasHeight > 180, `${name}: actual canvas resized`)
  assert.ok(result.visibleHeight >= result.height - 1, `${name}: candles and time axis remain visible`)
  assert.ok(result.coloredPixels > 500, `${name}: candles/volume must render`)
  assert.ok(result.horizontalOverflow <= 2, `${name}: no horizontal clipping`)
  await page.screenshot({ path: resolve(out, `${name}.png`) })
}
try {
  // Reloading during native RPC startup can orphan Wails callbacks from the old page.
  await page.locator('.app-route-page').waitFor()
  assert.equal(await page.evaluate(async () => typeof await window.go.main.App.GetConfig()), 'object')
  await go('/quote/sh000001?name=上证指数')
  await page.locator('.period-tabs').getByRole('button', { name: '日K', exact: true }).click()
  for (const [width, height] of [[1194, 628], [1462, 914], [1920, 1080]]) {
    await page.setViewportSize({ width, height })
    await checkChart(`daily-${width}x${height}`)
  }
  report.checks.push('three desktop sizes; real canvas dimensions and colored pixels')
  await page.setViewportSize({ width: 1462, height: 914 })
  await page.locator('.lw-kline-sidebar__toggle').click()
  await checkChart('sidebar-toggle')
  await page.locator('.lw-kline-sidebar__toggle').click()
  await page.locator('.lw-kline-controls > summary').click()
  await page.locator('.lw-kline-signal-summary > summary').click()
  await page.locator('.lw-kline-chart').scrollIntoViewIfNeeded()
  await checkChart('expanded-controls')
  await page.locator('.lw-kline-controls > summary').click()
  await page.locator('.lw-kline-signal-summary > summary').click()
  report.checks.push('indicator sidebar and tool/summary disclosures preserve chart space')
  for (const label of ['周K', '月K', '15分', '日K']) {
    await page.locator('.period-tabs').getByRole('button', { name: label, exact: true }).click()
    await checkChart(`period-${label}`)
    assert.ok((await page.locator('.lw-kline-crosshair-strip').innerText()).includes(label), `${label}: chart period matches tab`)
  }
  report.checks.push('daily, weekly, monthly and intraday period changes')
  await page.locator('.chart-tools button[title="全屏"]').click()
  await checkChart('fullscreen')
  await page.locator('.chart-tools button[title="全屏"]').click()
  await checkChart('restored')
  report.checks.push('fullscreen and restore resize the live canvas')
  const plot = await page.locator('.lw-kline-chart canvas').first().boundingBox()
  await page.mouse.move(plot.x + plot.width * 0.45, plot.y + plot.height * 0.4)
  await page.waitForTimeout(200)
  assert.ok(!(await page.locator('.lw-kline-crosshair-strip__head').innerText()).includes('最新'), 'crosshair updates the candle details')
  await page.mouse.move(10, 10)
  report.checks.push('crosshair shows historical candle details')
  await go('/quote/sh600519?name=贵州茅台')
  await checkChart('individual-stock')
  report.checks.push('individual stock route renders alongside the index route')
  await go('/settings')
  await page.getByText('基础设置', { exact: true }).first().waitFor()
  await go('/quote/sh000001?name=上证指数')
  await checkChart('final')
  report.checks.push('settings route still loads after removing stale deleted-feature references')
  assert.deepEqual(report.pageErrors, [])
  assert.deepEqual(report.consoleErrors, [])
  report.passed = true
} finally {
  await writeFile(resolve(out, 'report.json'), JSON.stringify(report, null, 2) + '\n')
  await browser.close()
}
