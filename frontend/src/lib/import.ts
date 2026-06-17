import type { Game } from '../types'

// Helpers for adopting existing LinuxGSM servers discovered by the host
// `scan-lgsm` job (which prints absolute paths to candidate server scripts).

export interface ImportCandidate {
  path: string
  installPath: string
  scriptName: string
  linuxUser: string
  gameId: string
  gameName: string
}

// parseScanOutput extracts candidate server-script paths from job log lines,
// ignoring the runner's diagnostic lines and dry-run echoes (which do not start
// with an absolute path).
export function parseScanOutput(lines: string[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const raw of lines) {
    const line = raw.trim()
    if (!line.startsWith('/')) continue
    if (!seen.has(line)) {
      seen.add(line)
      out.push(line)
    }
  }
  return out
}

// deriveImportCandidate maps a script path like /home/cs2server/cs2server to the
// fields needed to adopt it as an instance, matching the script name against
// the game catalog when possible.
export function deriveImportCandidate(path: string, games: Game[]): ImportCandidate {
  const clean = path.replace(/\/+$/, '')
  const slash = clean.lastIndexOf('/')
  const scriptName = slash >= 0 ? clean.slice(slash + 1) : clean
  const installPath = slash > 0 ? clean.slice(0, slash) : '/'
  const userSlash = installPath.lastIndexOf('/')
  const linuxUser = userSlash >= 0 ? installPath.slice(userSlash + 1) : installPath
  const game = games.find((candidate) => candidate.scriptName === scriptName)
  return {
    path,
    installPath,
    scriptName,
    linuxUser,
    gameId: game?.id ?? '',
    gameName: game?.name ?? 'Unknown game'
  }
}
