import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { RepositoriesPage } from './repositories';

describe('RepositoriesPage', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] }),
  );

  it('forwards the kind filter from the URL', async () => {
    const fixture = TestBed.createComponent(RepositoriesPage);
    fixture.componentRef.setInput('kind', 'kata');
    await fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    const req = http.expectOne((r) => r.url === '/api/v1/admin/repositories');
    expect(req.request.params.get('kind')).toBe('kata');
    expect([req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['0', '10']);
    req.flush({
      total: 1,
      repositories: [{ id: '1', owner: 'alice', name: 'k', kind: 'kata', visibility: 'public', cloneUrl: 'https://x/k.git', createdAt: '2026-11-24T00:00:00Z' }],
    });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('alice');
  });
});
