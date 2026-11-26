import { ChangeDetectionStrategy, Component } from '@angular/core';
import { List, Page, Row, TECH, TechIcon } from '@katalog/shared';

interface Credit {
  key: string;
  title: string;
  credit: string;
  licenses: readonly { type?: string; url: string }[];
  source: string;
  guidelines?: string;
}

/** `/legal/logos`, tech-icons design.md Decision 9: credits generated from the registry; no api calls. */
@Component({
  imports: [List, Page, Row, TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="Logo credits">
      <p>
        Technology logos are from <a href="https://simpleicons.org" rel="noopener">Simple Icons</a> (see its
        <a href="https://github.com/simple-icons/simple-icons/blob/develop/DISCLAIMER.md" rel="noopener">disclaimer</a>)
        unless credited otherwise below.
        The marks belong to their respective owners; their use here identifies the technology a kata is about and
        does not imply endorsement.
      </p>
      <kt-list label="Logos">
        @for (b of credits; track b.key) {
          <li ktRow>
            <kt-tech-icon media [value]="b.key" decorative />
            {{ b.title }}
            <span secondary>
              @if (b.credit) { {{ b.credit }} · }
              @for (l of b.licenses; track l.url) {
                <a [href]="l.url" rel="noopener">{{ l.type ?? 'Licence' }}</a> ·
              } @empty {
                No licence recorded ·
              }
              <a [href]="b.source" rel="noopener">Source</a>
              @if (b.guidelines) { · <a [href]="b.guidelines" rel="noopener">Brand guidelines</a> }
            </span>
          </li>
        }
      </kt-list>
    </kt-page>
  `,
  styles: 'p { margin: 0 0 var(--space-4); }',
})
export class LegalLogosPage {
  protected readonly credits: Credit[] = TECH.flatMap((e): Credit[] => {
    if (e.art) return [{ key: e.key, title: e.art.title, credit: e.art.credit, licenses: e.art.licenses, source: e.art.source }];
    if (!e.brand) return [];
    const b = e.brand;
    return [{ key: e.key, title: b.title, credit: '', licenses: b.license ? [b.license] : [], source: b.source, guidelines: b.guidelines }];
  });
}
