import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo } from '@katalog/shared';
import { HomePage } from './home';

function render(selfSignup: boolean): HTMLElement {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(InstanceInfo).instance.set({
    name: 'Katalog Dev', passwordAuth: true, selfSignup, legal: { imprint: '', privacy: '' },
    cliInstall: 'curl -fsSL https://www.katalog.acmealias.org/install.sh | sh', cliVersion: null, installScript: null,
    urls: { public: 'https://www.katalog.acmealias.org', admin: null },
  });
  const fixture = TestBed.createComponent(HomePage);
  fixture.detectChanges();
  return fixture.nativeElement;
}

const links = (el: HTMLElement) => Array.from(el.querySelectorAll('a')).map((a) => [a.textContent?.trim(), a.getAttribute('href')]);

describe('HomePage', () => {
  it('has one h1 (the claim), the instance name, and no sign-in link', () => {
    const el = render(true);
    expect(el.querySelectorAll('h1').length).toBe(1);
    expect(el.querySelector('h1')?.textContent).toContain('Learn to code by doing');
    expect(el.textContent).toContain('Katalog Dev');
    expect(el.querySelector('a[href="/signin"]')).toBeNull();
    expect(el.querySelector('kt-copy-command')?.textContent).toContain('install.sh');
  });

  it('offers browsing and sign-up while self-signup is open', () => {
    expect(links(render(true))).toEqual([['Browse katas', '/katas'], ['Create an account', '/signup']]);
  });

  it('offers "How it works" instead of sign-up while self-signup is closed', () => {
    const el = render(false);
    expect(links(el)).toEqual([['Browse katas', '/katas'], ['How it works', '#how']]);
    expect(el.querySelector('#how')?.textContent).toBe('How it works');
  });
});
