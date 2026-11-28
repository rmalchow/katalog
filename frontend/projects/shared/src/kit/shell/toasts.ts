import { ChangeDetectionStrategy, Component, Injectable, inject, signal } from '@angular/core';
import { RouterLink, type UrlTree } from '@angular/router';
import { Icon } from '../icon';
import type { IconName } from '../icons';

export type ToastTone = 'success' | 'info' | 'error';

/** A link in a toast, e.g. `{label: 'Answer', link: ['/q', id]}`; a router link, never navigation by itself. */
export interface ToastAction {
  label: string;
  /** A UrlTree carries a query (`/katas?q=…`), which a string link would encode into the path. */
  link: string | readonly unknown[] | UrlTree;
}

export interface ToastOptions {
  action?: ToastAction;
}

export interface Toast {
  tone: ToastTone;
  message: string;
  action?: ToastAction;
}

const DURATION: Record<ToastTone, number> = { success: 4000, info: 6000, error: 10000 };
/** A toast with an action stays longer, so there is time to reach its link. */
const ACTION_DURATION = 15000;

/**
 * Short confirmations of writes: `inject(Toasts).success('Saved')`. One at a time, the rest queued;
 * hover or focus on the toast holds it. Shown by the shell's <kt-toast-region>. An optional action
 * (`toasts.info('…', {action: {label: 'Answer', link: ['/q', id]}})`) adds a router link and keeps
 * the toast 15 s.
 */
@Injectable({ providedIn: 'root' })
export class Toasts {
  readonly current = signal<Toast | null>(null);
  private readonly queue: Toast[] = [];
  private timer: ReturnType<typeof setTimeout> | undefined;
  private held = false;

  success(message: string, options?: ToastOptions): void { this.push({ tone: 'success', message, ...options }); }
  info(message: string, options?: ToastOptions): void { this.push({ tone: 'info', message, ...options }); }
  error(message: string, options?: ToastOptions): void { this.push({ tone: 'error', message, ...options }); }

  /** Removes the current toast and shows the next queued one. */
  dismiss(): void {
    clearTimeout(this.timer);
    const next = this.queue.shift() ?? null;
    this.current.set(next);
    if (next && !this.held) this.start(next);
  }

  hold(): void {
    this.held = true;
    clearTimeout(this.timer);
  }

  /** Ends a hold; the toast then gets its full time again. */
  release(): void {
    this.held = false;
    const t = this.current();
    if (t) this.start(t);
  }

  private push(toast: Toast): void {
    this.queue.push(toast);
    if (!this.current()) this.dismiss();
  }

  private start(toast: Toast): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.dismiss(), toast.action ? ACTION_DURATION : DURATION[toast.tone]);
  }
}

const ICON: Record<ToastTone, IconName> = { success: 'ok', info: 'info', error: 'alert' };

/** Where toasts appear (bottom right); a polite live region that never takes focus. */
@Component({
  selector: 'kt-toast-region',
  imports: [Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="region" aria-live="polite">
      @if (toasts.current(); as t) {
        <div class="toast" [class]="t.tone" (mouseenter)="toasts.hold()" (mouseleave)="toasts.release()"
             (focusin)="toasts.hold()" (focusout)="toasts.release()">
          <kt-icon class="tone" [name]="icon[t.tone]" />
          <span class="message">{{ t.message }}</span>
          @if (t.action; as a) { <a class="action" [routerLink]="a.link" (click)="toasts.dismiss()">{{ a.label }}</a> }
          <button type="button" aria-label="Dismiss" (click)="toasts.dismiss()"><kt-icon name="close" /></button>
        </div>
      }
    </div>
  `,
  styles: `
    .region {
      position: fixed;
      right: var(--space-4);
      bottom: var(--space-4);
      z-index: 1100;
      max-width: min(28rem, 100vw - 2rem);
    }
    .toast {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-2) var(--space-2) var(--space-2) var(--space-3);
      background: var(--color-surface);
      color: var(--color-text);
      border: 1px solid var(--color-border);
      border-left: 4px solid var(--tone);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-2);
    }
    .success { --tone: var(--tone-ok); }
    .info { --tone: var(--tone-info); }
    .error { --tone: var(--tone-bad); }
    .tone { color: var(--tone); }
    .message { flex: 1; }
    .action {
      display: inline-flex;
      align-items: center;
      min-height: var(--control-height);
      padding: 0 var(--space-2);
      font-weight: 600;
      color: var(--color-link);
      border-radius: var(--radius-s);
    }
    .action:hover { background: var(--color-surface-hover); }
    button { width: var(--control-height); padding: 0; background: transparent; border-color: transparent; }
    button:hover { background: var(--color-surface-hover); }
  `,
})
export class ToastRegion {
  protected readonly toasts = inject(Toasts);
  protected readonly icon = ICON;
}
