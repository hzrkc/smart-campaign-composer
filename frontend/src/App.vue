<script setup lang="ts">
import ApiHealth from './components/ApiHealth.vue'
import BriefEditor from './components/BriefEditor.vue'
</script>

<template>
  <header class="border-b border-slate-200 bg-white">
    <div class="mx-auto flex min-h-18 max-w-6xl items-center justify-between gap-4 px-5 sm:px-10">
      <div class="flex items-center gap-3 font-semibold tracking-tight">
        <svg class="size-9 shrink-0" viewBox="0 0 36 36" fill="none" aria-hidden="true">
          <rect width="36" height="36" rx="11" fill="#5046db" />
          <path d="m7 17 21-9-8 21-4-9-9-3Z" fill="white" />
          <path d="m16 20 12-12-9 15" fill="#b9b7ff" />
        </svg>
        <span class="text-sm leading-tight sm:text-base">Smart Campaign Composer</span>
      </div>
      <ApiHealth class="shrink-0" />
    </div>
  </header>

  <main class="mx-auto max-w-3xl px-5 pt-14 pb-12 sm:px-8 sm:pt-24">
    <p class="mb-3 text-xs font-bold tracking-[0.16em] text-indigo-700 uppercase">Campaign workspace</p>
    <h1 class="text-4xl font-semibold tracking-tight sm:text-5xl">New campaign</h1>
    <p class="mt-4 mb-8 text-base leading-7 text-slate-600">
      Describe who you want to reach, what you’re offering, and how it should sound.
    </p>
    <BriefEditor />
  </main>
</template>
