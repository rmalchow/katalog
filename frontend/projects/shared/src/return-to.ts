/**
 * Keeps local paths and replaces anything else (open redirects) by "/". Port of `safeReturnTo` in
 * backend/internal/identity/oidc.go: a single leading "/", not "//" or "/\", and a value Go's
 * url.Parse accepts (no control characters, no malformed %-escape). Starting with one "/" already
 * rules out a scheme or host.
 */
export function safeReturnTo(value: string | null | undefined): string {
  const s = value ?? '';
  if (!s.startsWith('/') || s.startsWith('//') || s.startsWith('/\\')) return '/';
  // eslint-disable-next-line no-control-regex
  if (/[\x00-\x1f\x7f]/.test(s) || /%(?![0-9a-fA-F]{2})/.test(s)) return '/';
  return s;
}
