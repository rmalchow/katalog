import { Component, effect, inject, input, signal } from '@angular/core';
import { ApiClient, ApiError, Avatar, Badge, ErrorAlert, List, Page, Row, Section, Time, type KataSummary, type Profile } from '@katalog/shared';
import { PageTitle } from '../../title-strategy';
import { NotFoundPage } from '../not-found/not-found';
import { HANDLE_PATTERN } from '../account/profile/profile';

/** /:handle. The api answers 404 for unknown and for not-visible handles alike. */
@Component({
  selector: 'kt-profile-page',
  imports: [Avatar, Badge, ErrorAlert, List, Page, Row, Section, Time, NotFoundPage],
  template: `
    @if (notFound()) {
      <kt-not-found-page />
    } @else {
      <kt-page [heading]="'@' + handle()" [lede]="profile()?.displayName">
        <kt-avatar media size="l" [handle]="handle()" />
        @if (profile(); as p) {
          <span meta>Joined <kt-time [value]="p.createdAt" mode="date" /></span>
        }
        <kt-error-alert [error]="error()" />
        @if (profile()) {
          <kt-section heading="Katas">
            <kt-list label="Katas" state="ready" [count]="katas().length" emptyText="No katas yet.">
              @for (k of katas(); track k.id) {
                <li ktRow [link]="['/katas', k.owner, k.name]">
                  {{ k.title ?? k.name }}
                  @if (k.draft) { <kt-badge>draft</kt-badge> }
                  <span secondary>{{ tags(k) }}</span>
                </li>
              }
            </kt-list>
          </kt-section>
        }
      </kt-page>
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
      this.title.set(p.displayName ? `${p.displayName} (@${p.handle})` : `@${p.handle}`);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }
}
