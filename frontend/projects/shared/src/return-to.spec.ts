import { safeReturnTo } from './return-to';

describe('safeReturnTo', () => {
  // The table of TestSafeReturnTo in backend/internal/identity/oidc_test.go, plus design.md Decision 13.
  const cases: [string, string][] = [
    ['/settings?x=1', '/settings?x=1'],
    ['/katas', '/katas'],
    ['', '/'],
    ['settings', '/'],
    ['https://evil.example/', '/'],
    ['//evil.example/', '/'],
    ['/\\evil.example', '/'],
    ['/a\x00b', '/'],
    ['javascript:alert(1)', '/'],
    ['/oauth/authorize?client_id=a%20b', '/oauth/authorize?client_id=a%20b'],
    ['/bad%zz', '/'],
  ];
  for (const [input, want] of cases) {
    it(`${JSON.stringify(input)} -> ${want}`, () => expect(safeReturnTo(input)).toBe(want));
  }
  it('treats null as empty', () => expect(safeReturnTo(null)).toBe('/'));

  // admin-path: the admin app is a local path; the former admin host is refused like any absolute URL.
  it('keeps /admin paths and refuses the former admin host', () => {
    expect(safeReturnTo('/admin/users?status=pending')).toBe('/admin/users?status=pending');
    expect(safeReturnTo('https://admin.katalog.acmealias.org/users')).toBe('/');
  });
});
