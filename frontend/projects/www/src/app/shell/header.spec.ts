import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo, Session, type Instance, type Me } from '@katalog/shared';
import { Header } from './header';

describe('Header', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  });

  async function render(me: Me | null): Promise<HTMLElement> {
    TestBed.inject(Session).me.set(me);
    const fixture = TestBed.createComponent(Header);
    await fixture.whenStable();
    return fixture.nativeElement;
  }

  it('offers "Sign in" when signed out', async () => {
    const el = await render(null);
    expect(el.textContent).toContain('Sign in');
    expect(el.querySelector('details')).toBeNull();
  });

  it('shows the handle menu when signed in', async () => {
    const el = await render({ handle: 'alice' } as Me);
    expect(el.querySelector('summary')?.textContent).toContain('@alice');
    expect(el.textContent).toContain('Sign out');
    expect(el.textContent).not.toContain('Sign in');
  });

  describe('Admin link', () => {
    const admin = 'https://admin.katalog.acmealias.org';
    beforeEach(() =>
      TestBed.inject(InstanceInfo).instance.set({ name: 'K', urls: { public: 'https://www.katalog.acmealias.org', admin } } as Instance),
    );

    it('is shown to admins', async () => {
      const el = await render({ handle: 'ops', role: 'admin' } as Me);
      expect(el.querySelector(`a[href="${admin}"]`)?.textContent).toContain('Admin');
    });

    it('is hidden from users', async () => {
      const el = await render({ handle: 'bob', role: 'user' } as Me);
      expect(el.querySelector(`a[href="${admin}"]`)).toBeNull();
    });
  });
});
