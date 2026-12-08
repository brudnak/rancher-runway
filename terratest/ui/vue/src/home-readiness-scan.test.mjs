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
// Linkedom supplies the native select getter only. Vue also writes select.value.
const selectValue = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, 'value');
Object.defineProperty(window.HTMLSelectElement.prototype, 'value', {...selectValue, set(value) {
  const match = [...this.options].find(option => option.value === value);
  if (match) match.selected = true;
}});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default {render: () => null}';
  if (url.endsWith('/HomePanel.vue') || url.endsWith('/ReleaseTrackers.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'home-readiness', inlineTemplate: true}).content;
  }
  return {format: 'module', source, shortCircuit: true};
}});
const {default: Home} = await import('./HomePanel.vue');
const {refreshDailyReadiness} = await import('./daily-readiness-store.mjs');
const {createApp, nextTick} = await import('vue');
hook.deregister();

function issue(number, overrides = {}) {
  return {
    number, title: 'Release issue ' + number, html_url: 'https://github.com/rancher/rancher/issues/' + number,
    state: 'open', labels: [], updated_at: '2026-12-05T12:00:00Z', ...overrides,
  };
}
const issues = Array.from({length: 7}, (_, i) => issue(i + 1));
const tracker = {
  id: 'december', name: 'December release', month: '2026-12',
  milestones: [issues.slice(0, 2), issues.slice(2, 4), [issues[4]], [issues[5]],
    [issues[6], issue(8, {state: 'closed'}), issue(9, {labels: [{name: 'QA/None'}]})]].map((group, i) => {
    const milestone = {number: i + 1, title: 'Release line ' + (i + 1)};
    const config = {repo: 'rancher/rancher', scope: 'all', milestone: milestone.number};
    return {config, snapshot: {config, milestone, issues: group, generatedAt: '2026-12-07T12:00:00Z'}};
  }),
  issues: [{repo: 'rancher/rancher', number: 1, snapshot: issues[0]}],
};
const findButton = (el, label) => [...el.querySelectorAll('button')].find(b => label.test(b.textContent));

test('Home scans the tracker shown in the card with no saved My Work milestone', async t => {
  const requests = [];
  const pending = Promise.withResolvers();
  const followUp = {id: 'followup', name: 'Follow-up release', milestones: [],
    issues: [{repo: 'rancher/rancher', number: 6, snapshot: issues[5]}]};
  const empty = {id: 'future', name: 'Future release', milestones: [], issues: []};
  let report = null;
  globalThis.fetch = async (path, options) => {
    if (options.method === 'POST') {
      requests.push({path, body: JSON.parse(options.body)});
      return pending.promise;
    }
    switch (path) {
      case '/api/release-trackers': return Response.json({revision: 'one', trackers: [tracker, followUp, empty]});
      case '/api/my-work': return Response.json({snapshot: null});
      case '/api/issue-packages': return Response.json({packages: []});
      case '/api/issue-readiness/daily': return Response.json({report});
      default: throw Error('Unexpected request to ' + path);
    }
  };
  const host = document.createElement('div');
  const app = createApp(Home);
  app.mount(host);
  t.after(() => app.unmount());
  await setImmediate();
  const card = host.querySelector('[aria-label="Readiness briefing"]');
  assert.ok(card);
  assert.match(card.textContent, /Release issue [1-7]/);
  assert.doesNotMatch(card.textContent, /Release issue [89]|Choose a milestone in My Work/);
  assert.match(card.textContent, /7\s*Open issues/);
  assert.match(card.textContent, /7\s*Need a test plan/);
  assert.match(card.textContent, /Not scanned yet/);
  assert.match(host.querySelector('.qh-aside').textContent, /December release/);
  assert.doesNotMatch(host.textContent, /Set up My Work|Start with your milestone|Choose a milestone/);
  const scan = findButton(card, /Scan now/);
  assert.equal(scan.disabled, false);
  scan.click();
  scan.click();
  await nextTick();
  assert.equal(scan.disabled, true);
  assert.deepEqual(requests.map(({path, body}) => [path, body.action, body.trackerId]),
    [['/api/issue-readiness/daily', 'scan', tracker.id]]);

  report = {id: 'scan-1', trackerId: tracker.id, milestone: tracker.name, config: {}, status: 'running',
    startedAt: '2026-12-08T12:00:00Z', checked: 2, total: 7, entries: []};
  pending.resolve(Response.json({report}));
  await setImmediate();
  assert.match(card.textContent, /2 of 7/);
  assert.equal(findButton(card, /Scanning/).disabled, true);

  report = {...report, status: 'completed', checked: 7, entries: issues.map(({number, title, html_url}) => ({
    number, title, issueUrl: html_url, verdict: number === 6 ? 'ready' : 'unknown',
    workflow: {greenLight: number === 6},
  }))};
  await refreshDailyReadiness();
  await nextTick();
  assert.match(card.textContent, /Release issue 6/);
  assert.match(card.textContent, /1\s*Confirmed ready for QA/);
  assert.equal(findButton(card, /Scan now/).disabled, false);

  const scope = card.querySelector('select[aria-label="Readiness scope"]');
  async function selectScope(id) {
    scope.value = id;
    scope.dispatchEvent(new window.Event('change'));
    await nextTick();
  }
  await selectScope(followUp.id);
  assert.match(card.textContent, /Release issue 6/);
  assert.match(card.textContent, /Not scanned yet/);
  assert.doesNotMatch(card.textContent, /Confirmed ready for QA/);
  await selectScope(empty.id);
  assert.match(card.textContent, /No open issues need QA/);
  assert.ok(!findButton(card, /Scan now/), 'An empty tracker has no issues to scan');
  await selectScope(tracker.id);
  assert.match(card.textContent, /1\s*Confirmed ready for QA/);

  report.entries = report.entries.map(entry => ({...entry, verdict: 'unknown', workflow: {}}));
  await refreshDailyReadiness();
  await nextTick();
  assert.match(card.textContent, /Release issue [1-7]/);
  assert.match(card.textContent, /0\s*Confirmed ready for QA/);
  assert.match(card.textContent, /More evidence needed/);
  assert.equal(findButton(card, /Scan now/).disabled, false);
});
