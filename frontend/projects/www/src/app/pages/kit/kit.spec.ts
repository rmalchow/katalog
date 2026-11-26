import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { ICON_NAMES } from '@katalog/shared';
import { KitPage } from './kit';

describe('KitPage', () => {
  it('renders every icon and makes no HTTP request', async () => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    const fixture = TestBed.createComponent(KitPage);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('h1')?.textContent).toContain('Kit');
    const text = el.textContent ?? '';
    for (const n of ICON_NAMES) expect(text).toContain(n);
    expect(el.querySelectorAll('[data-testid=icon]').length).toBe(ICON_NAMES.length);
    expect(el.querySelectorAll('kt-combobox').length).toBe(5);
    expect(el.querySelector('kt-connection-hint[role=status]')?.textContent).toContain('Reconnecting…');
    TestBed.inject(HttpTestingController).verify();
  });
});
