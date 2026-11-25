/**
 * Where the browser may go after sign-in; anything else (open redirects) becomes "/". Port of
 * `safeReturnTo` in backend/internal/identity/oidc.go:
 * - a local path: a single leading "/", not "//" or "/\";
 * - with `adminUrl` set (InstanceInfo `urls.admin`), an absolute URL on exactly that origin
 *   (scheme and host with port, compared case-insensitively, no userinfo), any path and query;
 * - in both cases a value Go's url.Parse accepts (no control characters, no malformed %-escape).
 */
export function safeReturnTo(value: string | null | undefined, adminUrl: string | null = null): string {
  const s = value ?? '';
  // eslint-disable-next-line no-control-regex
  if (/[\x00-\x1f\x7f]/.test(s) || /%(?![0-9a-fA-F]{2})/.test(s)) return '/';
  if (s.startsWith('/')) return s.startsWith('//') || s.startsWith('/\\') ? '/' : s;
  // ponytail: a prefix test instead of URL parsing: the admin origin must be followed by the end,
  // "/" or "?", which rules out userinfo ("https://ops@…"), longer hosts ("….evil.example") and
  // other ports. WHATWG URL would accept forms Go refuses ("https:admin…"), so it is not used.
  if (!adminUrl) return '/';
  const origin = adminUrl.replace(/\/+$/, '').toLowerCase();
  const head = s.slice(0, origin.length).toLowerCase();
  const next = s.charAt(origin.length);
  return head === origin && (next === '' || next === '/' || next === '?') ? s : '/';
}
