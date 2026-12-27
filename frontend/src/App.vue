<script setup lang="ts">
import CampaignDashboard from './components/CampaignDashboard.vue'
import ApiHealth from './components/ApiHealth.vue'
import CampaignComposer from './components/CampaignComposer.vue'
import ThemeToggle from './components/ThemeToggle.vue'

const initialId = new URLSearchParams(window.location.search).get('campaign')

function remember(id: string) {
  const url = new URL(window.location.href)
  url.searchParams.set('campaign', id)
  window.history.replaceState(null, '', url)
}
</script>

<template>
  <header class="border-b border-line bg-panel">
    <div class="mx-auto flex min-h-18 max-w-6xl flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-10">
      <div class="flex min-w-0 flex-1 items-center gap-2 font-semibold tracking-tight sm:gap-3">
        <svg class="size-9 shrink-0" viewBox="0 0 36 36" fill="none" aria-hidden="true">
          <rect width="36" height="36" rx="11" fill="#5046db" />
          <path d="m7 17 21-9-8 21-4-9-9-3Z" fill="white" />
          <path d="m16 20 12-12-9 15" fill="#b9b7ff" />
        </svg>
        <span class="text-sm leading-tight max-[360px]:sr-only sm:text-base">Smart Campaign Composer</span>
      </div>
      <div class="flex items-center gap-2 sm:gap-3">
        <ApiHealth />
        <ThemeToggle />
      </div>
    </div>
  </header>

  <main class="mx-auto max-w-4xl px-4 pt-8 pb-12 sm:px-8 sm:pt-11">
    <p class="mb-3 text-xs font-bold tracking-[0.16em] text-accent uppercase">Campaign workspace</p>
    <CampaignDashboard v-if="initialId !== null" :id="initialId" />
    <CampaignComposer v-else @approved="remember" />
  </main>
</template>
