import { describe, expect, test } from 'bun:test';
import {
  formatBirthDateInput,
  normalizeCurpInput,
  validateBirthDate,
  validateDraftNoteContent,
  validateNewPassword,
  validatePatientInput,
  validateProfessionalInput,
  validateRecoveryKey
} from './validation';

describe('validation', () => {
  test('formatBirthDateInput inserts hyphens automatically and caps at 8 digits', () => {
    expect(formatBirthDateInput('1990')).toBe('1990');
    expect(formatBirthDateInput('199005')).toBe('1990-05');
    expect(formatBirthDateInput('19900515')).toBe('1990-05-15');
    expect(formatBirthDateInput('20000000000')).toBe('2000-00-00');
    expect(formatBirthDateInput('1990abc05-15xyz')).toBe('1990-05-15');
  });

  test('normalizeCurpInput uppercases, strips non-alphanumeric chars, and caps at 18', () => {
    expect(normalizeCurpInput('xxxx 010101 hxxxxx01 extra')).toBe('XXXX010101HXXXXX01');
  });

  test('validateNewPassword enforces min length and confirmation match', () => {
    expect(validateNewPassword('short', 'short')).not.toBeNull();
    expect(validateNewPassword('clave-prueba-01', 'otra-clave')).not.toBeNull();
    expect(validateNewPassword('clave-prueba-01', 'clave-prueba-01')).toBeNull();
  });

  test('validateRecoveryKey requires AGE-SECRET-KEY-1 prefix', () => {
    expect(validateRecoveryKey('')).not.toBeNull();
    expect(validateRecoveryKey('INVALID-KEY')).not.toBeNull();
    expect(validateRecoveryKey('AGE-SECRET-KEY-1TESTVALUE')).toBeNull();
  });

  test('validateBirthDate validates calendar dates and rejects future dates', () => {
    expect(validateBirthDate('', '2026-12-24')).toBeNull();
    expect(validateBirthDate('1990-01-01', '2026-12-24')).toBeNull();
    expect(validateBirthDate('2000-00-00', '2026-12-24')).not.toBeNull();
    expect(validateBirthDate('01-01-1990', '2026-12-24')).not.toBeNull();
    expect(validateBirthDate('2026-02-30', '2026-12-24')).not.toBeNull();
    expect(validateBirthDate('2027-01-01', '2026-12-24')).not.toBeNull();
  });

  test('validatePatientInput, validateProfessionalInput and validateDraftNoteContent', () => {
    expect(validatePatientInput('', '')).not.toBeNull();
    expect(validatePatientInput('Paciente Prueba 01', '1990-05-15')).toBeNull();
    expect(validatePatientInput('Paciente Prueba 01', '1990-13-40')).not.toBeNull();

    expect(validateProfessionalInput('', '00000001')).not.toBeNull();
    expect(validateProfessionalInput('Profesional Prueba 01', '')).not.toBeNull();
    expect(validateProfessionalInput('Profesional Prueba 01', '00000001')).toBeNull();

    expect(validateDraftNoteContent('   ')).not.toBeNull();
    expect(validateDraftNoteContent('Nota borrador sintetica.')).toBeNull();
  });
});
