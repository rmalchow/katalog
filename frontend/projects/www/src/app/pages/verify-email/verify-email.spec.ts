import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { VerifyEmailPage } from './verify-email';

describe('VerifyEmailPage', () => {
  it('offers a new link on invalid_token', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(VerifyEmailPage);
    fixture.componentRef.setInput('token', 'used');
    fixture.detectChanges();
    await Promise.resolve();
    http.expectOne('/api/v1/auth/verify').flush(
      { error: { code: 'invalid_token', message: 'x' } },
      { status: 400, statusText: 'Bad Request' },
    );
    const el: HTMLElement = fixture.nativeElement;
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.textContent).toContain('used or expired');
    }, { timeout: 10_000 });
    expect(el.querySelector('input[type=email]')).not.toBeNull();
    expect(el.textContent).toContain('Send a new link');
  });
});
