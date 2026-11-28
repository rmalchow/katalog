import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { describe, expect, it, vi } from 'vitest';
import { Subnav, type SubnavLink } from './subnav';

@Component({ template: '' })
class Blank {}

@Component({ imports: [Subnav], template: `<kt-subnav label="Profile" [links]="links()" />` })
class Host {
  readonly links = signal<SubnavLink[]>(['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((t) => ({ label: t.toUpperCase(), link: ['/', t] })));
}

describe('kt-subnav', () => {
  it('scrolls only its row to centre a tab that becomes current outside it, on load and after a navigation', async () => {
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => (cb(0), 0));
    try {
      TestBed.configureTestingModule({ providers: [provideRouter([{ path: '**', component: Blank }])] });
      const router = TestBed.inject(Router);
      await router.navigateByUrl('/g');
      const f = TestBed.createComponent(Host);
      const el = f.nativeElement as HTMLElement;
      const ul = () => el.querySelector('ul')!;
      // jsdom has no layout: a 100px row of seven 60px tabs, scrolled by what reveal() sets.
      const tabLeft = (a: Element) => [...el.querySelectorAll('a')].indexOf(a as HTMLAnchorElement) * 60;
      Object.defineProperty(HTMLUListElement.prototype, 'scrollWidth', { configurable: true, get: () => 420 });
      Object.defineProperty(HTMLUListElement.prototype, 'clientWidth', { configurable: true, get: () => 100 });
      let scrolled = 0; // jsdom does not keep scrollLeft
      Object.defineProperty(HTMLUListElement.prototype, 'scrollLeft', { configurable: true, get: () => scrolled, set: (v: number) => (scrolled = v) });
      vi.spyOn(HTMLUListElement.prototype, 'getBoundingClientRect').mockReturnValue({ left: 0, right: 100, width: 100 } as DOMRect);
      vi.spyOn(HTMLAnchorElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLAnchorElement) {
        const left = tabLeft(this) - ul().scrollLeft;
        return { left, right: left + 60, width: 60 } as DOMRect;
      });
      f.detectChanges();
      await f.whenStable();
      expect(el.querySelector('a.current')?.textContent).toBe('G');
      expect(ul().scrollLeft).toBe(360 + 30 - 50);

      await router.navigateByUrl('/a');
      f.detectChanges();
      await f.whenStable();
      expect(el.querySelector('a.current')?.textContent).toBe('A');
      expect(ul().scrollLeft).toBe(-20); // A sat at -340: centring asks for 340 - 360; a browser clamps that to 0
    } finally {
      vi.unstubAllGlobals();
      vi.restoreAllMocks();
      delete (HTMLUListElement.prototype as { scrollWidth?: number }).scrollWidth;
      delete (HTMLUListElement.prototype as { clientWidth?: number }).clientWidth;
      delete (HTMLUListElement.prototype as { scrollLeft?: number }).scrollLeft;
    }
  });
});
