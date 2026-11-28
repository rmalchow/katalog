import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom, Observable } from 'rxjs';

/** A failed api call: `code` is the envelope's stable code, `message` its human text. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    /** JSON paths of the offending fields (`error.fields`, e.g. invalid_settings); empty when none. */
    readonly fields: readonly string[] = [],
  ) {
    super(message);
  }
}

/** Every non-2xx response as ApiError; anything that is not the api's envelope is `unavailable`. */
export function toApiError(res: HttpErrorResponse): ApiError {
  const e = (res.error as { error?: { code?: unknown; message?: unknown; fields?: unknown } } | null)?.error;
  if (e && typeof e.code === 'string' && typeof e.message === 'string') {
    const fields = Array.isArray(e.fields) ? e.fields.filter((f): f is string => typeof f === 'string') : [];
    return new ApiError(res.status, e.code, e.message, fields);
  }
  return new ApiError(res.status, 'unavailable', 'The service is not reachable. Try again in a moment.');
}

export type QueryParams = Record<string, string | number | boolean>;

/**
 * The api over HttpClient, as Promises. URLs are relative (`/api/v1/...`), so the browser sends the
 * session cookie by itself. A 204 resolves to null.
 */
@Injectable({ providedIn: 'root' })
export class ApiClient {
  private readonly http = inject(HttpClient);

  /**
   * Called on every 401. Session sets it (to `me.set(null)`), so this file does not import
   * session.ts and the two avoid a circular import.
   */
  onUnauthorized: () => void = () => undefined;

  get<T>(url: string, params?: QueryParams): Promise<T> {
    return this.send(this.http.get<T>(url, { params }));
  }

  post<T = null>(url: string, body: unknown = {}): Promise<T> {
    return this.send(this.http.post<T>(url, body));
  }

  patch<T>(url: string, body: unknown): Promise<T> {
    return this.send(this.http.patch<T>(url, body));
  }

  put<T = null>(url: string, body: unknown = {}): Promise<T> {
    return this.send(this.http.put<T>(url, body));
  }

  delete<T = null>(url: string): Promise<T> {
    return this.send(this.http.delete<T>(url));
  }

  private async send<T>(req: Observable<T>): Promise<T> {
    try {
      return await firstValueFrom(req);
    } catch (err) {
      if (!(err instanceof HttpErrorResponse)) throw err;
      if (err.status === 401) this.onUnauthorized();
      throw toApiError(err);
    }
  }
}
