import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import BriefEditor from './BriefEditor.vue'

it('loads an editable Turkish brief without offering to overwrite existing text', async () => {
  const editor = mount(BriefEditor)
  await editor.get('button[type="button"]').trigger('click')
  const input = editor.get('textarea')
  expect(input.element.value).toContain("İstanbul'daki kullanıcılara %30")
  await input.setValue('Çağrı')
  expect(editor.text()).toContain('5 characters')
  await input.setValue('I\u0307😀')
  expect(editor.text()).toContain('2 characters')
  expect(input.element.value).toBe('I\u0307😀')
  expect(editor.find('button[type="button"]').exists()).toBe(false)
  await input.setValue('')
  expect(editor.get('button[type="button"]').text()).toContain('Turkish example')
  editor.unmount()
})

it.each([
  ['UTF-8 brief', '😀'.repeat(2048)],
  ['escaped JSON request', '"'.repeat(8186)],
])('allows the exact %s byte limit and blocks the next byte even on form submit', async (_, atLimit) => {
  const editor = mount(BriefEditor)
  const input = editor.get('textarea')
  const submit = editor.get('button[type="submit"]')
  await input.setValue('   ')
  expect(submit.attributes('disabled')).toBeDefined()
  await input.setValue(atLimit)
  expect(submit.attributes('disabled')).toBeUndefined()
  await editor.get('form').trigger('submit')
  await input.setValue(atLimit + 'a')
  expect(submit.attributes('disabled')).toBeDefined()
  expect(editor.get('[role="alert"]').text()).toContain('Shorten')
  await editor.get('form').trigger('submit')
  expect(editor.emitted('generate')).toHaveLength(1)
  editor.unmount()
})
