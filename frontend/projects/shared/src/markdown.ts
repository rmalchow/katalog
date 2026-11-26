import { Marked, Renderer } from 'marked';

// Output must only be bound through [innerHTML] (Angular sanitises it) and never through
// bypassSecurityTrustHtml: marked passes raw HTML through, the sanitiser is the safety net.
const marked = new Marked({
  gfm: true,
  async: false,
  renderer: {
    link(token) {
      // Default renderer escapes href/title (or returns bare text for an invalid href).
      const html = Renderer.prototype.link.call(this, token);
      return html.startsWith('<a ') ? `<a target="_blank" rel="noopener noreferrer" ${html.slice(3)}` : html;
    },
  },
});

export interface MarkdownOptions {
  /** Added to every heading level (capped at 6): content placed under a page's h1 and h2 sections uses 2. */
  headingOffset?: number;
  /** A leading heading whose text equals this (trimmed, case-insensitive) is dropped: the page shows it already. */
  dropTitle?: string | null;
}

export function renderMarkdown(md: string, opts: MarkdownOptions = {}): string {
  const tokens = marked.lexer(md);
  const norm = (s: string) => s.trim().toLowerCase();
  const first = tokens.findIndex((t) => t.type !== 'space');
  const lead = tokens[first];
  if (opts.dropTitle && lead?.type === 'heading' && norm(lead.text) === norm(opts.dropTitle)) tokens.splice(first, 1);
  const offset = opts.headingOffset ?? 0;
  if (offset) marked.walkTokens(tokens, (t) => {
    if (t.type === 'heading') t.depth = Math.min(6, t.depth + offset);
  });
  return marked.parser(tokens);
}
