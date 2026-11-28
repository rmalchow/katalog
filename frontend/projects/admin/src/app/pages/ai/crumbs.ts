import { Injectable, signal } from '@angular/core';
import type { Crumb } from '@katalog/shared';

/**
 * The AI area's breadcrumb, shown in the area's kt-page crumbs row. Provided by `AiArea`; a detail page under it
 * sets its trail ("AI / Submissions / …") and clears it when it is left. The tab pages leave it empty.
 */
@Injectable()
export class AiCrumbs {
  readonly crumbs = signal<readonly Crumb[]>([]);
}
