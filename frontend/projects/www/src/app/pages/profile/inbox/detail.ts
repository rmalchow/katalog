import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Action, ApiClient, ErrorAlert, Icon, Session, State, Time, type Notification } from '@katalog/shared';
import { NotificationsService } from '../../../shell/notifications';
import { useProfileCrumbs } from '../profile-crumbs';
import { ProfileInbox } from './inbox';

/** `/<me>/inbox/<id>`: one notification beside the list; opening it marks it read. */
@Component({
  selector: 'kt-inbox-detail',
  imports: [RouterLink, Action, ErrorAlert, Icon, State, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <a class="back" [routerLink]="['/', handle(), 'inbox']" queryParamsHandling="preserve" [state]="{ keepFocus: true }"><kt-icon name="chevron-left" /> Inbox</a>
    @if (loadError()) {
      <kt-state kind="error" [error]="loadError()" (retry)="load(id())" />
    } @else if (item(); as n) {
      <article>
        <h3>{{ n.title }}</h3>
        <kt-time mode="datetime" [value]="n.createdAt" />
        <p class="text">{{ n.text }}</p>
        <kt-error-alert [error]="error()" />
        <div class="actions">
          <a ktAction tone="primary" [routerLink]="tree(n.link.href)">{{ n.link.label }}</a>
          @for (l of n.links; track l.href) { <a ktAction [routerLink]="tree(l.href)">{{ l.label }}</a> }
          <button ktAction kind="text" type="button" [busy]="busy()" (click)="mark(!n.read)">{{ n.read ? 'Mark unread' : 'Mark read' }}</button>
        </div>
      </article>
    } @else {
      <kt-state kind="loading" />
    }
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-3); }
    article { display: flex; flex-direction: column; gap: var(--space-2); }
    h3 { margin: 0; font-size: var(--font-size-l); overflow-wrap: anywhere; }
    kt-time { color: var(--color-text-muted); font-size: var(--font-size-s); }
    /* Plain text from the api, shown verbatim (design.md Decision 5). */
    .text { margin: 0; white-space: pre-line; overflow-wrap: anywhere; }
    .actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }
    .back { display: none; align-items: center; gap: var(--space-1); align-self: flex-start; }
    /* Only the detail shows on narrow screens: the way back to the list. */
    @container kt-split (max-width: 48rem) { .back { display: inline-flex; } }
  `,
})
export class InboxDetail {
  readonly id = input.required<string>();

  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly session = inject(Session);
  protected readonly handle = computed(() => this.session.me()?.handle ?? '');
  private readonly counter = inject(NotificationsService);
  private readonly inbox = inject(ProfileInbox);

  /** The fetched or list copy; the list's copy wins while it has the notification (it follows live events). */
  private readonly own = signal<Notification | null>(null);
  protected readonly item = computed(() => this.inbox.items()?.find((n) => n.id === this.id()) ?? this.own());
  protected readonly loadError = signal<unknown>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly busy = signal(false);
  protected readonly tree = (href: string) => this.router.parseUrl(href);

  constructor() {
    // profile-crumbs design.md Decision 2: `@bob / Inbox / <title>` in the profile band.
    useProfileCrumbs(() => [{ label: 'Inbox', link: ['/', this.handle(), 'inbox'] }, { label: this.item()?.title ?? 'Notification' }]);
    effect((onCleanup) => {
      const id = this.id();
      untracked(() => {
        this.inbox.selected.set(id);
        void this.load(id);
      });
      onCleanup(() => this.inbox.selected.set(null));
    });
  }

  /** Takes the list's copy, else fetches; then marks it read unless it already is. */
  protected async load(id: string): Promise<void> {
    this.own.set(null);
    this.loadError.set(null);
    this.error.set(null);
    let n = this.inbox.items()?.find((x) => x.id === id) ?? null;
    if (!n) {
      try {
        n = await this.api.get<Notification>(`/api/v1/me/notifications/${encodeURIComponent(id)}`);
      } catch (e) {
        if (id === this.id()) this.loadError.set(e);
        return;
      }
    }
    if (id !== this.id()) return;
    this.own.set(n);
    if (!n.read) await this.mark(true);
  }

  protected async mark(read: boolean): Promise<void> {
    const id = this.id();
    this.busy.set(true);
    this.error.set(null);
    try {
      const r = await this.api.patch<{ unread: number }>(`/api/v1/me/notifications/${encodeURIComponent(id)}`, { read });
      this.own.update((n) => (n && n.id === id ? { ...n, read } : n));
      this.inbox.setRead(id, read);
      this.counter.set(r.unread);
    } catch (e) {
      if (id === this.id()) this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
