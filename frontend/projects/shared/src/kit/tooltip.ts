import { ChangeDetectionStrategy, Component, ComponentRef, Directive, ElementRef, Injector, OnDestroy, effect, inject, input, linkedSignal } from '@angular/core';
import {
  type OverlayRef,
  createCloseScrollStrategy,
  createFlexibleConnectedPositionStrategy,
  createOverlayRef,
} from '@angular/cdk/overlay';
import { ComponentPortal } from '@angular/cdk/portal';

/** The floating panel; aria-hidden because the text is read through aria-describedby, not twice. */
@Component({
  selector: 'kt-tooltip-panel',
  template: '{{ text() }}',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kt-tooltip', 'aria-hidden': 'true' },
})
export class TooltipPanel {
  readonly text = input('');
}

let nextId = 0;
/** The tooltip on screen; showing another one hides it (one at a time). */
let current: Tooltip | null = null;

/**
 * [ktTooltip]="text": a small floating label above the host (below when there is no room), shown
 * after 150 ms of hover and on keyboard focus, hidden on leave, blur, Escape and scroll. When the
 * host's accessible name is not already the same text, the text is also its aria-describedby.
 * As a host directive (no template binding) the host component sets the text with `setText()`.
 */
@Directive({
  selector: '[ktTooltip]',
  host: {
    '(mouseenter)': 'schedule()',
    '(mouseleave)': 'hide()',
    '(focusin)': 'onFocus()',
    '(focusout)': 'hide()',
    '(document:keydown.escape)': 'hide()',
    '(click)': 'hide()',
  },
})
export class Tooltip implements OnDestroy {
  readonly ktTooltip = input<string | null | undefined>('');
  /** The shown text: the input's, until `setText()` replaces it (a new input value wins again). */
  private readonly text = linkedSignal(() => this.ktTooltip()?.trim() ?? '');

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  private readonly id = `kt-tooltip-${nextId++}`;
  private overlay: OverlayRef | null = null;
  private panel: ComponentRef<TooltipPanel> | null = null;
  private description: HTMLElement | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    effect(() => this.describe(this.text()));
  }

  protected schedule(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.show(), 150);
  }

  protected onFocus(): void {
    // Keyboard focus only; a mouse click focusing a button should not pop a tooltip.
    let keyboard = true;
    try {
      keyboard = this.host.matches(':focus-visible') || this.host.querySelector(':focus-visible') !== null;
    } catch {
      // :focus-visible unsupported: treat every focus as keyboard focus
    }
    if (keyboard) this.show();
  }

  show(): void {
    clearTimeout(this.timer);
    const text = this.text();
    if (!text) return;
    if (current && current !== this) current.hide();
    current = this;
    if (!this.overlay) {
      const position = createFlexibleConnectedPositionStrategy(this.injector, this.host)
        .withFlexibleDimensions(false)
        .withViewportMargin(8)
        .withPositions([
          { originX: 'center', originY: 'top', overlayX: 'center', overlayY: 'bottom', offsetY: -6 },
          { originX: 'center', originY: 'bottom', overlayX: 'center', overlayY: 'top', offsetY: 6 },
        ]);
      this.overlay = createOverlayRef(this.injector, {
        positionStrategy: position,
        scrollStrategy: createCloseScrollStrategy(this.injector),
        panelClass: 'kt-tooltip-pane',
      });
    }
    if (!this.overlay.hasAttached()) this.panel = this.overlay.attach(new ComponentPortal(TooltipPanel));
    this.panel!.setInput('text', text);
    this.panel!.changeDetectorRef.detectChanges();
    this.overlay.updatePosition();
  }

  setText(text: string | null | undefined): void {
    this.text.set(text?.trim() ?? '');
  }

  hide(): void {
    clearTimeout(this.timer);
    if (this.overlay?.hasAttached()) this.overlay.detach();
    if (current === this) current = null;
  }

  ngOnDestroy(): void {
    this.hide();
    this.overlay?.dispose();
    this.describe('');
  }

  /** Keeps an sr-only description for the host unless its accessible name already says the same. */
  private describe(text: string): void {
    const name = (this.host.getAttribute('aria-label') ?? this.host.textContent ?? '').trim();
    const wanted = text !== '' && name !== text;
    const ids = (this.host.getAttribute('aria-describedby') ?? '').split(/\s+/).filter((i) => i && i !== this.id);
    if (wanted) {
      if (!this.description) {
        this.description = document.createElement('span');
        this.description.id = this.id;
        this.description.className = 'visually-hidden';
        document.body.appendChild(this.description);
      }
      this.description.textContent = text;
      ids.push(this.id);
    } else {
      this.description?.remove();
      this.description = null;
    }
    if (ids.length) this.host.setAttribute('aria-describedby', ids.join(' '));
    else this.host.removeAttribute('aria-describedby');
  }
}
