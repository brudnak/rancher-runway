import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document: window.document, Element: window.Element, SVGElement: window.SVGElement});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  let source;
  if (url.endsWith('/DailyReadinessPanel.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'daily', inlineTemplate: true}).content;
  } else if (url.endsWith('.vue')) {
    source = 'export default {render: () => null}';
  } else if (url.endsWith('/store.js')) {
    source = `import {ref} from 'vue'; export const activeTab = ref('my-work'); export function setActivePanelTab() {}
      export const apiFetch = (...args) => globalThis.fetch(...args);`;
  } else if (url.endsWith('/my-work-store.mjs')) {
    source = "import {ref} from 'vue'; export const myWorkSnapshot = ref(null); export function pullMyWork() {}";
  } else if (url.endsWith('/issue-packages-store.mjs')) {
    source = 'export const openIssuePackage = id => globalThis.openedPackages.push(id);';
  } else return next(url, context);
  return {format: 'module', source, shortCircuit: true};
}});
const {default: Panel} = await import('./DailyReadinessPanel.vue');
const {dailyReadiness} = await import('./daily-readiness-store.mjs');
const {createApp, nextTick} = await import('vue');
hook.deregister();

const digest = value => 'sha256:' + value.repeat(64);
const first = {label: 'Community', reference: 'rancher/rancher:head', serverDigest: digest('a'),
  agentReference: 'rancher/rancher-agent:head', agentDigest: digest('b')};
const second = {...first, agentDigest: digest('c')};
function issue(number, builds, fields = {}) {
  return {number, issueUrl: `https://github.com/rancher/rancher/issues/${number}`, title: `Issue ${number}`,
    packageId: `package-${number}`, verdict: 'ready', builds, ...fields};
}
function report(id, entries) {
  return {id, entries, config: {repo: 'rancher/rancher', scope: 'all'}, startedAt: '2026-12-01T18:00:00Z',
    milestone: 'Test milestone', status: 'interrupted', total: entries.length};
}
function mount(t, savedReport) {
  let requests = 0;
  globalThis.fetch = async () => { requests++; throw new Error('Unexpected network request'); };
  globalThis.openedPackages = [];
  dailyReadiness.value = {report: savedReport};
  const host = document.createElement('div');
  const app = createApp(Panel);
  app.mount(host);
  t.after(() => {app.unmount(); assert.equal(requests, 0);});
  return host;
}
const cards = host => [...host.querySelectorAll('.daily-builds article')];
const rows = host => [...host.querySelectorAll('.daily-list li')];
const numbers = host => rows(host).map(row => Number(row.querySelector('a').href.split('/').at(-1)));
const button = (host, label) => [...host.querySelectorAll('button')].find(el => el.textContent.trim() === label);
async function click(element) { element.click(); await nextTick(); }

test('each saved image pair opens its own eligible issues and supports the existing workflow and package actions', async t => {
  const entries = [
    issue(1, [first, first, second], {workflow: {greenLight: true}}), issue(2, [first]), issue(3, [second]),
    issue(4, [first], {closed: true}), issue(5, [first], {qaNone: true}),
    issue(6, [first], {verdict: 'pending'}), issue(7, [{...first, agentDigest: ''}]),
  ];
  const host = mount(t, report('scan-a', entries));
  const [a, b, incomplete] = cards(host);
  const heading = host.querySelector('.daily-list-heading h3');
  const focusedHeadings = [];
  heading.focus = () => focusedHeadings.push(heading.textContent);
  assert.equal(incomplete.querySelector('button'), null);
  assert.match(incomplete.textContent, /Exact image pair unavailable/);
  assert.notEqual(a.querySelector('button').getAttribute('aria-label'), b.querySelector('button').getAttribute('aria-label'));
  await click(button(a, 'Show 2 issues'));
  assert.equal(focusedHeadings.at(-1), 'Issue observations for rancher/rancher:head');
  assert.deepEqual(numbers(host), [1, 2]);
  assert.match(rows(host)[0].textContent, /Green light to test/);
  assert.match(rows(host)[1].textContent, /Build available · confirm workflow/);
  await click(button(rows(host)[1], 'Open issue package ↗'));
  assert.deepEqual(globalThis.openedPackages, ['package-2']);
  const select = host.querySelector('select');
  select.querySelector('[value=green]').selected = true;
  select.dispatchEvent(new window.Event('change'));
  await nextTick();
  assert.deepEqual(numbers(host), [1]);
  await click(button(b, 'Show 2 issues'));
  assert.deepEqual(numbers(host), [1, 3]);
  assert.equal(a.querySelector('button').getAttribute('aria-pressed'), 'false');
  assert.equal(b.querySelector('button').getAttribute('aria-pressed'), 'true');
  await click(button(host, 'Show all observations'));
  assert.equal(focusedHeadings.at(-1), 'Issue observations');
  assert.deepEqual(numbers(host), [1, 2, 3, 4, 5, 6, 7]);
});

test('changing builds resets pagination and restarting a report clears its selected build', async t => {
  const entries = Array.from({length: 22}, (_, i) => issue(i + 1, [first]));
  entries.push(issue(23, [second]));
  const host = mount(t, report('scan-a', entries));
  await click(button(cards(host)[0], 'Show 22 issues'));
  assert.equal(rows(host).length, 20);
  await click(button(host, 'Show more (2 remaining)'));
  assert.equal(rows(host).length, 22);
  await click(button(cards(host)[1], 'Show 1 issue'));
  assert.deepEqual(numbers(host), [23]);
  await click(button(cards(host)[0], 'Show 22 issues'));
  assert.equal(rows(host).length, 20);
  dailyReadiness.value = {report: report('scan-b', [issue(30, [first]), issue(31, [])])};
  await nextTick();
  assert.deepEqual(numbers(host), [30, 31]);
  assert.equal(button(host, 'Show all observations'), undefined);
});
