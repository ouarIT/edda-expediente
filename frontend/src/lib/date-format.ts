// Date formatting helpers keeping UTC RFC 3339 internally per CONVENTIONS.md.

export function formatUtcForDisplay(rfc3339Utc: string, timeZone?: string): string {
  const date = new Date(rfc3339Utc);
  if (Number.isNaN(date.getTime())) {
    return rfc3339Utc;
  }

  const options: Intl.DateTimeFormatOptions = {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
    timeZoneName: 'short'
  };
  if (timeZone) {
    options.timeZone = timeZone;
  }

  return new Intl.DateTimeFormat('es-MX', options).format(date);
}

export function localDateTimeInputToUtcIso(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) {
    return '';
  }
  const date = new Date(trimmed);
  if (Number.isNaN(date.getTime())) {
    throw new Error('Fecha u hora de sesión inválida');
  }
  return date.toISOString();
}

export function nowLocalDateTimeInput(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}T${pad(now.getHours())}:${pad(now.getMinutes())}`;
}
