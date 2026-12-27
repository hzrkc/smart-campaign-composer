import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { isProgress, isServices, type Progress, type Services } from '../types/delivery'
import { useLatestRequest } from './useLatestRequest'

// Each loop waits for the previous response. Manual refresh supersedes both loops.
function usePoll<T>(url: string, interval: (value?: T) => number, active: () => boolean, parse: (data: unknown) => data is T) {
  const request = useLatestRequest(4000)
  const data = shallowRef<T>()
  const error = ref('')
  const loading = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  let delay = interval()

  function schedule() {
    loading.value = false
    if (active()) timer = setTimeout(() => { if (active()) void refresh() }, delay)
  }

  function failed() {
    error.value = 'unavailable'
    delay = Math.min(10000, delay * 2)
    schedule()
  }

  async function refresh() {
    clearTimeout(timer)
    loading.value = true
    const task = request.start(failed)
    try {
      const response = await fetch(url, { signal: task.signal, cache: 'no-store' })
      if (!task.current()) return
      if (response.status === 404 || response.status === 400) {
        error.value = 'missing'
        loading.value = false
        return
      }
      if (!response.ok) throw new Error()
      const value: unknown = await response.json()
      if (!task.current()) return
      if (!parse(value)) throw new Error()
      data.value = value
      error.value = ''
      delay = interval(value)
      schedule()
    } catch {
      if (task.current()) failed()
    } finally {
      task.finish()
    }
  }

  onUnmounted(() => clearTimeout(timer))
  return { data, error, loading, refresh }
}

// A dashboard instance owns a single campaign, including on a direct page load.
export function useCampaignProgress(id: string) {
  const valid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/.test(id)
  const progress = usePoll<Progress>(`/api/campaigns/${id}/progress`,
    value => Math.max(1000, Math.min(30000, value?.starts_in_ms ?? 0)),
    (): boolean => !finished.value, (data): data is Progress => isProgress(data, id))
  const finished = computed<boolean>(() => !!progress.data.value &&
    progress.data.value.terminal === progress.data.value.total.planned)
  const health = usePoll<Services>('/api/delivery/health', () => 5000,
    () => !finished.value && progress.error.value !== 'missing', isServices)

  function refresh() {
    if (!valid) return
    void progress.refresh()
    void health.refresh()
  }

  onMounted(refresh)
  return {
    valid, progress: progress.data, loading: progress.loading, error: progress.error, finished,
    services: computed(() => health.error.value ? undefined : health.data.value),
    checking: health.loading, refresh,
  }
}
