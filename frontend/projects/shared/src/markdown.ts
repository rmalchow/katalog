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

export function renderMarkdown(md: string): string {
  return marked.parse(md) as string;
}
