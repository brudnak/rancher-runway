import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {setImmediate} from 'node:timers/promises';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {
  window, document: window.document, Element: window.Element, SVGElement: window.SVGElement,
  Document: window.Document, CustomEvent: window.CustomEvent, localStorage: {getItem: () => null},
});
window.location = new URL('http://runway.test/');
window.setInterval = () => 0;
globalThis.fetch = async () => Response.json({});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default {render: () => null}';
  if (url.endsWith('/HomePanel.vue') || url.endsWith('/HomeActiveSessions.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'home', inlineTemplate: true}).content;
  }
  return {format: 'module', source, shortCircuit: true};
}});
const {default: Home} = await import('./HomePanel.vue');
const {issuePackageIntent, issuePackageSummaries} = await import('./issue-packages-store.mjs');
const {activeTab} = await import('./store.js');
const {clearMyWorkState, refreshMyWork, pullMyWork} = await import('./my-work-store.mjs');
const {createApp, nextTick} = await import('vue');
hook.deregister();

const snapshot = {
  config: {repo: 'rancher/rancher'}, generatedAt: '2026-12-01', milestone: {number: 1, title: 'Test milestone'},
};
const session = (id, name, startedAt, purpose = 'validation', status = 'active') => ({
  id, name, startedAt, purpose, status,
});
const packages = [
  {id: 'old', title: 'Ingress regression', updatedAt: '2026-11-01', sessions: [
    session('original', 'Original behavior', '2026-11-01', 'reproduction'),
    session('candidate', 'First candidate', '2026-11-02'),
    session('done', 'Finished attempt', '2026-12-01', 'exploration', 'completed'),
  ]},
  ...['A','B','C','D'].map((id, index) => ({
    id, title: 'Recent ' + id, updatedAt: '2026-12-0' + (index+1),
    sessions: [session('candidate', id + ' attempt', '2026-12-0' + (index+1), 'exploration')],
  })),
];

test('Home resumes exact active sessions across all packages while GitHub is unavailable', async t => {
  let finishGitHub;
  const github = new Promise(resolve => {finishGitHub = resolve;});
  let packageReads = 0;
  globalThis.fetch = async path => {
    if (path === '/api/my-work') return Response.json({snapshot});
    if (path === '/api/my-work/refresh') return github;
    assert.equal(path, '/api/issue-packages');
    packageReads++;
    return Response.json({packages});
  };
  activeTab.value = 'home';
  const host = document.createElement('div');
  const app = createApp(Home);
  app.mount(host);
  t.after(async () => {
    finishGitHub(new Response('Offline', {status: 503}));
    app.unmount();
    await clearMyWorkState();
  });
  const overlappingRefresh = refreshMyWork();
  await setImmediate();
  const labels = () => [...host.querySelectorAll('.session-link')].map(button => button.getAttribute('aria-label'));
  assert.deepEqual(labels(), ['D','C','B'].map(id => `Resume Exploration: ${id} attempt in Recent ${id}`));
  assert.equal(packageReads, 1);
  assert.deepEqual([...host.querySelectorAll('.qh-package-list strong')].map(el => el.textContent),
    ['Recent D','Recent C','Recent B','Recent A']);
  const toggle = host.querySelector('.session-toggle');
  assert.equal(toggle.textContent, 'Show all 6 active sessions');
  toggle.click();
  await nextTick();
  assert.equal(toggle.getAttribute('aria-expanded'), 'true');
  assert.deepEqual(labels().slice(-2), [
    'Resume Validation: First candidate in Ingress regression',
    'Resume Reproduction: Original behavior in Ingress regression',
  ]);
  assert.doesNotMatch(host.textContent, /Finished attempt/);

  finishGitHub(new Response('Offline', {status: 503}));
  await overlappingRefresh;
  await nextTick();
  assert.match(host.textContent, /Could not refresh My Work issues.*Offline/);
  assert.equal(labels().length, 6);
  for (const [name, id] of [['First candidate','candidate'], ['Original behavior','original']]) {
    host.querySelector(`button[aria-label*="${name}"]`).click();
    await nextTick();
    assert.equal(activeTab.value, 'packages');
    assert.deepEqual(issuePackageIntent.value, {packageId: 'old', sessionId: id});
  }
  toggle.click();
  await nextTick();
  assert.equal(labels().length, 3);
  assert.equal(toggle.getAttribute('aria-expanded'), 'false');
  host.querySelector('.qh-package-list button').click();
  assert.deepEqual(issuePackageIntent.value, {packageId: 'D', sessionId: ''});
});

