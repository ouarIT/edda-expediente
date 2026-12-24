// Helpers for deriving companion backup manifest paths (.meta.json from .sqlite.age).

export function deriveManifestPath(backupPath: string): string {
  const trimmed = backupPath.trim();
  if (!trimmed) {
    return '';
  }
  if (trimmed.endsWith('.sqlite.age')) {
    return `${trimmed.slice(0, -'.sqlite.age'.length)}.meta.json`;
  }
  if (trimmed.endsWith('.age')) {
    return `${trimmed.slice(0, -'.age'.length)}.meta.json`;
  }
  return '';
}
