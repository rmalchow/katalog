import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Session, type Me } from '@katalog/shared';
import { routes } from '../../app.routes';

async function open(url: string, me: Me | null) {
  TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set(me);
  const harness = await RouterTestingHarness.create(url);
  const el = harness.routeNativeElement!;
  const tabs = () => [...el.querySelectorAll<HTMLAnchorElement>('kt-subnav a')];
  return { harness, el, tabs, http: TestBed.inject(HttpTestingController) };
}

describe('Katas layout', () => {
  it('shows the heading and the tabs All, My katas, My attempts when signed in, marking the current one', async () => {
    const { el, tabs } = await open('/katas/mine', { handle: 'bob' } as Me);
    expect(el.querySelector('h1')?.textContent).toContain('Katas');
    expect(tabs().map((a) => [a.textContent?.trim(), a.getAttribute('href')])).toEqual([
      ['All', '/katas'],
      ['My katas', '/katas/mine'],
      ['My attempts', '/katas/attempts'],
    ]);
    expect(tabs().filter((a) => a.getAttribute('aria-current') === 'page').map((a) => a.textContent?.trim())).toEqual(['My katas']);
  });

  it('keeps the heading and tabs while switching tabs; All is current only on /katas', async () => {
    const { harness, el, tabs } = await open('/katas', { handle: 'bob' } as Me);
    const heading = el.querySelector('h1');
    expect(tabs().find((a) => a.getAttribute('aria-current') === 'page')?.textContent?.trim()).toBe('All');
    await harness.navigateByUrl('/katas/attempts');
    expect(harness.routeNativeElement!.querySelector('h1')).toBe(heading);
    expect(tabs().find((a) => a.getAttribute('aria-current') === 'page')?.textContent?.trim()).toBe('My attempts');
  });

  it('shows the catalogue without tabs to a signed-out visitor', async () => {
    const { el, tabs } = await open('/katas', null);
    expect(el.querySelector('h1')?.textContent).toContain('Katas');
    expect(tabs()).toEqual([]);
  });

  it('each tab asks for 10 entries', async () => {
    for (const [url, api] of [['/katas', '/api/v1/search/katas'], ['/katas/mine', '/api/v1/katas'], ['/katas/attempts', '/api/v1/attempts']]) {
      const { http } = await open(url, { handle: 'bob' } as Me);
      expect(http.expectOne((r) => r.url === api).request.params.get('limit')).toBe('10');
      TestBed.resetTestingModule();
    }
  });

  it('each tab link carries the query its tab last had, without page; no tab takes over another', async () => {
    const { harness, tabs } = await open('/katas/attempts?state=needs_corrections&language=go&page=2', { handle: 'bob' } as Me);
    const href = (label: string) => tabs().find((a) => a.textContent?.trim() === label)?.getAttribute('href');
    expect(href('My attempts')).toBe('/katas/attempts?state=needs_corrections&language=go');
    await harness.navigateByUrl('/katas?language=go');
    expect(href('All')).toBe('/katas?language=go');
    expect(href('My katas')).toBe('/katas/mine');
    await harness.navigateByUrl(href('My attempts')!);
    expect(harness.routeNativeElement!.querySelector('kt-attempts-page')).not.toBeNull();
    expect(TestBed.inject(Router).url).toBe('/katas/attempts?state=needs_corrections&language=go');
    await harness.navigateByUrl(href('All')!);
    expect(TestBed.inject(Router).url).toBe('/katas?language=go');
  });
});
