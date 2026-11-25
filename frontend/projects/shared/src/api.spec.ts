import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { ApiClient, ApiError } from './api';
import { messageFor } from './messages';
import { Session } from './session';

describe('ApiClient', () => {
  let api: ApiClient;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])] });
    api = TestBed.inject(ApiClient);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());

  async function failWith(flush: (url: string) => void): Promise<ApiError> {
    const p = api.get('/api/v1/x').catch((e: unknown) => e);
    flush('/api/v1/x');
    const e = await p;
    expect(e).toBeInstanceOf(ApiError);
    return e as ApiError;
  }

  it('resolves the body and sends query params', async () => {
    const p = api.get<{ a: number }>('/api/v1/search/katas', { q: 'go', limit: 50 });
    http.expectOne('/api/v1/search/katas?q=go&limit=50').flush({ a: 1 });
    expect(await p).toEqual({ a: 1 });
  });

  it('turns the envelope into ApiError(status, code, message)', async () => {
    const e = await failWith((u) =>
      http.expectOne(u).flush({ error: { code: 'handle_taken', message: 'handle is taken' } }, { status: 409, statusText: 'Conflict' }),
    );
    expect([e.status, e.code, e.message]).toEqual([409, 'handle_taken', 'handle is taken']);
    expect(messageFor(e)).toBe('This handle is taken.');
  });

  it('shows the api message for an unknown code', async () => {
    const e = await failWith((u) =>
      http.expectOne(u).flush({ error: { code: 'new_thing', message: 'new thing' } }, { status: 400, statusText: 'Bad Request' }),
    );
    expect(messageFor(e)).toBe('new thing');
  });

  it('maps a non-envelope 502 to unavailable', async () => {
    const e = await failWith((u) => http.expectOne(u).flush('<html>Bad Gateway</html>', { status: 502, statusText: 'Bad Gateway' }));
    expect([e.status, e.code]).toEqual([502, 'unavailable']);
  });

  it('maps a network failure (status 0) to unavailable', async () => {
    const e = await failWith((u) => http.expectOne(u).error(new ProgressEvent('error'), { status: 0 }));
    expect([e.status, e.code]).toEqual([0, 'unavailable']);
  });

  it('sets Session.me to null on 401', async () => {
    const session = TestBed.inject(Session);
    session.me.set({ handle: 'alice' } as never);
    const e = await failWith((u) =>
      http.expectOne(u).flush({ error: { code: 'unauthorized', message: 'sign in' } }, { status: 401, statusText: 'Unauthorized' }),
    );
    expect(e.status).toBe(401);
    expect(session.me()).toBeNull();
  });
});
