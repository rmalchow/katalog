/**
 * "Seen once" for the passed moment (passed-moment design.md Decision 2, an owner default): per browser, keyed per
 * attempt id. Every access is guarded; storage that is blocked or cleared only means the moment is shown expanded
 * again.
 */
const key = (attempt: string) => `katalog.passed-seen.${attempt}`;

export function passedSeen(attempt: string): boolean {
  try {
    return localStorage.getItem(key(attempt)) !== null;
  } catch {
    return false;
  }
}

export function markPassedSeen(attempt: string): void {
  try {
    localStorage.setItem(key(attempt), '1');
  } catch {
    // harmless: shown expanded once more
  }
}

/** Whether `iso` falls on `day` (YYYY-MM-DD) in `timeZone`; false for a zone this browser does not know. */
export function onDay(iso: string, day: string, timeZone: string): boolean {
  try {
    const parts = new Intl.DateTimeFormat('en-GB', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date(iso));
    const part = (t: string) => parts.find((p) => p.type === t)?.value;
    return `${part('year')}-${part('month')}-${part('day')}` === day;
  } catch {
    return false;
  }
}
