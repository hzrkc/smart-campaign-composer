import { mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import SchedulePicker from './SchedulePicker.vue'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllEnvs()
})

it('rejects a skipped local hour instead of silently scheduling an hour later', async () => {
  vi.stubEnv('TZ', 'America/New_York')
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2030-03-09T00:00:00Z'))
  const view = mount(SchedulePicker)
  try {
    await view.get('input[value="later"]').setValue()
    const input = view.get('#scheduled-at')
    const latest = () => view.emitted('update:modelValue')?.at(-1)?.[0]
    await input.setValue('2030-03-10T01:59')
    expect(latest()).toBe('2030-03-10T06:59:00.000Z')
    await input.setValue('2030-03-10T02:30')
    expect(latest()).toBeNull()
    expect(view.get('#schedule-help').text()).toContain('Choose a valid future date')
    await input.setValue('2030-03-10T03:00')
    expect(latest()).toBe('2030-03-10T07:00:00.000Z')
  } finally {
    view.unmount()
  }
})
