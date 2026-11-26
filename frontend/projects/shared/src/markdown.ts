import { Marked, Renderer, type Tokens } from 'marked';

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
  /**
   * The level the document's shallowest heading becomes; the others keep their distance to it (capped
   * at 6). Content under a page's h2 section uses 3, whether its Markdown starts at `#` or `##`.
   */
  headingLevel?: number;
  /** A leading heading whose text equals this (trimmed, case-insensitive) is dropped: the page shows it already. */
  dropTitle?: string | null;
}

export function renderMarkdown(md: string, opts: MarkdownOptions = {}): string {
  const tokens = marked.lexer(md);
  const norm = (s: string) => s.trim().toLowerCase();
  const first = tokens.findIndex((t) => t.type !== 'space');
  const lead = tokens[first];
  if (opts.dropTitle && lead?.type === 'heading' && norm(lead.text) === norm(opts.dropTitle)) tokens.splice(first, 1);
  if (opts.headingLevel) {
    const headings: Tokens.Heading[] = [];
    marked.walkTokens(tokens, (t) => void (t.type === 'heading' && headings.push(t as Tokens.Heading)));
    const shift = opts.headingLevel - Math.min(...headings.map((h) => h.depth));
    for (const h of headings) h.depth = Math.max(1, Math.min(6, h.depth + shift));
  }
  return marked.parser(tokens);
}
