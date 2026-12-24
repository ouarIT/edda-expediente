// Client-side form formatting and validation helpers (UI feedback only; Go backend enforces all invariants).

const MIN_MASTER_PASSWORD_LENGTH = 8;
const ISO_DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

// Auto-formats digit input into YYYY-MM-DD as the user types (max 8 digits).
export function formatBirthDateInput(raw: string): string {
  const digits = raw.replace(/\D/g, '').slice(0, 8);
  if (digits.length <= 4) {
    return digits;
  }
  if (digits.length <= 6) {
    return `${digits.slice(0, 4)}-${digits.slice(4)}`;
  }
  return `${digits.slice(0, 4)}-${digits.slice(4, 6)}-${digits.slice(6)}`;
}

// Normalizes CURP input to uppercase without whitespace, capped at 18 characters.
export function normalizeCurpInput(raw: string): string {
  return raw.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 18);
}

export function validateNewPassword(password: string, confirmation: string): string | null {
  if (password.length < MIN_MASTER_PASSWORD_LENGTH) {
    return `La contraseña debe tener al menos ${MIN_MASTER_PASSWORD_LENGTH} caracteres.`;
  }
  if (password !== confirmation) {
    return 'Las contraseñas no coinciden.';
  }
  return null;
}

export function validateRecoveryKey(key: string): string | null {
  const trimmed = key.trim();
  if (!trimmed) {
    return 'Ingresa tu llave de recuperación.';
  }
  if (!trimmed.startsWith('AGE-SECRET-KEY-1')) {
    return 'La llave de recuperación no tiene un formato válido.';
  }
  return null;
}

export function validateBirthDate(birthDate: string, todayIso?: string): string | null {
  const trimmed = birthDate.trim();
  if (!trimmed) {
    return null;
  }
  if (!ISO_DATE_PATTERN.test(trimmed)) {
    return 'Completa la fecha en formato AAAA-MM-DD.';
  }
  const parsed = new Date(`${trimmed}T00:00:00Z`);
  if (Number.isNaN(parsed.getTime()) || parsed.toISOString().slice(0, 10) !== trimmed) {
    return 'La fecha de nacimiento no existe en el calendario.';
  }

  const today = todayIso ?? localTodayIso();
  if (trimmed > today) {
    return 'La fecha de nacimiento no puede ser futura.';
  }
  return null;
}

function localTodayIso(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

export function validatePatientInput(fullName: string, birthDate: string): string | null {
  if (!fullName.trim()) {
    return 'El nombre completo del paciente es obligatorio.';
  }
  return validateBirthDate(birthDate);
}

export function validateProfessionalInput(fullName: string, license: string): string | null {
  if (!fullName.trim() || !license.trim()) {
    return 'El nombre completo y la cédula profesional son obligatorios.';
  }
  return null;
}

export function validateDraftNoteContent(content: string): string | null {
  if (!content.trim()) {
    return 'El contenido de la nota es obligatorio.';
  }
  return null;
}
