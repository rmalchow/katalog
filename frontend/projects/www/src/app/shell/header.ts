import { Component, computed, inject } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { InstanceInfo, Session, Theme, type ThemeChoice } from '@katalog/shared';

@Component({
  selector: 'kt-header',
  imports: [RouterLink, RouterLinkActive],
  templateUrl: './header.html',
  styleUrl: './header.scss',
})
export class Header {
  protected readonly session = inject(Session);
  protected readonly theme = inject(Theme);
  private readonly info = inject(InstanceInfo);

  protected readonly name = computed(() => this.info.instance()?.name ?? 'Katalog');
  protected readonly signupOpen = computed(() => !!(this.info.instance()?.passwordAuth && this.info.instance()?.selfSignup));

  protected setTheme(value: string): void {
    this.theme.set(value as ThemeChoice);
  }
}
