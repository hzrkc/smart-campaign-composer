<script setup lang="ts">
import { onUnmounted, ref } from 'vue'

const storageKey = 'composer-theme'
const system = window.matchMedia('(prefers-color-scheme: dark)')
const dark = ref(system.matches)

function apply(isDark: boolean) {
  dark.value = isDark
  document.documentElement.style.colorScheme = isDark ? 'dark' : 'light'
}

function followSystem() {
  apply(system.matches)
}

let saved: string | null = null
try {
  saved = localStorage.getItem(storageKey)
} catch {
  // Storage may be disabled in a private browser.
}
if (saved === 'light' || saved === 'dark') {
  apply(saved === 'dark')
} else {
  followSystem()
  system.addEventListener('change', followSystem)
}
onUnmounted(() => system.removeEventListener('change', followSystem))

function toggle() {
  system.removeEventListener('change', followSystem)
  apply(!dark.value)
  try {
    localStorage.setItem(storageKey, dark.value ? 'dark' : 'light')
  } catch {
    // Keep the selection for this page even when storage is unavailable.
  }
}
</script>

<template>
  <button type="button" aria-label="Dark mode" :aria-pressed="dark"
    :title="dark ? 'Switch to light mode' : 'Switch to dark mode'"
    class="grid size-9 place-items-center rounded-full border border-line bg-panel text-muted hover:bg-inset hover:text-accent"
    @click="toggle">
    <svg aria-hidden="true" class="size-4.5" viewBox="0 0 24 24" fill="none"
      stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
      <g v-if="dark">
        <circle cx="12" cy="12" r="4" />
        <path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5" />
      </g>
      <path v-else d="M21 13a9 9 0 0 1-10-10 9.1 9.1 0 1 0 10 10Z" />
    </svg>
  </button>
</template>
