// The API makes the final decision on templates and personalized messages.
export function countCharacters(text: string): number {
  return Array.from(text.replace(/\r\n?/g, '\n').normalize('NFC')).length
}
