import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo } from '@katalog/shared';
import { UserNewPage } from './user-new';

describe('UserNewPage', () => {
  it('shows no form when password sign-in is off', () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    TestBed.inject(InstanceInfo).instance.set({
      name: 'K', passwordAuth: false, selfSignup: false, legal: { imprint: '', privacy: '' }, cliInstall: '', cliVersion: null, installScript: null,
      urls: { public: 'https://www.x.org', admin: 'https://admin.x.org' },
    });
    const fixture = TestBed.createComponent(UserNewPage);
    fixture.detectChanges();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.textContent).toContain('password sign-in');
    expect(el.querySelector('form')).toBeNull();
  });
});
