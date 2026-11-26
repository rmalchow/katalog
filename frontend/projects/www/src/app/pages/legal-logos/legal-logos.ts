import { ChangeDetectionStrategy, Component } from '@angular/core';
import { List, Page, Row, TECH, TechIcon } from '@katalog/shared';

/** `/legal/logos`, tech-icons design.md Decision 9: credits generated from the registry; no api calls. */
@Component({
  imports: [List, Page, Row, TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="Logo credits">
      <p>
        Technology logos are from <a href="https://simpleicons.org" rel="noopener">Simple Icons</a>; see its
        <a href="https://github.com/simple-icons/simple-icons/blob/develop/DISCLAIMER.md" rel="noopener">disclaimer</a>.
        The marks belong to their respective owners; their use here identifies the technology a kata is about and
        does not imply endorsement.
      </p>
      <kt-list label="Logos">
        @for (b of brands; track b.key) {
          <li ktRow>
            <kt-tech-icon media [value]="b.key" decorative />
            {{ b.brand.title }}
            <span secondary>
              @if (b.brand.license; as l) {
                <a [href]="l.url" rel="noopener">{{ l.type ?? 'Licence' }}</a>
              } @else {
                No licence recorded
              }
              · <a [href]="b.brand.source" rel="noopener">Source</a>
              @if (b.brand.guidelines) { · <a [href]="b.brand.guidelines" rel="noopener">Brand guidelines</a> }
            </span>
          </li>
        }
      </kt-list>
    </kt-page>
  `,
  styles: 'p { margin: 0 0 var(--space-4); }',
})
export class LegalLogosPage {
  protected readonly brands = TECH.flatMap((e) => (e.brand ? [{ key: e.key, brand: e.brand }] : []));
}
