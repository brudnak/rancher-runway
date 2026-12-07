import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
window.HTMLElement.prototype.scrollIntoView ??= () => {};
Object.assign(globalThis, {window, document: window.document, Document: window.Document, ShadowRoot: window.ShadowRoot, SVGElement: window.SVGElement, Element: window.Element});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  let source;
  if (url.endsWith('/IssuePackageExecution.vue') || url.endsWith('/IssuePackageSharing.vue') || url.endsWith('/LocalLabConfirm.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'sharing', inlineTemplate: true}).content;
  } else if (url.endsWith('.vue')) {
    source = 'export default {render: () => null}';
  } else if (url.endsWith('/store.js')) {
    source = 'export const apiFetch = (...args) => globalThis.fetch(...args); export function setActivePanelTab() {}';
  } else if (url.endsWith('/cluster-workspace-store.mjs')) {
    source = 'export const testWorkspaceIntent = {};';
  } else {
    return next(url, context);
  }
  return {format: 'module', source, shortCircuit: true};
}});
const {default: Sharing} = await import('./IssuePackageSharing.vue');
const {default: Execution} = await import('./IssuePackageExecution.vue');
hook.deregister();
const {createApp, h, nextTick, ref} = await import('vue');

test('excluding private notes on the bundle tab preserves edits and blocks copying until regeneration succeeds', async t => {
  const copied = [];
  window.runtime = {ClipboardSetText: text => copied.push(text)};
  let failReport = false;
  globalThis.fetch = async (path, options) => {
    assert.equal(path, '/api/issue-packages');
    const {action, includeNotes} = JSON.parse(options.body);
    assert.equal(action, 'report');
    if (failReport) return new Response('Report unavailable', {status: 500});
    return Response.json({markdown: includeNotes ? 'Private package notes' : 'Public report'});
  };

  const host = document.createElement('div');
  const app = createApp(Sharing, {pkg: {id: 'pkg-1', sessions: []}});
  app.mount(host);
  t.after(() => app.unmount());

  const settle = () => new Promise(resolve => setImmediate(resolve));
  const button = text => [...host.querySelectorAll('button')].find(el => el.textContent.trim() === text);
  async function setIncludeNotes(checked) {
    const input = host.querySelector('input[type=checkbox]');
    input.checked = checked;
    input.dispatchEvent(new window.Event('change'));
    await settle();
  }
  await settle();
  await setIncludeNotes(true);
  button('Raw Markdown').click();
  await settle();
  const editor = host.querySelector('textarea');
  assert.equal(editor.value, 'Private package notes');
  editor.value += ' with edits';
  editor.dispatchEvent(new window.Event('input'));
  await settle();
  button('Portable bundle').click();
  await settle();
  await setIncludeNotes(false);
  button('GitHub report').click();
  await settle();

  assert.equal(host.querySelector('textarea').value, 'Private package notes with edits');
  assert.match(host.textContent, /Regenerate it before copying/);
  assert.equal(button('Copy Markdown').disabled, true);
  button('Copy Markdown').dispatchEvent(new window.Event('click'));
  await settle();
  assert.deepEqual(copied, []);

  failReport = true;
  button('Regenerate report').click();
  await settle();
  assert.equal(host.querySelector('textarea').value, 'Private package notes with edits');
  assert.equal(button('Copy Markdown').disabled, true);

  failReport = false;
  button('Regenerate report').click();
  await settle();
  assert.equal(host.querySelector('textarea').value, 'Public report');
  assert.equal(button('Copy Markdown').disabled, false);
  button('Copy Markdown').click();
  await settle();
  assert.deepEqual(copied, ['Public report']);
});

test('package import explains how to open a ZIP before reading it or applying the individual package size limit', async t => {
  const host = document.createElement('div');
  const app = createApp(Sharing);
  app.mount(host);
  t.after(() => app.unmount());
  const input = host.querySelector('input[type=file]');
  let reads = 0;
  for (const size of [22, 64 * 1024 * 1024 + 1]) {
    input.files = [{name: 'Library.runway-issue-packages.ZIP', size, text: () => { reads++; return ''; }}];
    input.dispatchEvent(new window.Event('change'));
    await new Promise(resolve => setImmediate(resolve));
    assert.match(host.textContent, /Extract the ZIP, then choose one \.runway-issue-package\.json file from inside it\./);
    assert.equal(reads, 0);
  }
});

