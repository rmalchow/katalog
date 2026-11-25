import { Injectable, signal } from '@angular/core';

export type ThemeChoice = 'system' | 'light' | 'dark';

const KEY = 'katalog.theme';
const ORDER: readonly ThemeChoice[] = ['system', 'light', 'dark'];
const LABELS: Record<ThemeChoice, string> = { system: 'System', light: 'Light', dark: 'Dark' };

/** Light/dark/system choice. Storage access is best effort: without it the choice lasts until reload. */
@Injectable({ providedIn: 'root' })
export class Theme {
  readonly choice = signal<ThemeChoice>(read());

  constructor() {
    apply(this.choice());
  }

  set(choice: ThemeChoice): void {
    this.choice.set(choice);
    apply(choice);
    try {
      if (choice === 'system') localStorage.removeItem(KEY);
      else localStorage.setItem(KEY, choice);
    } catch {
      // storage unavailable
    }
  }

  /** The choice after `choice` in the cycle System → Light → Dark → System. */
  following(choice: ThemeChoice = this.choice()): ThemeChoice {
    return ORDER[(ORDER.indexOf(choice) + 1) % ORDER.length];
  }

  /** Switches to the next choice in the cycle. */
  next(): void {
    this.set(this.following());
  }

  label(choice: ThemeChoice = this.choice()): string {
    return LABELS[choice];
  }
}

function read(): ThemeChoice {
  try {
    const v = localStorage.getItem(KEY);
    return v === 'light' || v === 'dark' ? v : 'system';
  } catch {
    return 'system';
  }
}

function apply(choice: ThemeChoice): void {
  const el = document.documentElement;
  if (choice === 'system') el.removeAttribute('data-theme');
  else el.setAttribute('data-theme', choice);
}
