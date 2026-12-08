// The theme the learner chose in the app (System, Light or Dark; frontend/projects/shared/src/theme.ts
// stores it under katalog.theme on this same origin). Without a choice, or without storage, the
// docs follow the system. A file of its own: the CSP allows no inline script (docs-site design.md
// Decision 5).
try {
  var t = localStorage.getItem('katalog.theme');
  if (t === 'light' || t === 'dark') document.documentElement.setAttribute('data-theme', t);
} catch (e) {
  // storage unavailable: the system preference applies
}
