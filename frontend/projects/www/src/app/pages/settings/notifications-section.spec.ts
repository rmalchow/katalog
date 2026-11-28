import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Session, type Me, type NotificationPreference } from '@katalog/shared';
import { NotificationsSection } from './notifications-section';

const types: NotificationPreference[] = [
  { type: 'attempt_started', label: 'Attempt started at your kata', description: 'Someone starts an attempt.', inbox: true, email: true, defaults: { inbox: true, email: false } },
  { type: 'kata_starred', label: 'Kata starred', description: 'Someone stars your kata.', inbox: true, email: false, defaults: { inbox: true, email: false } },
];

async function open(me: Partial<Me> = { email: 'a@example.com', emailVerified: true }) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set({ handle: 'alice', ...me } as Me);
  const http = TestBed.inject(HttpTestingController);
  const f = TestBed.createComponent(NotificationsSection);
  http.expectOne('/api/v1/me/notification-preferences').flush({ types });
  await f.whenStable();
  const settle = async () => {
    await new Promise((r) => setTimeout(r));
    await f.whenStable();
  };
  const el = f.nativeElement as HTMLElement;
  const sw = (label: string) => el.querySelector<HTMLInputElement>(`input[role=switch][aria-label="${label}"]`)!;
  return { http, settle, el, sw };
}

describe('NotificationsSection', () => {
  it('shows each type with its switches and saves a change at once', async () => {
    const { http, settle, el, sw } = await open();
    expect(el.textContent).toContain('Attempt started at your kata');
    expect(sw('Email: Attempt started at your kata').checked).toBe(true);
    expect(sw('Email: Kata starred').checked).toBe(false);
    expect(el.textContent).not.toContain('verified address');
    sw('Email: Attempt started at your kata').click();
    const req = http.expectOne('/api/v1/me/notification-preferences');
    expect(req.request.method).toBe('PUT');
    expect(req.request.body).toEqual({ types: [{ type: 'attempt_started', inbox: true, email: false }] });
    req.flush({ types });
    await settle();
    expect(el.querySelector('[role=status]')?.textContent).toContain('Saved');
  });

  it('restores the switch and shows the error when saving fails', async () => {
    const { http, settle, el, sw } = await open();
    sw('Inbox: Kata starred').click();
    http.expectOne('/api/v1/me/notification-preferences').flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'x' });
    await settle();
    expect(sw('Inbox: Kata starred').checked).toBe(true);
    expect(el.querySelector('[role=alert]')).not.toBeNull();
  });

  it('says that email needs a verified address', async () => {
    const { el } = await open({ email: 'b@example.com', emailVerified: false });
    expect(el.textContent).toContain('Emails are sent only to a verified address');
    expect(el.querySelector('a[href="/alice/settings/security"]')).not.toBeNull();
  });
});
