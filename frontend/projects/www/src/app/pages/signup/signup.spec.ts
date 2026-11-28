import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo } from '@katalog/shared';
import { SignupPage } from './signup';

describe('SignupPage', () => {
  it('states closed and shows no form when self-signup is off', () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    TestBed.inject(InstanceInfo).instance.set({
      name: 'K', passwordAuth: true, selfSignup: false, legal: { imprint: '', privacy: '' }, cliInstall: '', cliVersion: null, installScript: null,
      urls: { public: 'https://www.katalog.acmealias.org', admin: 'https://www.katalog.acmealias.org/admin' },
    });
    const fixture = TestBed.createComponent(SignupPage);
    fixture.detectChanges();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.textContent).toContain('Sign-up is closed');
    expect(el.querySelector('form')).toBeNull();
  });
});
