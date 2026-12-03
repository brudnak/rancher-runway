import { testRepoURL } from './test-lab.mjs';

export function normalizeRepositoryInput(value) {
  const slug = value.trim().replace(/^https:\/\/github\.com\//i, '').replace(/\/$/, '').replace(/\.git$/, '');
  if (!testRepoURL(slug) || /\/\.{1,2}$/.test(slug)) return '';
  return slug;
}
