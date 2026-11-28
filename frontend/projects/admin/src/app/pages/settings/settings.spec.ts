import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { SettingsPage } from './settings';

const settings = { name: 'K', passwordAuth: true, selfSignup: true, legal: { imprint: '', privacy: '' }, profileVisibility: 'public' };
const tick = async (f: { whenStable(): Promise<unknown> }) => {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
};

describe('SettingsPage', () => {
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
  });

  async function render() {
    const fixture = TestBed.createComponent(SettingsPage);
    await fixture.whenStable();
    http.expectOne('/api/v1/admin/instance').flush(settings);
    await tick(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const input = (name: string) => el.querySelector<HTMLInputElement>(`[formControlName=${name}]`)!;
    return { fixture, el, input };
  }

  it('unticks and disables self-signup when password sign-in is unticked', async () => {
    const { fixture, input } = await render();
    input('passwordAuth').click();
    await tick(fixture);
    expect(input('selfSignup').checked).toBe(false);
    expect(input('selfSignup').disabled).toBe(true);
  });

  it('sends only changed fields', async () => {
    const { fixture, el, input } = await render();
    input('imprint').value = 'https://x.example/i';
    input('imprint').dispatchEvent(new Event('input'));
    el.querySelector('form button')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await tick(fixture);
    const req = http.expectOne('/api/v1/admin/instance');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual({ legal: { imprint: 'https://x.example/i' } });
    req.flush({ ...settings, legal: { imprint: 'https://x.example/i', privacy: '' } });
    await tick(fixture);
    http.expectOne('/api/v1/instance').flush({});
  });

  it('shows the lock-out message', async () => {
    const { fixture, el, input } = await render();
    input('passwordAuth').click();
    el.querySelector('form button')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await tick(fixture);
    http.expectOne('/api/v1/admin/instance').flush({ error: { code: 'last_sign_in_method', message: 'm' } }, { status: 409, statusText: 'Conflict' });
    await tick(fixture);
    expect(el.textContent).toContain('link an OIDC identity to an admin account first');
  });

  it('reports queued katas and the semantic-search-off text', async () => {
    const { fixture, el } = await render();
    const btn = el.querySelector<HTMLButtonElement>('#reindex')!;
    btn.click();
    http.expectOne('/api/v1/admin/search/reindex').flush({ queued: 12 }, { status: 202, statusText: 'Accepted' });
    await tick(fixture);
    expect(el.textContent).toContain('12 katas queued.');
    btn.click();
    http.expectOne('/api/v1/admin/search/reindex').flush({ error: { code: 'semantic_search_off', message: 'm' } }, { status: 409, statusText: 'Conflict' });
    await tick(fixture);
    expect(el.textContent).toContain('Semantic search is not configured on this instance.');
  });

  it('shows the instance history and refetches it after saving', async () => {
    const { fixture, el, input } = await render();
    const history = http.expectOne((r) => r.url === '/api/v1/admin/instance/history');
    expect(history.request.params.get('area')).toBe('instance');
    expect(history.request.params.get('limit')).toBe('20');
    history.flush({ entries: [], total: 0, nextOffset: null });
    await tick(fixture);
    expect(el.textContent).toContain('No changes recorded yet.');

    input('name').value = 'Dojo';
    input('name').dispatchEvent(new Event('input'));
    el.querySelector('form button')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await tick(fixture);
    http.expectOne('/api/v1/admin/instance').flush({ ...settings, name: 'Dojo' });
    await tick(fixture);
    http.expectOne('/api/v1/instance').flush({});
    http.expectOne((r) => r.url === '/api/v1/admin/instance/history').flush({
      entries: [{ id: 'h1', at: '2026-11-28T14:03:00Z', by: { id: 'u1', handle: 'alice' }, changes: [{ field: 'name', old: 'K', new: 'Dojo' }] }],
      total: 1,
      nextOffset: null,
    });
    await tick(fixture);
    const row = el.querySelector('kt-settings-history tbody tr');
    expect(row?.textContent).toContain('alice');
    expect(row?.textContent).toContain('name');
    expect(row?.textContent).toContain('K → Dojo');
  });
});
