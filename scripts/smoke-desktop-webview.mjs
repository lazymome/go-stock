import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { mkdir, writeFile } from 'node:fs/promises'
import { resolve } from 'node:path'

// Run only against an isolated test instance, never a personal Wails profile.
const endpoint = process.env.DESKTOP_CDP_URL ?? 'http://127.0.0.1:19322'
assert.equal(new URL(endpoint).hostname, '127.0.0.1')
const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE)
const out = resolve(process.env.DESKTOP_SMOKE_OUTPUT ?? 'outputs/desktop-smoke')
await mkdir(out, { recursive: true })
const browser = await chromium.connectOverCDP(endpoint)
const report = { checks: [], routes: [], pageErrors: [], consoleErrors: [], chunkFailures: [] }
const pages = browser.contexts().flatMap(context => context.pages()).filter(page => page.url().startsWith('http://wails.localhost'))
assert.equal(pages.length, 1, 'expected exactly one local Wails WebView')
const [page] = pages
page.setDefaultTimeout(10000)
page.on('pageerror', err => report.pageErrors.push(err.message))
page.on('console', msg => {
  if (msg.type() === 'error' || msg.type() === 'warning') report.consoleErrors.push(msg.text())
})
function resourceFailure(request, reason) {
  if (request.url().startsWith('http://wails.localhost') && ['script', 'stylesheet'].includes(request.resourceType())) {
    report.chunkFailures.push({ url: request.url(), reason })
  }
}
page.on('requestfailed', req => resourceFailure(req, req.failure()?.errorText))
page.on('response', res => { if (res.status() >= 400) resourceFailure(res.request(), String(res.status())) })
const visible = selector => page.locator(selector).first().waitFor({ state: 'visible' })
const click = text => page.getByRole('button', { name: text, exact: true }).click()
const go = path => page.evaluate(async target => {
  const router = document.getElementById('app').__vue_app__.config.globalProperties.$router
  await router.push(target)
}, path)
try {
  await go('/workspace')
  await page.reload({ waitUntil: 'domcontentloaded' })
  await visible('.workspace-view')
  assert.equal(await page.evaluate(async () => typeof (await window.go.main.App.GetConfig())), 'object')
  const dockGeometry = await page.evaluate(() => {
    const host = document.querySelector('.workspace-dock')
    const root = document.querySelector('.workspace-dock > .dockview-theme-abyss')
    const h = host?.getBoundingClientRect()
    const r = root?.getBoundingClientRect()
    return { viewport: innerHeight, host: h && { top: h.top, bottom: h.bottom, height: h.height }, root: r && { top: r.top, bottom: r.bottom, height: r.height } }
  })
  assert.ok(dockGeometry.host?.height > 0 && dockGeometry.root?.height > 0 && dockGeometry.host.bottom <= dockGeometry.viewport + 1, `invalid dock geometry: ${JSON.stringify(dockGeometry)}`)
  report.checks.push('Wails cold reload, native GetConfig bridge, bounded dock geometry')
  // Exercise Wave 2/3 runtime panel wiring through the public catalog UI.
  const wave3Widgets = [
    { title: '信号监控', selector: '.signal-widget' },
    { title: '异动电报', selector: '.tdx-unusual-widget' },
    { title: '板块资金流向', selector: '.sector-flow-widget' },
    { title: '自定义面板样板', selector: '.custom-widget' },
  ]
  for (const widget of wave3Widgets) {
    await click('＋ 添加面板')
    await page.locator('.catalog').getByRole('button', { name: new RegExp(widget.title) }).click()
    await page.locator(widget.selector).waitFor({ state: 'visible' })
    report.checks.push(`workspace catalog mounts ${widget.title}`)
  }
  await click('恢复默认布局')
  await page.locator('.signal-widget').waitFor({ state: 'detached' })
  const panelGeometry = await page.evaluate(() => [...document.querySelectorAll('.dv-groupview')].map(group => {
    const g = group.getBoundingClientRect()
    const panel = group.querySelector('.panel-content')?.getBoundingClientRect()
    return { group: { top: g.top, bottom: g.bottom }, panel: panel && { top: panel.top, bottom: panel.bottom, height: panel.height } }
  }))
  assert.ok(panelGeometry.length >= 4 && panelGeometry.every(x => x.panel?.height > 0 && x.panel.top >= x.group.top && x.panel.bottom <= x.group.bottom + 1), `panel overflow: ${JSON.stringify(panelGeometry)}`)
  const klineGeometry = await page.locator('.lw-kline-root').first().evaluate(el => { const r = el.getBoundingClientRect(); return { height: r.height, bottom: r.bottom, groupBottom: el.closest('.dv-groupview').getBoundingClientRect().bottom } })
  assert.ok(klineGeometry.height > 100 && klineGeometry.bottom <= klineGeometry.groupBottom + 1, `K-line chart clipped: ${JSON.stringify(klineGeometry)}`)
  report.checks.push('default workspace panel bounds and visible K-line chart')
  const densityToggle = page.locator('.watchlist-panel .density-toggle').first()
  await densityToggle.waitFor({ state: 'visible' })
  assert.equal(await densityToggle.innerText(), '紧凑')
  await densityToggle.click()
  assert.equal(await densityToggle.innerText(), '舒展')
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.locator('.watchlist-panel .density-toggle').first().waitFor({ state: 'visible' })
  assert.equal(await page.locator('.watchlist-panel .density-toggle').first().innerText(), '舒展')
  await page.locator('.watchlist-panel .density-toggle').first().click()
  report.checks.push('watchlist density toggle and persistence')
  report.checks.push('workspace reset removes custom feature panels')
  await page.screenshot({ path: resolve(out, 'workspace.png') })
  const tabs = page.locator('.preset-tabs button')
  assert.ok(await tabs.count() >= 4)
  await tabs.nth(1).click()
  await page.waitForFunction(() => document.querySelector('.preset-tabs button:nth-child(2)')?.classList.contains('active'))
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.waitForFunction(() => document.querySelector('.preset-tabs button:nth-child(2)')?.classList.contains('active'))
  await tabs.first().click()
  report.checks.push('workspace preset switch and persistence across reload')
  const theme = await page.locator('html').getAttribute('data-theme')
  await page.locator('.status-right button').nth(1).click()
  await page.waitForFunction(previous => document.documentElement.dataset.theme !== previous, theme)
  await page.locator('.status-right button').nth(1).click()
  report.checks.push('terminal dark/light toggle')
  await go('/compare')
  await page.locator('.compare-view').waitFor()
  const initial = await page.locator('.compare-view .symbol-input').count()
  await click('添加标的')
  assert.equal(await page.locator('.compare-view .symbol-input').count(), initial + 1)
  await page.locator('.compare-view .symbol-input').last().getByRole('button', { name: '移除' }).click()
  assert.equal(await page.locator('.compare-view .symbol-input').count(), initial)
  await go('/settings')
  await visible('.app-route-page')
  await page.getByText('基础设置', { exact: true }).first().waitFor()
  report.checks.push('terminal rail navigation, add/remove compare input, settings UI')
  await go('/about')
  await click('📖 查看用户手册')
  await visible('.md-editor-preview')
  assert.ok((await page.locator('.md-editor-preview').first().innerText()).length > 200)
  await page.screenshot({ path: resolve(out, 'manual.png') })
  report.checks.push('Go GetUserManual bridge and rendered Markdown')
  const routes = await page.evaluate(() => document.getElementById('app').__vue_app__.config.globalProperties.$router.getRoutes().filter(r => !r.redirect).map(r => r.path.replace(':code', 'sh600519')))
  for (const path of routes) {
    await go(path)
    await page.waitForFunction(target => {
      const router = document.getElementById('app').__vue_app__.config.globalProperties.$router
      const host = document.querySelector('.app-route-page')
      return router.currentRoute.value.path === target && host && host.innerText.trim().length > 0
        && (['/workspace', '/compare', '/terminal', '/market', '/stock'].includes(target) || target.startsWith('/quote/') ? Boolean(host.querySelector('.terminal-content > *')) : !host.querySelector('.terminal-shell'))
    }, path)
    report.routes.push(path)
  }
  await go('/agent')
  await visible('.chat-box .t-chat')
  await page.screenshot({ path: resolve(out, 'agent.png') })
  report.checks.push('TDesign Agent chat rendered; no model request')
  await go('/workspace')
  assert.deepEqual(report.pageErrors, [])
  assert.deepEqual(report.chunkFailures, [])
  assert.deepEqual(report.consoleErrors.filter(msg => /Failed to resolve component|does not provide an export|Cannot access .* before initialization|Failed to fetch dynamically imported module|\[ECharts\].*not (?:exists|imported)/i.test(msg)), [])
} finally {
  await writeFile(resolve(out, 'report.json'), JSON.stringify(report, null, 2) + '\n')
  await browser.close()
}
