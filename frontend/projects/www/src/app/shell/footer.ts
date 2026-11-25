import { Component, computed, inject } from '@angular/core';
import { InstanceInfo } from '@katalog/shared';

@Component({
  selector: 'kt-footer',
  template: `
    @if (legal(); as legal) {
      <footer class="cluster">
        @if (legal.imprint) { <a [href]="legal.imprint">Imprint</a> }
        @if (legal.privacy) { <a [href]="legal.privacy">Privacy</a> }
      </footer>
    }
  `,
  styles: `footer { padding: var(--kt-space-4); border-top: 1px solid var(--kt-border); font-size: 0.875rem; }`,
})
export class Footer {
  private readonly info = inject(InstanceInfo);
  protected readonly legal = computed(() => {
    const l = this.info.instance()?.legal;
    return l && (l.imprint || l.privacy) ? l : null;
  });
}
