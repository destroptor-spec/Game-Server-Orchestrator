import { describe, expect, it } from 'vitest'
import { isArchive, joinRel, parentRel } from './paths'

describe('joinRel', () => {
  it('returns the name at the root', () => {
    expect(joinRel('.', 'cfg')).toBe('cfg')
    expect(joinRel('', 'cfg')).toBe('cfg')
  })
  it('joins below a subdirectory', () => {
    expect(joinRel('cfg', 'server.cfg')).toBe('cfg/server.cfg')
    expect(joinRel('a/b', 'c')).toBe('a/b/c')
  })
})

describe('parentRel', () => {
  it('stays at root', () => {
    expect(parentRel('.')).toBe('.')
    expect(parentRel('cfg')).toBe('.')
  })
  it('climbs one level', () => {
    expect(parentRel('a/b/c')).toBe('a/b')
    expect(parentRel('a/b')).toBe('a')
  })
})

describe('isArchive', () => {
  it('recognizes tarballs', () => {
    expect(isArchive('backup.tar.gz')).toBe(true)
    expect(isArchive('x.tgz')).toBe(true)
    expect(isArchive('server.cfg')).toBe(false)
  })
})
