import type { AllowedRoot, Game } from '../types'

// Actions that the backend treats as dangerous and that therefore require an
// explicit confirmation flag. Kept in sync with the backend allowlist in
// internal/lgsm/commands.go.
export const DANGEROUS_ACTIONS = ['install', 'auto-install', 'stop', 'restart', 'force-update', 'validate'] as const

export function requiresConfirmation(action: string): boolean {
  return (DANGEROUS_ACTIONS as readonly string[]).includes(action)
}

export interface GameDefaults {
  instanceName: string
  linuxUser: string
  installPath: string
  scriptName: string
  port: string
}

// deriveGameDefaults computes the install-step field defaults for a chosen
// game. Falling back to the provided fallbacks keeps user edits when a game is
// missing.
export function deriveGameDefaults(game: Game | undefined, fallbacks: GameDefaults): GameDefaults {
  if (!game) return fallbacks
  return {
    instanceName: `${game.name} New`,
    linuxUser: game.scriptName,
    installPath: `/home/${game.scriptName}`,
    scriptName: game.scriptName,
    port: String(game.defaultPort)
  }
}

export function instanceConfigPath(installPath: string, scriptName: string): string {
  return `${installPath}/lgsm/config-lgsm/${scriptName}/${scriptName}.cfg`
}

export function defaultAllowedRoots(installPath: string, scriptName: string): AllowedRoot[] {
  return [
    { name: 'LinuxGSM config', path: `${installPath}/lgsm/config-lgsm/${scriptName}`, readOnly: false },
    { name: 'serverfiles', path: `${installPath}/serverfiles`, readOnly: false },
    { name: 'logs', path: `${installPath}/log`, readOnly: true },
    { name: 'backups', path: `${installPath}/lgsm/backup`, readOnly: false }
  ]
}
