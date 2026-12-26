import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import BriefEditor from './BriefEditor.vue'

it('loads an editable Turkish brief without offering to overwrite existing text', async () => {
  const editor = mount(BriefEditor)
  await editor.get('button').trigger('click')
  const input = editor.get('textarea')
  expect(input.element.value).toContain("İstanbul'daki kullanıcılara %30")
  await input.setValue('Çağrı')
  expect(editor.text()).toContain('5 characters')
  await input.setValue('I\u0307😀')
  expect(editor.text()).toContain('2 characters')
  expect(input.element.value).toBe('I\u0307😀')
  expect(editor.find('button').exists()).toBe(false)
  await input.setValue('')
  expect(editor.get('button').text()).toContain('Turkish example')
  editor.unmount()
})
