/**
 * Line splitting for code blocks (code-blocks design.md Decision 4). The result feeds one
 * `.kt-code-line` per entry; numbers are a CSS counter, so lines carry no `\n`.
 */

/** Plain code: drop one trailing newline, then split. */
export function splitPlain(text: string): string[] {
  return text.replace(/\n$/, '').split('\n');
}

// ponytail: only highlight.js's own output is ever given here: `<span class="…">`, `</span>` and
// escaped text. Anything else (a stray `<`) is not matched and is dropped, never re-emitted as markup.
const TOKEN = /<span class="[^"<>]*">|<\/span>|[^<]+/g;

/**
 * Highlighted HTML: split at each `\n`, closing the spans open there and reopening them on the next
 * line, so every line is balanced markup on its own. One trailing empty line is dropped.
 */
export function splitHighlighted(html: string): string[] {
  const lines: string[] = [];
  const open: string[] = [];
  let line = '';
  for (const [tok] of html.matchAll(TOKEN)) {
    if (tok === '</span>') {
      open.pop();
      line += tok;
    } else if (tok.startsWith('<span')) {
      open.push(tok);
      line += tok;
    } else {
      const parts = tok.split('\n');
      line += parts[0];
      for (const part of parts.slice(1)) {
        lines.push(line + '</span>'.repeat(open.length));
        line = open.join('') + part;
      }
    }
  }
  lines.push(line);
  if (lines.length > 1 && lines.at(-1)!.replace(/<[^>]*>/g, '') === '') lines.pop();
  return lines;
}