test('archive browsing identifies packages and cancels stale reads across repository changes', async t => {
  const calls = [];
  globalThis.fetch = (_path, options) => new Promise(resolve => {
    calls.push({body: JSON.parse(options.body), signal: options.signal, reply: value => resolve(Response.json(value))});
  });
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp(Sharing, {initialMode: 'archive'});
  app.mount(host);
  t.after(() => { app.unmount(); host.remove(); });
  const settle = () => new Promise(resolve => setImmediate(resolve));
  const find = label => [...host.querySelectorAll('button')].find(el => el.textContent.trim() === label);
  const repo = host.querySelector('input[placeholder="your-account/runway-issue-packages"]');
  async function setRepo(value) {
    repo.value = value;
    repo.dispatchEvent(new window.Event('input'));
    await settle();
  }
  async function browse() {
    find('Browse saved packages').click();
    await settle();
    return calls.at(-1);
  }
  const named = {id: 'a'.repeat(24), sha: '1'.repeat(40), name: 'Project membership', issue: 'rancher/rancher#95', path: 'packages/a.json', bytes: 8192};
  const legacy = {id: 'b'.repeat(24), sha: '2'.repeat(40), path: 'packages/b.json', bytes: 2000};
  await setRepo('fixture/a');
  const staleList = await browse();
  assert.equal(repo.disabled, false);
  await setRepo('fixture/b');
  assert.equal(staleList.signal.aborted, true);
  await setRepo('fixture/a');
  const list = await browse();
  staleList.reply({items: [{...named, name: 'Old response'}]});
  await settle();
  assert.doesNotMatch(host.textContent, /Old response/);
  assert.ok(find('Loading saved packages…')?.disabled);
  list.reply({items: [named, legacy]});
  await settle();
  assert.match(host.textContent, /Project membership/);
  assert.match(host.textContent, /rancher\/rancher#95/);
  assert.match(host.textContent, /Review this backup to see its package title and issue/);

  const reviewButton = key => host.querySelector(`button[aria-label="Review import of ${key}"]`);
  assert.ok(reviewButton(named.name));
  reviewButton(legacy.id).click();
  await settle();
  const staleLoad = calls.at(-1);
  assert.deepEqual(staleLoad.body, {action: 'archive-load', repository: 'fixture/a', sourceId: legacy.id, remoteSha: legacy.sha});
  await setRepo('fixture/b');
  assert.equal(staleLoad.signal.aborted, true);
  await setRepo('fixture/a');
  const freshList = await browse();
  freshList.reply({items: [legacy]});
  await settle();
  reviewButton(legacy.id).click();
  await settle();
  const freshLoad = calls.at(-1);
  staleLoad.reply({bundle: {}, preview: {title: 'Stale preview'}});
  await settle();
  assert.doesNotMatch(host.textContent, /Stale preview/);
  assert.ok(reviewButton(legacy.id).disabled);
  freshLoad.reply({bundle: {}, preview: {title: 'Verified legacy title', cases: 1}, issue: 'rancher/rancher#81'});
  await settle();
  assert.match(host.querySelector('.ps-import-review').textContent, /Verified legacy title/);
  assert.equal(find('Import package').disabled, true);
  find('Cancel').click();
  await settle();
  assert.equal(host.querySelector('.ps-import-review'), null);
  assert.ok(reviewButton('Verified legacy title'));
  assert.match(host.querySelector('.ps-remote-list').textContent, /rancher\/rancher#81/);
  assert.equal(calls.some(call => call.body.action === 'import'), false);
});

test('copying a reproduction case follows the selected saved case and offers a manual fallback', async t => {
  const session = {
    id: 'session', status: 'completed', purpose: 'reproduction',
    cases: ['first', 'second', 'unused'].map(id => ({id, title: id, steps: []})),
    results: [{caseId: 'first', outcome: 'failed'}, {caseId: 'second', outcome: 'passed'}, {caseId: 'unused', outcome: 'not-run'}],
  };
  const caseId = ref('first');
  const requests = [], copied = [];
  const loadCaseReport = id => new Promise(resolve => requests.push({id, resolve}));
  const host = document.createElement('div');
  const app = createApp({render: () => h(Execution, {session, caseId: caseId.value, loadCaseReport})});
  app.mount(host);
  t.after(() => app.unmount());
  const button = () => host.querySelector('.px-case-copy button');
  const finish = () => new Promise(resolve => setImmediate(resolve));
  window.runtime = {ClipboardSetText: markdown => { copied.push(markdown); return true; }};
  button().click();
  assert.equal(requests[0].id, 'first');
  caseId.value = 'second';
  await nextTick();
  requests[0].resolve({markdown: 'stale response'});
  await finish();
  assert.deepEqual(copied, []);
  button().click();
  assert.equal(requests[1].id, 'second');
  requests[1].resolve({markdown: 'Selected case'});
  await finish();
  assert.deepEqual(copied, ['Selected case']);
  assert.match(host.querySelector('[role=status]').textContent, /copied/);

  window.runtime.ClipboardSetText = () => false;
  button().click();
  requests[2].resolve({markdown: 'Manual copy for second'});
  await finish();
  assert.equal(host.querySelector('.px-case-copy textarea').value, 'Manual copy for second');
  caseId.value = 'unused';
  await nextTick();
  assert.equal(button(), null);
  caseId.value = 'first';
  await nextTick();
  assert.equal(host.querySelector('.px-case-copy textarea'), null);
});
