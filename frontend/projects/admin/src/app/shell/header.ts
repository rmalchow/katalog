import { Component, computed, effect, inject, untracked } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { InstanceInfo, Session, Theme, type ThemeChoice } from '@katalog/shared';
import { PendingCount } from './pending-count';

@Component({
  selector: 'kt-header',
  imports: [RouterLink, RouterLinkActive],
  templateUrl: './header.html',
  styleUrl: './header.scss',
})
export class Header {
  protected readonly session = inject(Session);
  protected readonly theme = inject(Theme);
  protected readonly pending = inject(PendingCount);
  private readonly info = inject(InstanceInfo);

  protected readonly name = computed(() => this.info.instance()?.name ?? 'Katalog');
  protected readonly publicUrl = computed(() => this.info.instance()?.urls?.public ?? null);
  protected readonly isAdmin = computed(() => this.session.me()?.role === 'admin');

  constructor() {
    // Only admins: the forbidden page must not call an admin endpoint.
    effect(() => {
      if (this.isAdmin()) untracked(() => this.pending.refresh());
    });
  }

  protected setTheme(value: string): void {
    this.theme.set(value as ThemeChoice);
  }
}
