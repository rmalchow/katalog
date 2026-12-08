import { getCollection } from 'astro:content';

export type SectionKey = 'learn' | 'write' | 'about';

export interface Section {
  key: SectionKey;
  title: string;
  nav: string;
  blurb: string;
}

export const sections: Section[] = [
  {
    key: 'learn',
    title: 'Learning with Katalog',
    nav: 'Learning',
    blurb: 'Taking katas with your AI coding agent: how it works, getting started with the CLI, and the browser workbench.',
  },
  {
    key: 'write',
    title: 'Writing katas',
    nav: 'Writing katas',
    blurb: 'Contributing a lesson to the shared library: the manifest, objectives and checks, versions and publishing.',
  },
  {
    key: 'about',
    title: 'About Katalog',
    nav: 'About',
    blurb: 'The project, privacy and security, and answers to common questions.',
  },
];

export const section = (key: string): Section => {
  const s = sections.find((x) => x.key === key);
  if (!s) throw new Error(`unknown section ${key}`);
  return s;
};

/** Every link is written out under /docs/: dev runs with Astro's base at / (astro.config.mjs). */
export const href = (key: SectionKey, slug?: string) => `/docs/${key}/${slug ? slug + '/' : ''}`;

// A section's pages by order, ties by title.
export async function pagesOf(key: SectionKey) {
  const pages = await getCollection(key);
  return pages.sort((a, b) => a.data.order - b.data.order || a.data.title.localeCompare(b.data.title));
}
