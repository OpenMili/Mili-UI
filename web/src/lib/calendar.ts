// Work in local calendar days, including on machines west of UTC.
export function day(year: number, month: number, date: number) {
  const result = new Date(0);
  result.setHours(12, 0, 0, 0);
  result.setFullYear(year, month, date);
  return result;
}
export function iso(date: Date) {
  return [
    date.getFullYear().toString().padStart(4, '0'),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-');
}
export function parseCalendarDay(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return null;
  const [y, m, d] = value.split('-').map(Number);
  const result = day(y, m - 1, d);
  return y > 0 && iso(result) === value ? result : null;
}

// Use the server-configured date for today, even when the browser is in another time zone.
export function panelDay(timezone: string, now = new Date()) {
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone || undefined,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).formatToParts(now);
    return ['year', 'month', 'day'].map((k) => parts.find((p) => p.type === k)?.value).join('-');
  } catch {
    return now.toISOString().slice(0, 10);
  }
}
