import { Component, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';
import { Page, Subnav, type SubnavLink } from '@katalog/shared';
import { AiCrumbs } from './crumbs';

/**
 * `/ai`: the AI area (kata-checks design.md Decision 20), tabs under the heading as on the www kata page.
 * Usage at `/ai/usage` sits between Overview and Submissions (ai-usage-limits design.md Decision 12).
 * A detail page fills the crumbs row ("AI / Submissions / …") through `AiCrumbs`; the tabs stay, the detail's tab
 * marked current.
 */
@Component({
  selector: 'kt-ai-area',
  imports: [Page, RouterOutlet, Subnav],
  providers: [AiCrumbs],
  template: `
    <kt-page heading="AI" lede="The language model this instance uses for platform reviews and kata checks." [crumbs]="crumbs()">
      <kt-subnav tabs label="AI" [links]="tabs" />
      <div class="content"><router-outlet /></div>
    </kt-page>
  `,
  styles: `
    .content { display: flex; flex-direction: column; gap: var(--section-gap); min-width: 0; }
    router-outlet { display: none; }
  `,
})
export class AiArea {
  protected readonly crumbs = inject(AiCrumbs).crumbs;
  protected readonly tabs: SubnavLink[] = [
    { label: 'Overview', link: '/ai', exact: true },
    { label: 'Usage', link: '/ai/usage' },
    { label: 'Submissions', link: '/ai/submissions' },
    { label: 'Settings', link: '/ai/settings' },
  ];
}
