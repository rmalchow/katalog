import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import {
  ATTEMPT_STATUS, Action, Avatar, Badge, Card, Confirm, CopyCommand, DangerOp, DangerZone, Dialog, Field,
  FilterBar, ICON_NAMES, Icon, Identifier, List, Menu, MenuItem, Page, Progress, Props, Row, SearchInput,
  Section, State, Combobox, ConnectionHint, type ComboOption, Status, Subnav, Time, Toasts, Toggle, Tooltip, USER_STATUS, More, Notice, Segmented,
  Prose, TECH, TECH_TOKEN_READER, TechColours, TechIcon, TechPill, contrastRatio, type ThemeMode,
} from '@katalog/shared';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { renderMarkdown } from '@katalog/shared/markdown';

const CODE_TOKENS = ['keyword', 'string', 'number', 'comment', 'title', 'type', 'attr', 'meta', 'regexp', 'variable', 'addition', 'deletion'];

const SEMANTIC = [
  'bg', 'surface', 'surface-hover', 'surface-sunken', 'band-bg', 'border', 'border-strong', 'text', 'text-muted',
  'text-inverse', 'on-solid', 'link', 'primary', 'primary-hover', 'primary-selected', 'primary-subtle', 'danger',
  'danger-hover', 'danger-subtle', 'skeleton', 'tooltip-bg', 'tooltip-text', 'topbar-bg', 'nav-bg', 'nav-text',
  'nav-muted', 'nav-active-bg', ...CODE_TOKENS.map((t) => `code-${t}`),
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

const F = '```';
const fence = (lang: string, body: string) => `${F}${lang}\n${body}\n${F}\n\n`;
const LONG_URL = 'https://example.com/api/v1/search?' + Array.from({ length: 20 }, (_, i) => `param${i}=value-${i}-abcdef`).join('&');
const BIG = ['package main', '', ...Array.from({ length: 198 }, (_, i) => `fmt.Println("line ${i + 1}")`)].join('\n');
const GO = `// Run starts n workers and returns when jobs is drained.
func Run(ctx context.Context, n int, jobs <-chan Job) error

func greet(name string) string {
\t// a comment
\treturn "hello, " + name + "!" // 42
}`;

const CODE_MARKDOWN = '## Code block samples\n\n'
  + fence('go', GO)
  + fence('java', '@Service\npublic class Greeter {\n    @Override\n    public String greet(String name) { return "hello " + name; }\n}')
  + fence('yaml', 'apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: api\nspec:\n  replicas: 2\n  template:\n    spec:\n      containers:\n        - name: api\n          image: harbor.rand0m.me/public/katalog-api:latest')
  + fence('brainfuck', '++[>+<-]>.')
  + fence('', 'plain text without a language\nsecond line')
  + fence('diff', '--- a/main.go\n+++ b/main.go\n@@ -1,3 +1,3 @@\n-old line\n+new line\n unchanged')
  + fence('console', '$ go test ./...\nok  \texample.com/pool\t0.012s')
  + 'A single very long line:\n\n' + fence('console', `curl -sS -H 'Accept: application/json' '${LONG_URL}'`)
  + '200 lines:\n\n' + fence('go', BIG);

const SETUP_MARKDOWN = [
  '1. Create the cluster.', '', '   A short paragraph that keeps the reading measure.', '',
  `   ${F}console`, '   $ kind create cluster --name katalog-dev',
  '   # kind: kind load docker-image postgres:17.6-alpine --name katalog-dev && kubectl rollout status statefulset/bestand-db --timeout=120s',
  `   ${F}`, '',
  '2. Check the services.', '',
  '   | Service | Port | Notes |', '   | --- | --- | --- |',
  '   | api | 8080 | the backend, serving every request from the website and the command line client |',
  '   | mcp | 8090 | reaches data only through the api, never the database directly |', '',
  '3. Done.', '',
].join('\n');

const THEMES: ThemeMode[] = ['light', 'dark'];

/** Reads the code tokens and the sunken surface of both themes from hidden scoped probes ("" where there is no CSS, as in jsdom). */
function readCodeTokens() {
  const out = {} as Record<ThemeMode, { bg: string; tokens: Record<string, string> }>;
  for (const mode of THEMES) {
    const probe = document.createElement('div');
    probe.setAttribute('data-theme-scope', mode);
    probe.hidden = true;
    document.body.appendChild(probe);
    const style = getComputedStyle(probe);
    const get = (n: string) => style.getPropertyValue(n).trim();
    out[mode] = { bg: get('--color-surface-sunken'), tokens: Object.fromEntries(CODE_TOKENS.map((t) => [t, get(`--color-code-${t}`)])) };
    probe.remove();
  }
  return out;
}

/** Living style guide (/_kit): every kit component and state with static data; no api calls. */
@Component({
  selector: 'kt-kit-page',
  imports: [
    Action, Avatar, Badge, Card, Confirm, CopyCommand, DangerOp, DangerZone, Dialog, Field, FilterBar, Icon,
    Identifier, List, Menu, More, Notice, Page, Segmented, Progress, Props, Row, SearchInput, Section, State, Status, Subnav, Time,
    Toggle, Tooltip, Combobox, ConnectionHint, ReactiveFormsModule, TechIcon, TechPill, Prose,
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
  protected readonly codeHtml = renderMarkdown(CODE_MARKDOWN);
  protected readonly setupHtml = renderMarkdown(SETUP_MARKDOWN);
  protected readonly goHtml = renderMarkdown(fence('go', GO));
  protected readonly codeRows = (() => {
    const t = readCodeTokens();
    return CODE_TOKENS.map((name) => ({
      name,
      themes: THEMES.map((mode) => {
        const value = t[mode].tokens[name];
        let ratio: number | null = null;
        try { ratio = value && t[mode].bg ? contrastRatio(value, t[mode].bg) : null; } catch { /* unparsable value: show – */ }
        return { mode, value, ratio };
      }),
    }));
  })();
  protected readonly now = new Date().toISOString();
  protected readonly past = new Date(Date.now() - 3 * 3600_000).toISOString();
  protected readonly subnav = [
    { label: 'Tokens', link: '/_kit' },
    { label: 'Buttons', link: '/_kit' },
    { label: 'Technology icons', link: '/_kit' },
    { label: 'Code blocks', link: '/_kit' },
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
  protected readonly filledLang = new FormControl('typescript');
  protected readonly filledTopic = new FormControl('build-configuration');
  protected readonly atMost = (v: string) => `≤ ${v} min`;

  protected readonly tech = TECH;
  protected readonly modes: ThemeMode[] = ['light', 'dark'];
  private readonly techColours = inject(TechColours);
  private readonly readTokens = inject(TECH_TOKEN_READER);
  /** Computed live from the running tokens, not from design.md: chosen colour (null = currentColor) and worst ratio per theme. */
  protected readonly techRows = TECH.map((e) => ({
    e,
    source: e.brand ? `Simple Icons: ${e.brand.title}` : e.art ? `vendored: ${e.art.title}` : `glyph: ${e.glyph}`,
    licence: e.brand
      ? (e.brand.license?.type ?? e.brand.license?.url ?? 'none recorded')
      : e.art
        ? e.art.licenses.map((l) => l.type).join(' + ')
        : 'ISC (lucide)',
    themes: this.modes.map((mode) => {
      const colour = this.techColours.colour(e, mode);
      // The brand hex's worst ratio, also when it lost to currentColor (design.md Decision 2's "text (2.0)").
      const hex = e.brand ? `#${e.brand.hex}` : null;
      const worst = hex ? Math.min(...this.readTokens(mode).map((bg) => contrastRatio(hex, bg))) : null;
      return { mode, colour, worst };
    }),
  }));
}
