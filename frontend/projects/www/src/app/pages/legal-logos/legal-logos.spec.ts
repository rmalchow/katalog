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
    TestBed.inject(HttpTestingController).verify();
  });
});
