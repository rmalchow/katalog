import { Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, CopyCommand, ErrorAlert, Icon, List, Prose, Row, Section, Session, State, Status, Time } from '@katalog/shared';
import { KataPage } from './kata';

/** `/katas/:owner/:name`: the Overview tab. The state lives on the parent; the names alias it. */
@Component({
  selector: 'kt-kata-overview',
  imports: [RouterLink, Action, CopyCommand, ErrorAlert, Icon, List, Prose, Row, Section, State, Status, Time],
  templateUrl: './overview.html',
  styles: `
    :host { display: contents; }
    .wrap { white-space: normal; }
    .check { display: flex; align-items: baseline; gap: var(--space-1); }
    p { margin: 0; }
    .summary { font-size: var(--font-size-l); }
    .prereqs { margin: 0; padding-left: var(--space-5); overflow-wrap: anywhere; }
  `,
})
export class KataOverviewPage {
  private readonly page = inject(KataPage);
  protected readonly session = inject(Session);
  protected readonly kata = this.page.kata;
  protected readonly clone = this.page.clone;
  protected readonly signedIn = this.page.signedIn;
  protected readonly mine = this.page.mine;
  protected readonly ATTEMPT_STATUS = this.page.ATTEMPT_STATUS;
  protected readonly content = this.page.content;
  protected readonly contentError = this.page.contentError;
  protected readonly learnerHtml = this.page.learnerHtml;
  protected readonly readme = this.page.readme;
  protected readonly readmeMissing = this.page.readmeMissing;
  protected readonly readmeError = this.page.readmeError;
  protected readonly readmeHtml = this.page.readmeHtml;
  protected readonly instructionsDiffer = this.page.instructionsDiffer;
  protected readonly teacherHtml = this.page.teacherHtml;
  protected readonly returnTo = this.page.returnTo;
  protected readonly objectives = this.page.objectives;
  protected readonly prerequisites = this.page.prerequisites;
  protected readonly persona = this.page.persona;
  protected readonly meta = this.page.meta;
  protected readonly humanise = (slug: string) => this.page.humanise(slug);

  constructor() {
    this.page.tab.set('overview');
  }
}
