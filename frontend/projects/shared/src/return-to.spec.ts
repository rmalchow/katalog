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

  // admin-app design.md Decision 2; the Go twin is the admin-URL table of TestSafeReturnTo in
  // backend/internal/identity/oidc_test.go.
  const admin = 'https://admin.katalog.acmealias.org';
  const adminCases: [string, string][] = [
    ['/katas', '/katas'],
    ['https://admin.katalog.acmealias.org/users?status=pending', 'https://admin.katalog.acmealias.org/users?status=pending'],
    ['https://admin.katalog.acmealias.org', 'https://admin.katalog.acmealias.org'],
    ['https://admin.katalog.acmealias.org.evil.example/', '/'],
    ['http://admin.katalog.acmealias.org/', '/'],
    ['https://ops@admin.katalog.acmealias.org/', '/'],
    ['https://www.katalog.acmealias.org/katas', '/'],
    ['//admin.katalog.acmealias.org/', '/'],
    ['https://admin.katalog.acmealias.org:8443/', '/'],
    ['https://admin.katalog.acmealias.org\\@evil.example/', '/'],
  ];
  for (const [input, want] of adminCases) {
    it(`admin URL set: ${JSON.stringify(input)} -> ${want}`, () => expect(safeReturnTo(input, admin)).toBe(want));
  }
  it('refuses any absolute URL while the admin URL is unset', () =>
    expect(safeReturnTo('https://admin.katalog.acmealias.org/users', null)).toBe('/'));
});
