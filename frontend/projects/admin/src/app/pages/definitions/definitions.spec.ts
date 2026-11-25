import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { DefinitionsPage } from './definitions';

describe('DefinitionsPage', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] }));

  async function settle(fixture: { whenStable(): Promise<unknown> }) {
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
  }

  it('flags a persona repository that is not indexed yet', async () => {
    const fixture = TestBed.createComponent(DefinitionsPage);
    fixture.componentRef.setInput('kind', 'persona');
    await fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/v1/personas').flush({ personas: [{ owner: 'katalog', name: 'socratic', title: 'Socratic', summary: 'Asks.' }] });
    http
      .expectOne((r) => r.url === '/api/v1/admin/repositories' && r.params.get('kind') === 'persona' && r.params.get('owner') === 'katalog')
      .flush({
        repositories: [
          { id: '1', owner: 'katalog', name: 'socratic', kind: 'persona', cloneUrl: 'https://x/git/katalog/socratic.git' },
          { id: '2', owner: 'katalog', name: 'strict-mentor', kind: 'persona', cloneUrl: 'https://x/git/katalog/strict-mentor.git' },
        ],
      });
    await settle(fixture);
    const text = (fixture.nativeElement as HTMLElement).textContent!;
    expect(text.match(/not indexed yet/g)).toHaveLength(1);
    expect(text).toContain('git clone https://x/git/katalog/strict-mentor.git');
  });

  it('creates an agent repository as katalog, signed_in', async () => {
    const fixture = TestBed.createComponent(DefinitionsPage);
    fixture.componentRef.setInput('kind', 'agent');
    await fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/v1/agents').flush({ agents: [] });
    http.expectOne((r) => r.url === '/api/v1/admin/repositories').flush({ repositories: [] });
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const input = el.querySelector('input')!;
    input.value = 'cursor';
    input.dispatchEvent(new Event('input'));
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    const req = http.expectOne('/api/v1/admin/repositories');
    expect(req.request.body).toEqual({ owner: 'katalog', name: 'cursor', kind: 'agent', visibility: 'signed_in' });
    req.flush({ id: '3', owner: 'katalog', name: 'cursor', kind: 'agent', cloneUrl: 'https://x/git/katalog/cursor.git' });
    await settle(fixture);
    expect(el.textContent).toContain('git clone https://x/git/katalog/cursor.git');
  });
});
