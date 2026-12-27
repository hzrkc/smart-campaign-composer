<script setup lang="ts">
import type { Services } from '../types/delivery'
defineProps<{ services?: Services; checking: boolean; finished: boolean }>()
</script>

<template>
  <section class="rounded-2xl border border-line bg-panel p-5 text-sm sm:px-7">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="font-semibold">Delivery services</h2>
      <div class="flex flex-wrap gap-4 text-xs text-muted">
        <span v-for="(label, key) in { worker: 'Worker', provider: 'Mock provider', redis: 'Redis' }" :key="key" class="flex items-center gap-1.5">
          <i class="size-2 rounded-full" :class="!services ? 'bg-slate-400' : services[key] ? 'bg-emerald-500' : 'bg-rose-500'"></i>
          {{ label }} {{ services ? services[key] ? 'online' : 'unavailable' : checking ? 'checking' : 'unknown' }}
        </span>
      </div>
    </div>
    <p class="mt-2 text-xs leading-5 text-muted">
      {{ finished ? 'Polling stopped. Refresh for current service status.' : 'Progress updates every second during dispatch and less often while scheduled. Services are checked every 5 seconds.' }}
      Worker status reflects a heartbeat in the last 15 seconds.
    </p>
  </section>
</template>
