import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';
import test from 'node:test';
import { setImmediate } from 'node:timers/promises';
import { parseHTML } from 'linkedom';
import { workspaceTools } from './home-workspace.mjs';

const { window } = parseHTML('<html><body></body></html>');
Object.assign(globalThis, { window, document: window.document, Document: window.Document, Element: window.Element,
  SVGElement: window.SVGElement, CustomEvent: window.CustomEvent, localStorage: { getItem: () => null, setItem() {} } });
window.location = new URL('http://runway.test/');
window.matchMedia = () => ({ matches: false });
window.setInterval = () => 0;
window.scrollTo = () => {};
globalThis.fetch = async () => Response.json({});
let focused;
Object.defineProperty(window.HTMLElement.prototype, Symbol.toStringTag, { value: 'HTMLElement' });
window.HTMLElement.prototype.focus = function () { focused = this; };
Object.defineProperty(document, 'activeElement', { get: () => focused });

const { compileScript, parse } = await import('@vue/compiler-sfc');
const hook = registerHooks({ load(url, context, next) {
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default { render: () => null }';
  if (url.endsWith('/ControlPanelTabs.vue')) {
    const { descriptor } = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, { id: 'navigation', inlineTemplate: true }).content;
  }
  return { format: 'module', source, shortCircuit: true };
} });
const { default: Navigation } = await import('./ControlPanelTabs.vue');
const { activeTab, state } = await import('./store.js');
const { selectedClusterWorkspaceId } = await import('./cluster-workspace-store.mjs');
const { createApp, nextTick } = await import('vue');
hook.deregister();

function mount(t, choose) {
  if (choose) window.go = { main: { WorkspacePicker: { Choose: choose } } };
  activeTab.value = 'my-work';
  state.value = { testLab: { running: true } };
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp(Navigation);
  app.mount(host);
  t.after(() => { if (host.isConnected) app.unmount(); host.remove(); delete window.go; focused = null; });
  return { host, app, trigger: host.querySelector('[aria-label="Find a workspace"]') };
}

function shortcut(modifier) {
  const event = new window.Event('keydown', { bubbles: true, cancelable: true });
  Object.assign(event, { key: 'j', [modifier]: true });
  document.dispatchEvent(event);
  return event;
}

test('Jump to offers the current catalog and activity, then uses normal cluster navigation', async t => {
  const requests = [];
  const { promise, resolve } = Promise.withResolvers();
  const { host, trigger } = mount(t, request => { requests.push(request); return promise; });
  selectedClusterWorkspaceId.value = 'previous-cluster';
  trigger.click();
  trigger.click();
  shortcut('metaKey');
  await nextTick();
  assert.equal(requests.length, 1);
  assert.equal(requests[0].current, 'my-work');
  const entries = requests[0].workspaces;
  assert.deepEqual(entries.map(item => item.id).sort(), workspaceTools.map(tool => tool.id).sort());
  assert.ok(entries.every(item => Object.values(item).every(value => typeof value === 'string')));
  assert.match(entries.find(item => item.id === 'tests').status, /running/i);
  assert.match(entries.find(item => item.id === 'cache').keywords, /sqlite/i);
  assert.equal(host.querySelector('#workspace-picker'), null);
  resolve('clusters');
  await setImmediate();
  assert.equal(activeTab.value, 'clusters');
  assert.equal(selectedClusterWorkspaceId.value, '');
  assert.equal(trigger.getAttribute('aria-expanded'), 'false');
});

test('keyboard selection respects visible dialogs and cancellation returns focus', async t => {
  const answers = ['', 'steve'];
  const { host } = mount(t, async () => answers.shift());
  const opener = host.querySelector('[data-primary-workspace="my-work"]');
  opener.focus();
  const dialog = document.createElement('dialog');
  dialog.setAttribute('open', '');
  dialog.getClientRects = () => [{}];
  host.appendChild(dialog);
  assert.equal(shortcut('metaKey').defaultPrevented, false);
  dialog.remove();
  assert.ok(shortcut('metaKey').defaultPrevented);
  await setImmediate();
  assert.equal(activeTab.value, 'my-work');
  assert.equal(focused, opener);
  assert.equal(host.querySelector('#workspace-picker'), null);
  shortcut('ctrlKey');
  await setImmediate();
  assert.equal(activeTab.value, 'steve');
});

test('the web switcher works without native bindings, after a failed presentation, or with an unknown id', async t => {
  for (const [name, choose] of Object.entries({
    browser: undefined, failure: () => Promise.reject(new Error('no window')), unknown: async () => 'unknown-workspace',
  })) {
    await t.test(name, async t => {
      const { host, trigger } = mount(t, choose);
      trigger.click();
      await setImmediate();
      const picker = host.querySelector('#workspace-picker');
      assert.ok(picker);
      assert.equal(focused, picker.querySelector('input'));
      assert.equal(activeTab.value, 'my-work');
      trigger.click();
      await nextTick();
      assert.equal(host.querySelector('#workspace-picker'), null);
    });
  }
});

test('a result arriving after the navigation unmounts leaves the workspace alone', async t => {
  const { promise, resolve } = Promise.withResolvers();
  const { host, app, trigger } = mount(t, () => promise);
  trigger.click();
  app.unmount();
  host.remove();
  resolve('steve');
  await setImmediate();
  assert.equal(activeTab.value, 'my-work');
});
