import { UrlSegment, type UrlMatchResult } from '@angular/router';

/** `files` and `files/<path…>`: a `**` route cannot capture a parameter, so every remaining segment is consumed and joined. */
export function filesMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  if (segments[0]?.path !== 'files') return null;
  const path = segments.slice(1).map((s) => s.path).join('/');
  return { consumed: segments, posParams: path ? { path: new UrlSegment(path, {}) } : {} };
}
