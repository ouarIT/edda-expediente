import { describe, expect, test } from 'bun:test';
import { formatUtcForDisplay, localDateTimeInputToUtcIso } from './date-format';

describe('date-format', () => {
  test('formats valid RFC 3339 UTC timestamp with explicit timezone', () => {
    const out = formatUtcForDisplay('2026-12-24T18:30:00Z', 'UTC');
    expect(out).toContain('2026');
    expect(out).toContain('18:30');
    expect(out).toContain('UTC');
  });

  test('returns raw input when timestamp is invalid', () => {
    expect(formatUtcForDisplay('not-a-date')).toBe('not-a-date');
  });

  test('localDateTimeInputToUtcIso handles empty input and rejects invalid input', () => {
    expect(localDateTimeInputToUtcIso('')).toBe('');
    expect(localDateTimeInputToUtcIso('   ')).toBe('');
    expect(() => localDateTimeInputToUtcIso('invalid-date')).toThrow();
  });

  test('localDateTimeInputToUtcIso produces RFC 3339 UTC string', () => {
    const iso = localDateTimeInputToUtcIso('2026-12-24T12:00:00Z');
    expect(iso).toBe('2026-12-24T12:00:00.000Z');
  });
});
