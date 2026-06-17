import { describe, expect, it } from 'vitest'
import type { Game } from '../types'
import { DANGEROUS_ACTIONS, defaultAllowedRoots, deriveGameDefaults, instanceConfigPath, requiresConfirmation, type GameDefaults } from './wizard'

const cs2: Game = { id: 'cs2', name: 'Counter-Strike 2', scriptName: 'cs2server', defaultPort: 27015, tags: [] }

const fallback: GameDefaults = {
  instanceName: 'keep',
  linuxUser: 'keep',
  installPath: '/keep',
  scriptName: 'keep',
  port: '1'
}

describe('requiresConfirmation', () => {
  it('flags dangerous actions', () => {
    for (const action of DANGEROUS_ACTIONS) {
      expect(requiresConfirmation(action)).toBe(true)
    }
  })
  it('does not flag safe actions', () => {
    expect(requiresConfirmation('start')).toBe(false)
    expect(requiresConfirmation('monitor')).toBe(false)
    expect(requiresConfirmation('update')).toBe(false)
  })
})

describe('deriveGameDefaults', () => {
  it('derives fields from the selected game', () => {
    const d = deriveGameDefaults(cs2, fallback)
    expect(d).toEqual({
      instanceName: 'Counter-Strike 2 New',
      linuxUser: 'cs2server',
      installPath: '/home/cs2server',
      scriptName: 'cs2server',
      port: '27015'
    })
  })
  it('returns the fallback when no game is selected', () => {
    expect(deriveGameDefaults(undefined, fallback)).toEqual(fallback)
  })
})

describe('path helpers', () => {
  it('builds the LinuxGSM config path', () => {
    expect(instanceConfigPath('/home/cs2server', 'cs2server')).toBe(
      '/home/cs2server/lgsm/config-lgsm/cs2server/cs2server.cfg'
    )
  })
  it('builds default allowed roots with read-only logs', () => {
    const roots = defaultAllowedRoots('/home/cs2server', 'cs2server')
    expect(roots).toHaveLength(4)
    const logs = roots.find((r) => r.name === 'logs')
    expect(logs?.readOnly).toBe(true)
    const serverfiles = roots.find((r) => r.name === 'serverfiles')
    expect(serverfiles?.readOnly).toBe(false)
  })
})