test('Home distinguishes local package read failures and recovers on return', async t => {
  let available = false;
  globalThis.fetch = async path => {
    if (path === '/api/my-work') return Response.json({snapshot: null});
    assert.equal(path, '/api/issue-packages');
    return available ? Response.json({packages: []}) : new Response('Disk busy', {status: 500});
  };
  activeTab.value = 'home';
  issuePackageSummaries.value = packages;
  const host = document.createElement('div');
  const app = createApp(Home);
  app.mount(host);
  t.after(async () => {app.unmount(); await clearMyWorkState();});
  await setImmediate();
  assert.match(host.textContent, /Could not load local issue packages. Disk busy/);
  assert.doesNotMatch(host.textContent, /Could not refresh My Work issues/);
  assert.ok(host.querySelector('.session-link'));
  available = true;
  activeTab.value = 'packages';
  await nextTick();
  activeTab.value = 'home';
  await setImmediate();
  assert.doesNotMatch(host.textContent, /Disk busy|Active QA sessions/);
  assert.match(host.textContent, /Start with your milestone/);
});

test('cold Home offers a local retry and only shows milestone onboarding for a verified empty library', async t => {
  let finishLocal;
  let issueReads = 0, packageReads = 0;
  globalThis.fetch = async path => {
    if (path === '/api/my-work') {
      issueReads++;
      return Response.json({snapshot: null});
    }
    assert.equal(path, '/api/issue-packages');
    packageReads++;
    return new Promise(resolve => {finishLocal = resolve;});
  };
  activeTab.value = 'home';
  issuePackageSummaries.value = [];
  const host = document.createElement('div');
  const app = createApp(Home);
  app.mount(host);
  t.after(async () => {app.unmount(); await clearMyWorkState();});
  await nextTick();
  assert.match(host.textContent, /Loading local issue packages/);
  assert.doesNotMatch(host.textContent, /Start with your milestone/);
  finishLocal(new Response('Disk busy', {status: 500}));
  await setImmediate();
  assert.match(host.textContent, /Could not load local issue packages. Disk busy/);
  assert.doesNotMatch(host.textContent, /Start with your milestone/);
  const retry = [...host.querySelectorAll('button')].find(button => button.textContent === 'Retry local packages');
  retry.click();
  await nextTick();
  assert.equal(retry.disabled, true);
  assert.match(host.textContent, /Loading local issue packages/);
  assert.doesNotMatch(host.textContent, /Start with your milestone/);
  finishLocal(Response.json({packages: []}));
  await setImmediate();
  assert.match(host.textContent, /Start with your milestone/);
  assert.doesNotMatch(host.textContent, /Retry local packages|Disk busy/);
  assert.equal(issueReads, 1);
  assert.equal(packageReads, 2);
});

test('a milestone pull reads newly created packages after an overlapping local Home read', async t => {
  let finishOriginal;
  const original = new Promise(resolve => {finishOriginal = resolve;});
  let reads = 0;
  globalThis.fetch = async (path, options) => {
    if (path === '/api/my-work') return Response.json({snapshot: options.method === 'POST' ? snapshot : null});
    if (path === '/api/issue-readiness/daily') return Response.json({});
    assert.equal(path, '/api/issue-packages');
    return ++reads === 1 ? original : Response.json({packages});
  };
  t.after(clearMyWorkState);
  const refresh = refreshMyWork();
  const pull = pullMyWork(snapshot.config);
  await setImmediate();
  assert.equal(reads, 1);
  finishOriginal(Response.json({packages: []}));
  await Promise.all([refresh, pull]);
  assert.equal(reads, 2);
  assert.deepEqual(issuePackageSummaries.value.map(pkg => pkg.id), packages.map(pkg => pkg.id));
});
