import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { TitleStrategy, provideRouter } from '@angular/router';
import { PageTitle } from '../../title-strategy';
import { ProfilePage } from './profile';

async function open(handle: string) {
  TestBed.configureTestingModule({
    providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: TitleStrategy, useExisting: PageTitle }],
  });
  const fixture = TestBed.createComponent(ProfilePage);
  fixture.componentRef.setInput('handle', handle);
  await fixture.whenStable();
  const http = TestBed.inject(HttpTestingController);
  const tick = async () => {
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
  };
  return { fixture, http, tick };
}

describe('ProfilePage', () => {
  it('titles a user without display name "@handle"', async () => {
    const { http, tick } = await open('smoke');
    http.expectOne('/api/v1/users/smoke').flush({ handle: 'smoke', displayName: '', createdAt: '2026-01-01T00:00:00Z' });
    await tick();
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: [] });
    await tick();
    expect(TestBed.inject(Title).getTitle()).toBe('@smoke · Katalog');
  });

  it('titles a 404 "Not found · Katalog"', async () => {
    const { http, tick } = await open('ghost');
    http.expectOne('/api/v1/users/ghost').flush({ error: { code: 'not_found', message: 'x' } }, { status: 404, statusText: 'Not Found' });
    await tick();
    expect(TestBed.inject(Title).getTitle()).toBe('Not found · Katalog');
  });
});
