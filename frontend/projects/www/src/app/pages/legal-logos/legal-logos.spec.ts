import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { LegalLogosPage } from './legal-logos';

describe('LegalLogosPage', () => {
  it('lists Rust with its licence and makes no api request', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(LegalLogosPage);
    await fixture.whenStable();
    const rows = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('li'));
    const rust = rows.find((li) => li.textContent?.includes('Rust'));
    expect(rust?.textContent).toContain('CC-BY-SA-4.0');
    const go = rows.find((li) => li.textContent?.includes('Go gopher'));
    expect(go?.textContent).toContain('Go gopher by Renée French, CC BY 4.0; icon from devicon (MIT)');
    const duke = rows.find((li) => li.textContent?.includes('Duke'));
    expect(duke?.textContent).toContain('© Sun Microsystems / Oracle, open-sourced under the New BSD licence');
    expect(duke?.textContent).toContain('BSD-3-Clause');
    expect(duke?.querySelector('a[href^="https://github.com/openjdk/duke/"]')).not.toBeNull();
    TestBed.inject(HttpTestingController).verify();
  });
});
