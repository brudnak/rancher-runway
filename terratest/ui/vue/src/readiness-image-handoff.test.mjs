import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {
  window, document: window.document, Element: window.Element, SVGElement: window.SVGElement, CustomEvent: window.CustomEvent,
});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const components = ['/IssueReadinessDialog.vue', '/IssueReadinessReport.vue', '/ImageLookupPanel.vue'];
const hook = registerHooks({load(url, context, next) {
  let source;
  if (components.some(component => url.endsWith(component))) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'handoff', inlineTemplate: true}).content;
  } else if (url.endsWith('.vue')) {
    source = 'export default {render: () => null}';
  } else if (url.endsWith('/store.js')) {
    source = `import {ref} from 'vue'; export const activeTab = ref('my-work');
      export const setActivePanelTab = tab => {activeTab.value = tab;};
      export const apiFetch = (...args) => globalThis.fetch(...args);`;
  } else if (url.endsWith('/my-work-store.mjs')) {
    source = 'export function refreshMyWork() {}';
  } else return next(url, context);
  return {format: 'module', source, shortCircuit: true};
}});
const {default: Dialog} = await import('./IssueReadinessDialog.vue');
const {default: ImageLookup} = await import('./ImageLookupPanel.vue');
const {activeTab} = await import('./store.js');
const {readinessDialogOpen, readinessResult} = await import('./issue-readiness-store.mjs');
hook.deregister();
const {createApp, h, nextTick} = await import('vue');
const digest = letter => 'sha256:' + letter.repeat(64);
const reference = 'registry.example:5000/rancher/rancher';
const server = {found: true, reference: reference + ':head', platformDigest: digest('a'), digest: digest('b')};
const agent = {found: true, reference: reference + '-agent:head@' + digest('c'), platformDigest: digest('d'), platform: 'linux/arm64/v8'};

test('readiness opens the observed server or agent platform manifest in Image Lookup', async t => {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({render: () => h('main', [h(Dialog), h(ImageLookup)])});
  app.mount(host);
  const dialog = document.querySelector('dialog');
  dialog.showModal = () => {dialog.open = true;};
  dialog.close = () => {dialog.open = false;};
  t.after(() => {app.unmount(); host.remove();});
  const requests = [];
  globalThis.fetch = async (url, {body}) => {
    requests.push({url, tab: activeTab.value, modalOpen: dialog.open, ...JSON.parse(body)});
    return {json: async () => ({digest: digest('a')})};
  };

  const show = async (platform, builds) => {
    activeTab.value = 'my-work';
    readinessResult.value = {report: {
      checkedAt: '2026-12-01T12:00:00Z', issue: {}, platform, warnings: [], prs: [], builds,
    }};
    readinessDialogOpen.value = true;
    await nextTick();
    assert.equal(dialog.open, true);
  };
  const observe = roles => ({tag: 'head', matches: [], ...roles});
  const inspectButtons = () => [...dialog.querySelectorAll('details button')];
  const builds = [
    observe({server, agent}),
    observe({server: {...server, platformDigest: ''}, agent: {...agent, error: 'unavailable'}}),
    observe({server: {...server, found: false}, agent: {...agent, platformDigest: 'invalid'}}),
  ];
  for (const [role, pinned, platform] of [
    ['server', reference + '@' + digest('a'), 'linux/amd64'],
    ['agent', reference + '-agent@' + digest('d'), 'linux/arm64/v8'],
  ]) {
    await show('linux/amd64', builds);
    assert.deepEqual(inspectButtons().map(button => button.textContent), ['Inspect server image', 'Inspect agent image']);
    inspectButtons().find(button => button.textContent === 'Inspect ' + role + ' image').click();
    await new Promise(resolve => setImmediate(resolve));
    assert.deepEqual(requests.at(-1), {
      url: '/api/images/inspect', tab: 'images', modalOpen: false, reference: pinned, platform, includeBuildYaml: true,
    });
    assert.ok(host.querySelector('aside[aria-label="Image details"]'));
  }
  await show('', [observe({server})]);
  assert.deepEqual(inspectButtons(), []);
  assert.equal(requests.length, 2);
});
