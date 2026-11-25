import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { AttemptsPage } from './attempts';

const attempt = {
  id: 'a1',
  kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool' },
  version: 'v1.0.0',
  status: 'passed',
  progress: { met: 3, total: 3 },
  lastActivityAt: new Date().toISOString(),
  passedAt: new Date().toISOString(),
};

async function open(state?: string) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  const fixture = TestBed.createComponent(AttemptsPage);
  if (state) fixture.componentRef.setInput('state', state);
  await fixture.whenStable();
  const http = TestBed.inject(HttpTestingController);
  const settle = async () => {
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
  };
  return { fixture, http, settle, el: fixture.nativeElement as HTMLElement };
}

describe('AttemptsPage', () => {
  it('requests completed attempts and lists them', async () => {
    const { http, settle, el } = await open('completed');
    const req = http.expectOne((r) => r.url === '/api/v1/attempts');
    expect(req.request.params.get('state')).toBe('completed');
    req.flush({ attempts: [attempt] });
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')?.textContent).toContain('Worker pool');
    expect(el.textContent).toContain('alice/go-worker-pool · v1.0.0');
    const checked = [...el.querySelectorAll('[role=radio][aria-checked=true]')].map((b) => b.textContent?.trim());
    expect(checked).toEqual(['Completed']);
  });

  it('links to /katas when there are no attempts', async () => {
    const { http, settle, el } = await open();
    const req = http.expectOne('/api/v1/attempts');
    expect(req.request.params.has('state')).toBe(false);
    req.flush({ attempts: [] });
    await settle();
    expect(el.textContent).toContain('No attempts yet.');
    expect(el.querySelector('a[href="/katas"]')).toBeTruthy();
  });

  it('says which filter is empty and navigates on a segment click', async () => {
    const { http, settle, el } = await open('open');
    http.expectOne('/api/v1/attempts?state=open').flush({ attempts: [] });
    await settle();
    expect(el.textContent).toContain('No open attempts');
    expect(el.querySelector('a[href="/katas"]')).toBeNull();

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const seg = (label: string) => [...el.querySelectorAll<HTMLButtonElement>('[role=radio]')].find((b) => b.textContent?.trim() === label)!;
    seg('Open').click(); // already selected: no navigation
    expect(navigate).not.toHaveBeenCalled();
    seg('All').click();
    expect(navigate).toHaveBeenLastCalledWith(['/attempts'], { queryParams: { state: null } });
  });
});
