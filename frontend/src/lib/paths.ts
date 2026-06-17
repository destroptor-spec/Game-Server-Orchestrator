// Relative-path helpers for the sandboxed file browser. Paths are relative to a
// named allowed root; "." denotes the root itself (matching the backend's
// CleanRelativePath semantics).

export function joinRel(base: string, name: string): string {
  if (!base || base === '.') return name
  return `${base}/${name}`
}

export function parentRel(path: string): string {
  if (path === '.' || !path.includes('/')) return '.'
  const parts = path.split('/')
  parts.pop()
  return parts.length ? parts.join('/') : '.'
}

export function isArchive(name: string): boolean {
  return name.endsWith('.tar.gz') || name.endsWith('.tgz')
}
