import { describe, expect, it } from 'vitest'
import type { Game } from '../types'
import { deriveImportCandidate, parseScanOutput } from './import'

const games: Game[] = [
  { id: 'cs2', name: 'Counter-Strike 2', scriptName: 'cs2server', defaultPort: 27015, tags: [] },
  { id: 'rust', name: 'Rust', scriptName: 'rustserver', defaultPort: 28015, tags: [] }
]

describe('parseScanOutput', () => {
  it('keeps absolute paths and drops diagnostics/dry-run lines', () => {
    const lines = [
      'queued command accepted by LGSM GUI runner',
      'dry-run: find /home ...',
      '/home/cs2server/cs2server',
      '/home/rustserver/rustserver',
      '/home/cs2server/cs2server' // duplicate
    ]
    expect(parseScanOutput(lines)).toEqual(['/home/cs2server/cs2server', '/home/rustserver/rustserver'])
  })
})

describe('deriveImportCandidate', () => {
  it('derives install path, user, script, and maps the game', () => {
    expect(deriveImportCandidate('/home/cs2server/cs2server', games)).toEqual({
      path: '/home/cs2server/cs2server',
      installPath: '/home/cs2server',
      scriptName: 'cs2server',
      linuxUser: 'cs2server',
      gameId: 'cs2',
      gameName: 'Counter-Strike 2'
    })
  })
  it('leaves gameId empty for an unknown script', () => {
    const candidate = deriveImportCandidate('/opt/games/customserver', games)
    expect(candidate.scriptName).toBe('customserver')
    expect(candidate.installPath).toBe('/opt/games')
    expect(candidate.linuxUser).toBe('games')
    expect(candidate.gameId).toBe('')
  })
})
