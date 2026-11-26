import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import {
  ATTEMPT_STATUS, Action, Avatar, Badge, Card, Confirm, CopyCommand, DangerOp, DangerZone, Dialog, Field,
  FilterBar, ICON_NAMES, Icon, Identifier, List, Menu, MenuItem, Page, Progress, Props, Row, SearchInput,
  Section, State, Combobox, ConnectionHint, type ComboOption, Status, Subnav, Time, Toasts, Toggle, Tooltip, USER_STATUS, More, Notice, Segmented,
} from '@katalog/shared';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { renderMarkdown } from '@katalog/shared/markdown';

const SEMANTIC = [
  'bg', 'surface', 'surface-hover', 'surface-sunken', 'band-bg', 'border', 'border-strong', 'text', 'text-muted',
  'text-inverse', 'on-solid', 'link', 'primary', 'primary-hover', 'primary-selected', 'primary-subtle', 'danger',
  'danger-hover', 'danger-subtle', 'skeleton', 'tooltip-bg', 'tooltip-text', 'topbar-bg', 'nav-bg', 'nav-text',
  'nav-muted', 'nav-active-bg', 'code-keyword', 'code-string', 'code-number', 'code-comment',
].map((n) => `--color-${n}`).concat(
  ['neutral', 'info', 'ok', 'warn', 'bad'].flatMap((n) => [`--tone-${n}`, `--tone-${n}-bg`]),
);

const MARKDOWN = `## Prose sample

A paragraph with \`inline code\`, a [link](/_kit) and **bold** text.

- first item
- second item

\`\`\`go
if a != b { return a -> b }
\`\`\`
`;

/** Living style guide (/_kit): every kit component and state with static data; no api calls. */
@Component({
  selector: 'kt-kit-page',
  imports: [
    Action, Avatar, Badge, Card, Confirm, CopyCommand, DangerOp, DangerZone, Dialog, Field, FilterBar, Icon,
    Identifier, List, Menu, More, Notice, Page, Segmented, Progress, Props, Row, SearchInput, Section, State, Status, Subnav, Time,
    Toggle, Tooltip, Combobox, ConnectionHint, ReactiveFormsModule,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './kit.html',
  styleUrl: './kit.scss',
})
export class KitPage {
  protected readonly toasts = inject(Toasts);
  protected readonly colors = SEMANTIC;
  protected readonly icons = ICON_NAMES;
  protected readonly attemptStatuses = Object.keys(ATTEMPT_STATUS);
  protected readonly userStatuses = Object.keys(USER_STATUS);
  protected readonly attemptMap = ATTEMPT_STATUS;
  protected readonly userMap = USER_STATUS;
  protected readonly dialogOpen = signal(false);
  protected readonly q = signal('');
  protected readonly notPassed = signal(false);
  protected readonly segments: { value: string | null; label: string }[] = [{ value: null, label: 'All' }, { value: 'open', label: 'Open' }, { value: 'completed', label: 'Completed' }];
  protected readonly segment = signal<string | null>('open');
  protected readonly html = renderMarkdown(MARKDOWN);
  protected readonly now = new Date().toISOString();
  protected readonly past = new Date(Date.now() - 3 * 3600_000).toISOString();
  protected readonly subnav = [
    { label: 'Tokens', link: '/_kit' },
    { label: 'Buttons', link: '/_kit' },
  ];
  protected readonly props = [
    { label: 'Language', value: 'Go' },
    { label: 'Id', value: '3f9c0a1e-77b2', mono: true, copy: true },
    { label: 'Level', value: 'Intermediate' },
  ];
  protected readonly menuItems: MenuItem[] = [
    { label: 'Edit', icon: 'edit', run: () => this.toasts.info('Edit') },
    { label: 'Locked', icon: 'lock', disabledReason: 'You need a role for this' },
    { label: 'Delete', icon: 'delete', tone: 'danger', run: () => this.toasts.error('Deleted') },
  ];
  protected readonly rows = [
    { name: 'go-worker-pool', lang: 'Go', status: 'passed' },
    { name: 'rust-lifetimes', lang: 'Rust', status: 'submitted' },
    { name: 'ts-generics', lang: 'TypeScript', status: 'needs_corrections' },
  ];
  protected readonly err = new Error('Something went wrong');
  protected readonly sizes = ['2xl', 'xl', 'l', 'm', 's', 'xs'];

  protected readonly langs: ComboOption[] = [
    { value: 'go', count: 3 }, { value: 'python', count: 1 }, { value: 'rust', count: 1 }, { value: 'typescript', count: 2 },
  ];
  protected readonly byLang = (t: string) => this.langs.filter((o) => o.value.includes(t.trim().toLowerCase()));
  protected readonly slowLang = (t: string) => new Promise<ComboOption[]>((r) => setTimeout(() => r(this.byLang(t)), 1500));
  protected readonly failLang = () => Promise.reject(new Error('unavailable'));
  protected readonly presets: ComboOption[] = [15, 30, 60, 120].map((n) => ({ value: String(n), label: `≤ ${n} min` }));
  protected readonly byPreset = (t: string) => this.presets.filter((o) => o.value.startsWith(t.trim()));
  protected readonly whole = (t: string) => (/^\d+$/.test(t.trim()) ? String(Number(t)) : null);
  protected readonly filledLang = new FormControl('go');
}
