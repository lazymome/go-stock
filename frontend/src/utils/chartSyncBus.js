/** Lightweight synchronization for independent Lightweight Charts instances. */
export function createChartSyncBus({ throttleMs = 32 } = {}) {
  const members = new Map()
  const applying = new Set()
  let pending = { range: null, crosshair: null }
  let timer = null
  let disposed = false

  const flush = () => {
    timer = null
    if (disposed) return
    const batch = pending
    pending = { range: null, crosshair: null }
    for (const [source, event] of Object.entries(batch)) {
      if (!event) continue
      for (const [id, member] of members) {
        if (id === event.id) continue
        try {
          applying.add(id)
          if (source === 'range') member.api.setComparisonVisibleLogicalRange?.(event.value)
          else if (event.value == null) member.api.clearComparisonCrosshair?.()
          else member.api.setComparisonCrosshair?.(event.value)
        } catch (error) {
          console.warn('Chart synchronization failed:', error)
        } finally {
          applying.delete(id)
        }
      }
    }
  }

  const schedule = () => {
    if (timer != null || disposed) return
    timer = setTimeout(flush, Math.max(0, throttleMs))
  }

  function register(id, api) {
    if (disposed || !id || !api?.subscribeComparisonSync) return () => {}
    unregister(id)
    const member = { api, unsubscribe: null }
    members.set(id, member)
    member.unsubscribe = api.subscribeComparisonSync(
      range => { if (applying.has(id)) return; pending.range = { id, value: { from: range.from, to: range.to } }; schedule() },
      time => { if (applying.has(id)) return; pending.crosshair = { id, value: time ?? null }; schedule() },
    )
    return () => unregister(id)
  }

  function unregister(id) {
    const member = members.get(id)
    if (!member) return
    try { member.unsubscribe?.() } catch {}
    members.delete(id)
    if (pending.range?.id === id) pending.range = null
    if (pending.crosshair?.id === id) pending.crosshair = null
  }

  function dispose() {
    if (disposed) return
    disposed = true
    if (timer != null) clearTimeout(timer)
    timer = null
    for (const id of members.keys()) unregister(id)
    pending = { range: null, crosshair: null }
  }

  return { register, unregister, dispose }
}
