import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import {
  Action,
  ApiClient,
  ErrorAlert,
  Events,
  List,
  PagedList,
  Pager,
  Section,
  Segmented,
  Session,
  Split,
  Time,
  type Notification,
  type NotificationPage,
} from '@katalog/shared';
import { NotificationsService } from '../../../shell/notifications';

type Filter = 'unread' | null;

/**
 * `/<me>/inbox[/<id>][?state=unread]` (notifications design.md Decisions 9 and 9b): the list card (3/12) beside the
 * selected notification's card (9/12) (child route `:id`, `InboxDetail`); below 48rem only one of them shows.
 * Paged with kt-pager, its compact form in the narrow card (numbered-paging design.md Decision 9).
 */
@Component({
  selector: 'kt-account-inbox-page',
  imports: [RouterLink, RouterLinkActive, RouterOutlet, Action, ErrorAlert, List, Pager, Section, Segmented, Split, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-split [narrow]="selected() ? 'end' : 'start'" startWidth="25%">
      <kt-section start heading="Inbox" icon="inbox">
        <button actions ktAction type="button" [busy]="marking()" [disabled]="!items()?.length || !count()" (click)="markAll()">Mark all read</button>
        <kt-error-alert [error]="markError()" />
        <kt-list label="Notifications" [state]="list.state()" [error]="list.error()" [busy]="list.busy()" [count]="items()?.length ?? null" (retry)="list.reload()">
          <kt-segmented band label="Show" [options]="options" [value]="filter()" (valueChange)="go($event ?? null)" />
          <span empty>
            {{ filter() ? 'No unread notifications.' : 'No notifications yet.' }}
            <a [routerLink]="['/', handle(), 'settings', 'notifications']">Notification settings</a>
          </span>
          @for (n of items(); track n.id) {
            <li [class.unread]="!n.read">
              <a [routerLink]="['/', handle(), 'inbox', n.id]" queryParamsHandling="preserve" [state]="{ keepFocus: true }" routerLinkActive="selected" ariaCurrentWhenActive="page">
                <span class="dot" aria-hidden="true"></span>
                <span class="title">@if (!n.read) { <span class="visually-hidden">Unread: </span> }{{ n.title }}</span>
                <kt-time [value]="n.createdAt" />
                <span class="text">{{ n.text }}</span>
              </a>
            </li>
          }
          <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length"
                    [busy]="list.busy()" (pageChange)="list.goTo($event)" />
        </kt-list>
      </kt-section>
      <kt-section end heading="Message" icon="inbox"><router-outlet /></kt-section>
    </kt-split>
  `,
  styles: `
    :host { display: contents; }
    /* Two cards of equal height (the split stretches its slots); a long list scrolls inside its card. */
    kt-section { flex: 1; }
    kt-list { max-height: 40rem; overflow-y: auto; }
    li a {
      display: grid; grid-template-columns: 0.5rem minmax(0, 1fr) auto; column-gap: var(--space-2); align-items: baseline;
      padding: var(--space-2) var(--space-3); color: inherit; text-decoration: none;
    }
    li a:hover { background: var(--color-surface-hover); }
    li a.selected { background: var(--color-primary-selected); }
    li a:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    .dot { width: 0.5rem; height: 0.5rem; border-radius: 50%; align-self: center; }
    .unread .dot { background: var(--color-primary); }
    .title { overflow-wrap: anywhere; }
    .unread .title { font-weight: 600; }
    kt-time { color: var(--color-text-muted); font-size: var(--font-size-s); white-space: nowrap; }
    .text {
      grid-column: 2 / -1; overflow: hidden; color: var(--color-text-muted); font-size: var(--font-size-s);
      text-overflow: ellipsis; white-space: nowrap;
    }
  `,
})
export class ProfileInbox {
  /** Query param `state`; anything but unread means all. */
  readonly state = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();

  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly session = inject(Session);
  protected readonly handle = computed(() => this.session.me()?.handle ?? '');
  private readonly counter = inject(NotificationsService);
  protected readonly count = this.counter.unread;
  protected readonly options: { label: string; value: Filter }[] = [
    { label: 'All', value: null },
    { label: 'Unread', value: 'unread' },
  ];

  protected readonly filter = computed<Filter>(() => (this.state() === 'unread' ? 'unread' : null));
  protected readonly list = new PagedList<Notification>({
    id: 'inbox',
    page: this.page,
    size: this.size,
    watch: () => this.filter(),
    fetch: async (offset, limit) => {
      const r = await this.api.get<NotificationPage>('/api/v1/me/notifications', { ...(this.filter() ? { state: 'unread' } : {}), offset, limit });
      this.counter.set(r.unread);
      return { rows: r.items, total: r.total ?? r.items.length };
    },
    // The route this list is on, with or without a selected notification; `state` stays.
    url: () => ({ commands: [this.router.url.split(/[?#]/)[0]], queryParams: this.filter() ? { state: 'unread' } : {} }),
  });
  /** The page's notifications once loaded; InboxDetail reads it. */
  readonly items = computed(() => (this.list.state() === 'ready' ? this.list.rows() : null));
  protected readonly marking = signal(false);
  protected readonly markError = signal<unknown>(null);
  /** The id of the notification the child route shows; set by InboxDetail. */
  readonly selected = signal<string | null>(null);

  constructor() {
    inject(Events).on(['notification.created', 'notification.read'], () => true, () => this.list.refresh());
  }

  /** Marks every notification up to the newest one shown read; one that arrived since stays unread (Decision 6). */
  protected async markAll(): Promise<void> {
    const until = this.items()?.[0]?.createdAt;
    if (!until) return;
    this.marking.set(true);
    this.markError.set(null);
    try {
      const r = await this.api.patch<{ unread: number }>('/api/v1/me/notifications', { read: true, until });
      this.list.rows.update((l) => l.map((n) => (Date.parse(n.createdAt) <= Date.parse(until) ? { ...n, read: true } : n)));
      this.counter.set(r.unread);
    } catch (e) {
      this.markError.set(e);
    } finally {
      this.marking.set(false);
    }
  }

  /** A read state the detail changed. */
  setRead(id: string, read: boolean): void {
    this.list.rows.update((l) => l.map((n) => (n.id === id ? { ...n, read } : n)));
  }

  protected go(state: Filter): void {
    void this.router.navigate([], { queryParams: { state, page: null }, queryParamsHandling: 'merge' });
  }
}

/** `/<me>/inbox` without a selection: the detail column's placeholder (hidden on narrow screens). */
@Component({
  selector: 'kt-inbox-none',
  template: `<p class="muted">Select a notification.</p>`,
  styles: `p { margin: var(--space-3) 0; }`,
})
export class InboxNone {}
