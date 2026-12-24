import { describe, expect, test } from 'bun:test';
import { deriveManifestPath } from './backup-path';

describe('deriveManifestPath', () => {
  test('derives sibling .meta.json from .sqlite.age', () => {
    expect(deriveManifestPath('/tmp/edda-backup_20261224T010000Z_abcd1234_v1.sqlite.age')).toBe(
      '/tmp/edda-backup_20261224T010000Z_abcd1234_v1.meta.json'
    );
  });

  test('supports Windows paths with backslashes', () => {
    expect(deriveManifestPath('C:\\Users\\Prueba\\Documents\\Respaldos Edda\\b.sqlite.age')).toBe(
      'C:\\Users\\Prueba\\Documents\\Respaldos Edda\\b.meta.json'
    );
  });

  test('returns empty string for unrecognized extension or blank input', () => {
    expect(deriveManifestPath('')).toBe('');
    expect(deriveManifestPath('/tmp/random.zip')).toBe('');
  });
});
