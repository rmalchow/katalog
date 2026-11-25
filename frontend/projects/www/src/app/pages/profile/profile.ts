import { DatePipe } from '@angular/common';
import { Component, effect, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError, type KataSummary, type Profile } from '@katalog/shared';
import { PageTitle } from '../../title-strategy';
import { ErrorAlert } from '../../ui/error-alert';
import { NotFoundPage } from '../not-found/not-found';
import { HANDLE_PATTERN } from '../account/profile/profile';

/** /:handle. The api answers 404 for unknown and for not-visible handles alike. */
@Component({
  selector: 'kt-profile-page',
  imports: [RouterLink, DatePipe, ErrorAlert, NotFoundPage],
  template: `
    @if (notFound()) {
      <kt-not-found />
    } @else {
      <h1>{{ profile()?.displayName ?? handle() }} <small class="muted">&#64;{{ handle() }}</small></h1>
      <kt-error-alert [error]="error()" />
      @if (profile(); as p) {
        <p class="muted">Joined {{ p.createdAt | date: 'MMMM y' }}</p>
        <h2>Katas</h2>
        @if (katas().length) {
          <ul class="stack">
            @for (k of katas(); track k.id) {
              <li>
                <a [routerLink]="['/katas', k.owner, k.name]">{{ k.title ?? k.name }}</a>
                @if (k.draft) { <span class="badge muted">draft</span> }
                <span class="muted">{{ tags(k) }}</span>
              </li>
            }
          </ul>
        } @else {
          <p class="muted">No katas yet.</p>
        }
      }
    }
  `,
})
export class ProfilePage {
  private readonly api = inject(ApiClient);
  private readonly title = inject(PageTitle);
  readonly handle = input.required<string>();
  protected readonly profile = signal<Profile | null>(null);
  protected readonly katas = signal<KataSummary[]>([]);
  protected readonly notFound = signal(false);
  protected readonly error = signal<unknown>(null);

  constructor() {
    effect(() => void this.load(this.handle()));
  }

  protected tags(k: KataSummary): string {
    return [k.languages?.[0], k.difficulty].filter(Boolean).join(' · ');
  }

  private async load(handle: string): Promise<void> {
    this.profile.set(null);
    this.katas.set([]);
    this.error.set(null);
    const valid = handle.length >= 2 && handle.length <= 39 && HANDLE_PATTERN.test(handle);
    this.notFound.set(!valid);
    if (!valid) return;
    try {
      const p = await this.api.get<Profile>(`/api/v1/users/${encodeURIComponent(handle)}`);
      const k = await this.api.get<{ katas: KataSummary[] }>('/api/v1/katas', { owner: handle });
      if (handle !== this.handle()) return;
      this.profile.set(p);
      this.katas.set(k.katas);
      this.title.set(`${p.displayName} (@${p.handle})`);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }
}
