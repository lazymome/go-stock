import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'

const STORAGE_KEY = 'terminal.preferences.v1'

const DEFAULT_PREFERENCES = {
  colorScheme: 'cn_red_up', // 'cn_red_up' | 'intl_green_up'
  defaultPeriod: '101', // '101' 日K | '102' 周K | '103' 月K | '15' | '60'
  defaultAdjust: 'qfq', // 'qfq' | 'hfq' | 'none'
  defaultIndicators: ['MA', 'VOL', 'MACD'],
  refreshIntervalMs: 15000, // 5000 | 15000 | 60000 | 0(manual)
}

function loadInitial() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return { ...DEFAULT_PREFERENCES }
    return { ...DEFAULT_PREFERENCES, ...JSON.parse(raw) }
  } catch {
    return { ...DEFAULT_PREFERENCES }
  }
}

export const usePreferencesStore = defineStore('terminal-preferences', () => {
  const state = ref(loadInitial())

  const isRedUp = computed(() => state.value.colorScheme !== 'intl_green_up')
  const upColor = computed(() => (isRedUp.value ? '#ef4444' : '#22c55e'))
  const downColor = computed(() => (isRedUp.value ? '#22c55e' : '#ef4444'))
  const flatColor = computed(() => '#94a3b8')

  function updatePreferences(patch) {
    state.value = { ...state.value, ...patch }
  }

  function resetPreferences() {
    state.value = { ...DEFAULT_PREFERENCES }
  }

  watch(
    state,
    (val) => {
      try {
        localStorage.setItem(STORAGE_KEY, JSON.stringify(val))
      } catch {
        // ignore storage quota errors
      }
    },
    { deep: true },
  )

  return {
    preferences: state,
    isRedUp,
    upColor,
    downColor,
    flatColor,
    updatePreferences,
    resetPreferences,
  }
})
