// The shared surface of the www and admin apps, imported as '@katalog/shared'
// (path mapping in frontend/tsconfig.json). Compiled with each app, not built
// as a library.
export * from './api';
export * from './instance';
export * from './messages';
export * from './models';
export * from './return-to';
export * from './session';
export * from './events';
export * from './unsaved-input';
// markdown.ts is imported as '@katalog/shared/markdown', not from here: the marked library has
// module-level side effects, so re-exporting it here would put it in every app's initial bundle.
export * from './theme';
export * from './statuses';
export * from './ui/copy-command';
export * from './ui/error-alert';
export * from './kit';
export * from './paging';
export * from './code';
