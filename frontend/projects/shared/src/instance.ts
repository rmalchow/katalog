import { Injectable, inject, provideAppInitializer, signal, type EnvironmentProviders } from '@angular/core';
import { ApiClient } from './api';
import type { Instance, Provider } from './models';

/** The public instance information, loaded once at start; sign-in providers on first use. */
@Injectable({ providedIn: 'root' })
export class InstanceInfo {
  private readonly api = inject(ApiClient);
  private providersOnce?: Promise<Provider[]>;

  /** null until loaded, and if the api could not be reached at start. */
  readonly instance = signal<Instance | null>(null);

  async load(): Promise<void> {
    try {
      this.instance.set(await this.api.get<Instance>('/api/v1/instance'));
    } catch {
      this.instance.set(null); // the app still boots; pages fall back to their closed/neutral state
    }
  }

  /** GET /api/v1/auth/providers, requested once; a failure is retried on the next call. */
  providers(): Promise<Provider[]> {
    this.providersOnce ??= this.api
      .get<{ providers: Provider[] }>('/api/v1/auth/providers')
      .then((r) => r.providers)
      .catch((e: unknown) => {
        this.providersOnce = undefined;
        throw e;
      });
    return this.providersOnce;
  }
}

/** Loads the instance information once before the app starts. */
export function provideInstance(): EnvironmentProviders {
  return provideAppInitializer(() => inject(InstanceInfo).load());
}
