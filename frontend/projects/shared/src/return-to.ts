/**
 * Where the browser may go after sign-in; anything else (open redirects) becomes "/". Port of
 * `safeReturnTo` in backend/internal/identity/oidc.go, restricted to what a browser on this origin
 * needs (the admin app is the local path /admin, admin-path design.md):
 * - a local path: a single leading "/", not "//" or "/\";
 * - a value Go's url.Parse accepts (no control characters, no malformed %-escape).
 */
export function safeReturnTo(value: string | null | undefined): string {
  const s = value ?? '';
  // eslint-disable-next-line no-control-regex
  if (/[\x00-\x1f\x7f]/.test(s) || /%(?![0-9a-fA-F]{2})/.test(s)) return '/';
  return s.startsWith('/') && !s.startsWith('//') && !s.startsWith('/\\') ? s : '/';
}
