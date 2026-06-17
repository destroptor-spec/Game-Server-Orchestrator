import { describe, expect, it } from 'vitest'
import { formatKeyValues, parseKeyValues } from './forms'

describe('parseKeyValues', () => {
  it('parses key=value lines, ignoring blanks and comments', () => {
    expect(parseKeyValues('host=smtp.local\nport=587\n\n# comment\nfrom=ops@local')).toEqual({
      host: 'smtp.local',
      port: '587',
      from: 'ops@local'
    })
  })
  it('keeps = inside values and trims', () => {
    expect(parseKeyValues('  url = https://x/y?a=b ')).toEqual({ url: 'https://x/y?a=b' })
  })
  it('drops lines without a key', () => {
    expect(parseKeyValues('=novalue\njusttext')).toEqual({})
  })
})

describe('formatKeyValues', () => {
  it('round-trips with parseKeyValues', () => {
    const map = { host: 'smtp.local', port: '587' }
    expect(parseKeyValues(formatKeyValues(map))).toEqual(map)
  })
  it('handles undefined', () => {
    expect(formatKeyValues(undefined)).toBe('')
  })
})
