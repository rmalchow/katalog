import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** The drawings of kt-illustration, in the order /_kit shows them. */
export const ILLUSTRATION_NAMES = ['desk', 'pick', 'work', 'pass', 'empty', 'read'] as const;
export type IllustrationName = (typeof ILLUSTRATION_NAMES)[number];

/**
 * <kt-illustration name="empty" />: one of the kit's line drawings (line-art-illustrations design.md).
 * Inline SVG that follows the theme: the line is `currentColor` (the host sets it to --la-line), detail
 * --la-soft, fills only from existing tint tokens, at most one accent colour per drawing. Always
 * decorative (aria-hidden): the text beside it carries the meaning. Width 12rem unless the
 * consumer sets one; the height follows the drawing's proportions.
 *
 * Style rule for new drawings: one line weight (2.5 viewBox units, `.ln`), a handle or tick may take
 * the double weight (`.heavy`); fills `.f-*` only; one accent class (`.a-primary` or `.a-ok`) per
 * drawing; secondary lines `.soft`.
 */
@Component({
  selector: 'kt-illustration',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true', '[attr.data-name]': 'name()' },
  template: `
    @switch (name()) {
      @case ('desk') {
        <svg viewBox="0 0 440 244" focusable="false" aria-hidden="true">
          <rect x="70" y="24" width="300" height="190" rx="14" class="ln f-surface" />
          <path d="M104 62l12 9-12 9" class="ln a-primary" /><path d="M128 80h70" class="ln a-primary" />
          <path d="M104 104h150M104 124h110M104 144h170M104 164h90" class="ln soft" />
          <path d="M40 214h360l-18 22H58z" class="ln f-sunken" /><path d="M196 214h48" class="ln" />
          <path d="M330 4h88a12 12 0 0 1 12 12v34a12 12 0 0 1-12 12h-52l-16 14V62h-20a12 12 0 0 1-12-12V16a12 12 0 0 1 12-12z" class="ln f-ember" />
          <circle cx="358" cy="33" r="3.5" class="dot" /><circle cx="374" cy="33" r="3.5" class="dot" /><circle cx="390" cy="33" r="3.5" class="dot" />
          <rect x="6" y="176" width="34" height="34" rx="6" class="ln f-primary" /><path d="M40 184h6a7 7 0 0 1 0 14h-6" class="ln" />
          <path d="M16 166q-6-8 0-16M28 166q-6-8 0-16" class="ln soft" />
          <path d="M30 60v16M22 68h16M412 120l8 8M420 120l-8 8M8 110l6 2" class="ln soft" />
        </svg>
      }
      @case ('pick') {
        <svg viewBox="0 0 200 120" focusable="false" aria-hidden="true">
          <rect x="30" y="22" width="70" height="84" rx="8" class="ln f-advanced" transform="rotate(-8 65 64)" />
          <rect x="104" y="26" width="70" height="84" rx="8" class="ln f-ember" transform="rotate(8 139 68)" />
          <rect x="66" y="14" width="70" height="86" rx="8" class="ln f-surface" />
          <path d="M78 30h34" class="ln heavy a-primary" /><path d="M78 46h46M78 58h38M78 70h42" class="ln soft" />
          <circle cx="132" cy="64" r="18" class="ln f-surface" /><path d="M145 77l16 16" class="ln heavy" />
        </svg>
      }
      @case ('work') {
        <svg viewBox="0 0 200 120" focusable="false" aria-hidden="true">
          <rect x="34" y="24" width="112" height="72" rx="8" class="ln f-surface" />
          <path d="M50 46l9 7-9 7" class="ln a-primary" /><path d="M66 60h24" class="ln a-primary" /><path d="M50 78h64" class="ln soft" />
          <path d="M22 96h136l-8 10H30z" class="ln f-sunken" />
          <path d="M130 6h52a8 8 0 0 1 8 8v22a8 8 0 0 1-8 8h-30l-12 10V44h-10a8 8 0 0 1-8-8V14a8 8 0 0 1 8-8z" class="ln f-ember" />
          <circle cx="146" cy="25" r="2.8" class="dot" /><circle cx="158" cy="25" r="2.8" class="dot" /><circle cx="170" cy="25" r="2.8" class="dot" />
        </svg>
      }
      @case ('pass') {
        <svg viewBox="0 0 200 120" focusable="false" aria-hidden="true">
          <path d="M84 70l-12 40 14-6 8 12 8-34M116 70l12 40-14-6-8 12-8-34" class="ln f-ember" />
          <circle cx="100" cy="52" r="34" class="ln f-ok" /><circle cx="100" cy="52" r="24" class="ln a-ok" stroke-dasharray="3 5" />
          <path d="M88 52l8 8 16-17" class="ln heavy a-ok" />
          <path d="M50 22l6 6M46 44h-8M150 22l-6 6M154 44h8M100 6v-4" class="ln soft" />
        </svg>
      }
      @case ('empty') {
        <svg viewBox="0 0 180 120" focusable="false" aria-hidden="true">
          <path d="M8 116h168" class="ln soft" />
          <rect x="26" y="20" width="96" height="78" rx="10" class="ln f-sunken" stroke-dasharray="6 7" />
          <path d="M44 42h40M44 56h56M44 70h30" class="ln soft" />
          <circle cx="116" cy="74" r="18" class="ln f-surface" /><path d="M129 87l14 14" class="ln heavy" />
          <path d="M150 96h22l-3 20h-16z" class="ln f-primary" />
          <path d="M161 96c0-14-8-20-16-22 0 10 6 18 16 22zM161 96c0-16 8-24 16-26 0 12-6 22-16 26z" class="ln f-ok" />
        </svg>
      }
      @case ('read') {
        <svg viewBox="0 0 200 120" focusable="false" aria-hidden="true">
          <path d="M8 112h184" class="ln soft" />
          <rect x="70" y="10" width="84" height="98" rx="8" class="ln f-surface" />
          <path d="M84 28l9 7-9 7" class="ln a-primary" /><path d="M100 42h20" class="ln a-primary" />
          <path d="M84 58h52M84 70h38M84 82h46M84 94h28" class="ln soft" />
          <circle cx="140" cy="78" r="20" class="ln f-surface" /><path d="M128 78h22M132 86h12" class="ln soft" /><path d="M154 92l18 18" class="ln heavy" />
          <rect x="16" y="40" width="36" height="36" rx="7" class="ln f-primary" />
          <path d="M25 32v8M34 32v8M43 32v8M25 76v8M34 76v8M43 76v8M8 49h8M8 67h8" class="ln soft" />
          <path d="M34 48v20M24 58h20M27 51l14 14M41 51l-14 14" class="ln" />
          <path d="M52 58h18" class="ln soft" stroke-dasharray="3 5" />
        </svg>
      }
    }
  `,
  styles: `
    :host { display: block; width: 12rem; max-width: 100%; color: var(--la-line); line-height: 0; }
    svg { display: block; width: 100%; height: auto; overflow: visible; }
    .ln { fill: none; stroke: currentColor; stroke-width: 2.5; stroke-linecap: round; stroke-linejoin: round; }
    .heavy { stroke-width: 5; }
    .soft { stroke: var(--la-soft); }
    .dot { fill: currentColor; }
    .f-surface { fill: var(--color-surface); }
    .f-sunken { fill: var(--color-surface-sunken); }
    .f-primary { fill: var(--color-primary-subtle); }
    .f-ember { fill: var(--color-ember-subtle); }
    .f-ok { fill: var(--tone-ok-bg); }
    .f-advanced { fill: var(--tone-advanced-bg); }
    .a-primary { stroke: var(--color-primary); }
    .a-ok { stroke: var(--tone-ok); }
  `,
})
export class Illustration {
  readonly name = input.required<IllustrationName>();
}
