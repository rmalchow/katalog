import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Session, type AttemptDetail, type Me } from '@katalog/shared';
import { AttemptPage } from './attempt';

const attempt = (): AttemptDetail => ({
  id: 'a1',
  learner: 'bob',
  kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool with channels' },
  version: 'v1.0.0',
  name: 'go-worker-pool-1',
  branch: 'main',
  cloneUrl: 'https://www.example/git/bob/go-worker-pool-1.git',
  status: 'needs_corrections',
  progress: { met: 2, total: 3 },
  startedAt: '2026-11-25T10:00:00Z',
  lastActivityAt: '2026-11-26T09:12:00Z',
  passedAt: null,
  submissionCount: 1,
  objectives: [
    { id: 'bounded-concurrency', title: 'At most N jobs run at the same time', met: true },
    { id: 'all-results', title: 'Every result is returned', met: true },
    { id: 'clean-cancellation', title: 'Cancellation stops the workers', met: false },
  ],
  submissions: [
    {
      id: 's1',
      number: 1,
      tag: 'submission/1',
      commit: 'a1b2c3d4e5',
      submittedAt: '2026-11-26T09:12:00Z',
      reviews: [
        {
          id: 'r1',
          submissionId: 's1',
          reviewerKind: 'ai',
          reviewer: 'bob',
          trust: 'self_reported',
          verdict: 'needs_work',
          met: 2,
          total: 3,
          objectives: [
            { id: 'all-results', met: true },
            { id: 'bounded-concurrency', met: true },
            { id: 'clean-cancellation', met: false, comment: 'leaks the feeder goroutine' },
          ],
          summary: '<b>done</b>',
          createdAt: '2026-11-26T09:13:00Z',
          deciding: true,
        },
      ],
    },
  ],
});

// The api's Promise resolves after the flush; let it settle, then render.
async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

async function open(handle: string, role: Me['role'] = 'user') {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set({ handle, role } as Me);
  const http = TestBed.inject(HttpTestingController);
  const fixture = TestBed.createComponent(AttemptPage);
  fixture.componentRef.setInput('id', 'a1');
  await fixture.whenStable();
  http.expectOne('/api/v1/attempts/a1').flush(attempt());
  await settle(fixture);
  return { fixture, http, el: fixture.nativeElement as HTMLElement };
}

describe('AttemptPage', () => {
  it('shows the learner the resume and clone commands and no review form', async () => {
    const { el } = await open('bob');
    const codes = [...el.querySelectorAll('pre')].map((p) => p.textContent?.trim());
    expect(codes).toContain('katalog resume go-worker-pool-1');
    expect(codes).toContain('git clone https://www.example/git/bob/go-worker-pool-1.git');
    expect(el.querySelector('kt-review-form')).toBeNull();
    expect(el.textContent?.toLowerCase()).toContain('self-reported');
    expect(el.textContent).toContain('leaks the feeder goroutine');
  });

  it('shows the review summary literally', async () => {
    const { el } = await open('bob');
    const summary = el.querySelector('.summary')!;
    expect(summary.textContent).toBe('<b>done</b>');
    expect(summary.querySelector('b')).toBeNull();
  });

  it('offers the kata owner the form; passed marks every objective met, then reloads', async () => {
    const { fixture, http, el } = await open('alice');
    expect(el.textContent).not.toContain('katalog resume');
    const form = el.querySelector('kt-review-form')!;
    expect(form).not.toBeNull();

    (form.querySelector('input[value="passed"]') as HTMLInputElement).click();
    const summary = form.querySelector('textarea')!;
    summary.value = 'Well done.';
    summary.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    const boxes = [...form.querySelectorAll<HTMLInputElement>('input[type=checkbox]')];
    expect(boxes.every((b) => b.checked && b.disabled)).toBe(true);

    (form.querySelector('button[type=submit]') as HTMLButtonElement).click();
    const req = http.expectOne('/api/v1/submissions/s1/reviews');
    expect(req.request.body).toEqual({
      reviewerKind: 'human',
      verdict: 'passed',
      objectives: [
        { id: 'bounded-concurrency', met: true },
        { id: 'all-results', met: true },
        { id: 'clean-cancellation', met: true },
      ],
      summary: 'Well done.',
    });
    req.flush({}, { status: 201, statusText: 'Created' });
    await settle(fixture);
    http.expectOne('/api/v1/attempts/a1').flush(attempt());
    await settle(fixture);
    http.verify();
  });

  it('requires a summary before posting', async () => {
    const { fixture, http, el } = await open('alice');
    (el.querySelector('kt-review-form button[type=submit]') as HTMLButtonElement).click();
    await fixture.whenStable();
    http.expectNone('/api/v1/submissions/s1/reviews');
    expect(el.querySelector('kt-field .error')?.textContent).toContain('Write a summary');
  });

  it('offers admins the form on platform katas', async () => {
    TestBed.resetTestingModule();
    const a = attempt();
    a.kata.owner = 'katalog';
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    TestBed.inject(Session).me.set({ handle: 'root', role: 'admin' } as Me);
    const fixture = TestBed.createComponent(AttemptPage);
    fixture.componentRef.setInput('id', 'a1');
    await fixture.whenStable();
    TestBed.inject(HttpTestingController).expectOne('/api/v1/attempts/a1').flush(a);
    await settle(fixture);
    expect((fixture.nativeElement as HTMLElement).querySelector('kt-review-form')).not.toBeNull();
  });
});
