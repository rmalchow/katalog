/**
 * Whether a keyboard event belongs to something the learner types into: a form field, a contenteditable,
 * an ARIA textbox, or an embedded editor or terminal (Monaco, xterm). Page-wide shortcuts such as `/` for
 * search must leave these alone. Monaco types through an EditContext `div` and xterm through a hidden
 * textarea, so the check walks the event's composed path rather than looking at the target alone.
 */
export function isTypingTarget(e: Event): boolean {
  const path = typeof e.composedPath === 'function' ? e.composedPath() : [e.target];
  for (const n of path) {
    if (!(n instanceof Element)) continue;
    if ((n as HTMLElement).isContentEditable) return true;
    if (n.matches('input, textarea, select, [contenteditable]:not([contenteditable=false]), [role=textbox], [role=combobox], .monaco-editor, .xterm, [data-typing-surface]')) return true;
  }
  return false;
}
