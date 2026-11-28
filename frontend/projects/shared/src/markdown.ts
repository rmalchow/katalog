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

const escapeHtml = (s: string) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');

// Platform review text (platform-reviews design.md Decision 18): written by a model that may have been
// talked into it, so nothing in it may load or link anywhere. Images become their alt text (an image URL
// can carry data out the moment it renders), links their text and target as text (no followable link on a
// trusted-looking card), raw HTML is shown literally, headings shrink to a strong paragraph and code blocks
// stay plain. Inline code and emphasis are kept: the reason this is Markdown at all.
const reviewMarked = new Marked({
  gfm: true,
  async: false,
  renderer: {
    html(token) {
      const text = escapeHtml(token.text);
      return token.block ? `<p>${text}</p>\n` : text;
    },
    image(token) {
      const alt = token.tokens?.length ? this.parser.parseInline(token.tokens, this.parser.textRenderer) : token.text;
      return escapeHtml(alt);
    },
    link(token) {
      const label = this.parser.parseInline(token.tokens);
      const plain = this.parser.parseInline(token.tokens, this.parser.textRenderer);
      return plain === token.href || token.href === `mailto:${plain}` ? label : `${label} (${escapeHtml(token.href)})`;
    },
    heading(token) {
      return `<p><strong>${this.parser.parseInline(token.tokens)}</strong></p>\n`;
    },
    code(token) {
      return `<pre><code>${escapeHtml(token.text)}</code></pre>\n`;
    },
  },
});

/**
 * Platform review text (summary, comments, reasoning, hints, notes) as restricted Markdown: no images, no
 * raw HTML, no followable links (see above). Bound only through [innerHTML], like renderMarkdown.
 */
export function renderReviewMarkdown(md: string): string {
  return reviewMarked.parse(md ?? '') as string;
}
