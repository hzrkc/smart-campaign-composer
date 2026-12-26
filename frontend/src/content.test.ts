import { expect, it } from 'vitest'
import cases from '../../tests/fixtures/unicode.json'
import { countCharacters } from './content'

it.each(cases)('counts $input as $count code points', ({ input, count }) => {
  expect(countCharacters(input)).toBe(count)
})

it.each([80, 160])('counts composed text at and beyond %i', (limit) => {
  const text = 'I\u0307'.repeat(limit)
  expect(countCharacters(text)).toBe(limit)
  expect(countCharacters(text + '😀')).toBe(limit + 1)
})
