<script setup lang="ts">
import ApiHealth from './components/ApiHealth.vue'
import CampaignComposer from './components/CampaignComposer.vue'
import ThemeToggle from './components/ThemeToggle.vue'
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
    <h1 class="text-4xl font-semibold tracking-tight sm:text-5xl">New campaign</h1>
    <p class="mt-3 mb-6 text-base leading-6 text-muted">
      Describe your audience, offer and tone. Review your reach and edit the SMS and email copy.
    </p>
    <CampaignComposer />
  </main>
</template>
