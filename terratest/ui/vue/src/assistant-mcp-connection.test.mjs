import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {setImmediate} from 'node:timers/promises';
import {parseHTML} from 'linkedom';
import {compileScript, parse} from '@vue/compiler-sfc';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document:window.document, Element:window.Element, SVGElement:window.SVGElement});
Object.defineProperty(window.HTMLElement.prototype, Symbol.toStringTag, {value:'HTMLElement'});
let focus;
window.HTMLElement.prototype.focus = function () { focus = this; };
window.scrollTo = () => {};
const saved = new Map();
window.localStorage = {getItem:key => saved.get(key) ?? null, setItem:(key,value) => saved.set(key,value)};
const hook = registerHooks({
  load(url, context, next) {
    if (/\/(AssistantMCPConnection|ControlPanelTabs)\.vue$/.test(url)) {
      const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
      return {format:'module',shortCircuit:true,source:compileScript(descriptor,{id:'connect',inlineTemplate:true}).content};
    }
    if (url.endsWith('.vue')) return {format:'module',shortCircuit:true,source:'export default { render:()=>null }'};
    if (url.endsWith('/store.js')) return {format:'module',shortCircuit:true,source:`
      import {ref} from 'vue';
      export const localMCPReady = ref(true);
      export const state=ref({}), activeTab=ref('home'), appBuild=ref({}), lifecycleRunning=ref(false), bootPending=ref(false), refreshError=ref('');
      export const setActivePanelTab = tab => { activeTab.value = tab; };
      export const apiFetch = (...args) => globalThis.fetch(...args);
    `};
    if (url.endsWith('/cluster-workspace-store.mjs')) return {format:'module',shortCircuit:true,source:`
      import {ref} from 'vue';
      export const clusterReturnContext=ref(null), returnToCluster=()=>{}, selectedClusterWorkspaceId=ref('');
    `};
    return next(url,context);
  }
});
const {createApp, nextTick, effectScope} = await import('vue');
const {default:Navigation} = await import('./ControlPanelTabs.vue');
const {useAssistantIssue} = await import('./assistant-issue-context.mjs');
const {activeTab, localMCPReady} = await import('./store.js');
hook.deregister();

const configuration = {command:"/Apps/Andrew's Runway.app/runway", args:['mcp', '-repo', '/QA/run 1']};
const flush = async () => { await setImmediate(); await nextTick(); };
async function mount(t, request = () => Response.json(configuration)) {
  saved.clear();
  focus = null;
  activeTab.value = 'home';
  const calls = [], copies = [];
  globalThis.fetch = async (path, options) => { calls.push({path,options}); return request(path, options); };
  window.runtime = {ClipboardSetText: async text => { copies.push(text); return true; }};
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp(Navigation);
  app.mount(host);
  t.after(() => { app.unmount(); host.remove(); });
  const trigger = host.querySelector('[aria-controls="runway-ai-connection"]');
  assert.ok(trigger);
  assert.equal(calls.length, 0);
  trigger.click();
  await flush();
  return {host, trigger, calls, copies};
}
function button(root, text) {return [...root.querySelectorAll('button')].find(el => el.textContent.trim() === text);}
async function choose(root, selector, id) {
  const select = root.querySelector(selector);
  for (const item of select.options) item.selected = false;
  [...select.options].find(item => item.value === id).selected = true;
  select.dispatchEvent(new window.Event('change', {bubbles:true}));
  await flush();
}

test('reopening AI connections shows the verified saved registration without a new write', async t => {
  const {host, trigger, calls} = await mount(t, () => Response.json({...configuration, clients:{codex:'/bin/codex'}, configuredClients:{codex:true}}));
  assert.equal(trigger.getAttribute('aria-label'), 'AI connections');
  trigger.click();
  await flush();
  trigger.click();
  await flush();
  assert.ok(button(host, 'Configured in Codex').disabled);
  assert.match(host.querySelector('[role=status]').textContent, /already configured/);
  assert.ok(calls.every(call => call.options.method !== 'POST'));
});

test('the toolbar opens a single keyboard-accessible connection panel with client-specific commands and JSON', async t => {
  const {host, trigger, calls, copies} = await mount(t);
  const ready = host.querySelector('.panel-ai-ready');
  assert.equal(ready.textContent.trim(), 'Ready for local AI');
  assert.equal(ready.closest('button, a, [tabindex]'), null);
  assert.equal(calls[0].path, '/api/assistant/connection');
  assert.equal(focus.id, 'runway-ai-client');
  assert.equal(trigger.getAttribute('aria-expanded'), 'true');
  assert.equal(host.querySelector('#workspace-picker, #runway-assistant-dialog'), null);
  const panel = host.querySelector('[role=dialog]');
  button(panel, 'Copy command').click();
  await flush();
  assert.equal(copies.at(-1), "codex mcp add runway -- '/Apps/Andrew'\\''s Runway.app/runway' mcp -repo '/QA/run 1'");
  assert.match(panel.querySelector('[role=status]').textContent, /Command copied/);
  await choose(panel, '#runway-ai-client', 'claude');
  assert.match(panel.querySelector('pre code').textContent, /^claude mcp add --scope user --transport stdio runway -- /);
  await choose(panel, '#runway-ai-client', 'vscode');
  assert.deepEqual(JSON.parse(panel.querySelector('pre code').textContent), {servers:{runway:{type:'stdio', ...configuration}}});
  await choose(panel, '#runway-ai-client', 'other');
  button(panel, 'Copy configuration').click();
  await flush();
  assert.deepEqual(JSON.parse(copies.at(-1)), {mcpServers:{runway:configuration}});
  button(panel, 'Copy prompt').click();
  await flush();
  assert.match(copies.at(-1), /which workspace/);
  const esc = new window.Event('keydown', {bubbles:true,cancelable:true});
  esc.key = 'Escape';
  panel.dispatchEvent(esc);
  await flush();
  assert.equal(host.querySelector('[role=dialog]'), null);
  assert.equal(focus, trigger);
  trigger.click();
  await flush();
  assert.match(host.querySelector('pre code').textContent, /mcpServers/);
  host.querySelector('[aria-label="Find a workspace"]').click();
  await flush();
  assert.ok(host.querySelector('#workspace-picker'));
  assert.equal(host.querySelector('#runway-ai-connection'), null);
});

test('preview setup commands, JSON entries and starter prompts use the preview server name', async t => {
  const alias = 'runway-preview';
  const clients = {codex:'/bin/codex', claude:'/bin/claude'};
  const {host, copies} = await mount(t, () => Response.json({...configuration, registrationName:alias, clients}));
  for (const [id, expected] of [
    ['codex', '/bin/codex mcp add runway-preview -- '],
    ['claude', '/bin/claude mcp add --scope user --transport stdio runway-preview -- '],
  ]) {
    await choose(host, '#runway-ai-client', id);
    assert.equal(host.querySelector('#ai-register-help code').textContent, alias);
    button(host, 'Manual setup').click();
    await flush();
    button(host, 'Copy command').click();
    await flush();
    assert.ok(copies.at(-1).startsWith(expected));
  }
  for (const [id, expected] of [
    ['vscode', {servers:{[alias]:{type:'stdio', ...configuration}}}],
    ['other', {mcpServers:{[alias]:configuration}}],
  ]) {
    await choose(host, '#runway-ai-client', id);
    assert.match(host.querySelector('#ai-manual-setup p').textContent, /runway-preview/);
    button(host, 'Copy configuration').click();
    await flush();
    assert.deepEqual(JSON.parse(copies.at(-1)), expected);
  }
  button(host, 'Copy prompt').click();
  await flush();
  assert.match(copies.at(-1), /^Use the runway-preview MCP server to show which workspace/);
});

test('the toolbar only reports local AI readiness when the workspace provides a launcher', async t => {
  localMCPReady.value = false;
  t.after(() => { localMCPReady.value = true; });
  const {host} = await mount(t);
  assert.equal(host.querySelector('.panel-ai-ready'), null);
});

test('copy uses the detected local client binary and excludes client metadata from MCP settings', async t => {
  const codex = '/Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex';
  const claude = "/Apps/Andrew's Claude/bin/claude";
  const {host, copies} = await mount(t, () => Response.json({...configuration, clients:{codex, claude}}));
  assert.ok(host.querySelector('pre code').textContent.startsWith(codex + ' mcp add runway'));
  await choose(host, '#runway-ai-client', 'claude');
  button(host, 'Manual setup').click();
  await flush();
  button(host, 'Copy command').click();
  await flush();
  assert.ok(copies.at(-1).startsWith("'/Apps/Andrew'\\''s Claude/bin/claude' mcp add"));
  await choose(host, '#runway-ai-client', 'other');
  assert.deepEqual(JSON.parse(host.querySelector('pre code').textContent), {mcpServers:{runway:configuration}});
});

test('one explicit click configures the detected client and a pending click cannot register again', async t => {
  let finish;
  const {host, calls} = await mount(t, (_path, options) => options.method === 'POST'
    ? new Promise(resolve => { finish = resolve; })
    : Response.json({...configuration, clients:{claude:'/usr/local/bin/claude'}}));
  const connect = button(host, 'Connect to Claude Code');
  assert.ok(connect);
  assert.equal(calls.length, 1);
  assert.match(host.querySelector('#ai-register-help').textContent, /local MCP server named runway in your Claude Code user settings/);
  connect.click();
  connect.click();
  await flush();
  assert.equal(calls.length, 2);
  assert.equal(calls[1].path, '/api/assistant/connection');
  assert.deepEqual(JSON.parse(calls[1].options.body), {client:'claude'});
  assert.equal(host.querySelector('#runway-ai-client').disabled, true);
  assert.ok(button(host, 'Connecting…').disabled);
  finish(Response.json({status:'connected'}));
  await flush();
  assert.match(host.querySelector('[role=status]').textContent, /Workspace added.*new conversation in Claude Code/);
  assert.ok(button(host, 'Configured in Claude Code').disabled);
  await choose(host, '#runway-ai-client', 'other');
  assert.equal(host.querySelector('[role=status]'), null);
  assert.ok(button(host, 'Copy configuration'));
});

test('an already matching connection is acknowledged, and a conflict offers settings under a different name', async t => {
  const existing = {...configuration, clients:{codex:'/Applications/Codex', claude:'/Applications/Claude'}};
  const {host, copies} = await mount(t, (_path, options) => {
    if (options.method !== 'POST') return Response.json(existing);
    if (JSON.parse(options.body).client === 'codex') return Response.json({status:'already_connected'});
    throw Object.assign(new Error('The runway entry points to another workspace.'), {status:409});
  });
  button(host, 'Connect to Codex').click();
  await flush();
  assert.match(host.querySelector('[role=status]').textContent, /already configured/);
  await choose(host, '#runway-ai-client', 'claude');
  button(host, 'Connect to Claude Code').click();
  await flush();
  assert.match(host.querySelector('[role=alert]').textContent, /another workspace/);
  assert.match(host.querySelector('#ai-manual-setup').textContent, /different name/);
  button(host, 'Copy prompt').click();
  await flush();
  assert.match(copies.at(-1), /^Use the MCP server connected to this Runway workspace to /);
  assert.equal(button(host, 'Copy command'), undefined);
  button(host, 'Copy configuration').click();
  await flush();
  assert.deepEqual(JSON.parse(copies.at(-1)), configuration);
});

test('a failed registration reveals the manual command and allows retry', async t => {
  let attempts = 0;
  const {host} = await mount(t, (_path, options) => {
    if (options.method !== 'POST') return Response.json({...configuration, clients:{codex:'/Applications/Codex'}});
    if (++attempts === 1) throw new Error('Could not read Codex settings.');
    return Response.json({status:'connected'});
  });
  button(host, 'Connect to Codex').click();
  await flush();
  assert.equal(button(host, 'Manual setup').getAttribute('aria-expanded'), 'true');
  assert.match(host.querySelector('[role=alert]').textContent, /Could not read Codex settings/);
  assert.ok(button(host, 'Copy command'));
  button(host, 'Connect to Codex').click();
  await flush();
  assert.equal(attempts, 2);
  assert.match(host.querySelector('[role=status]').textContent, /Workspace added/);
});

test('the selected issue provides a scoped prompt and clears when leaving its workspace', async t => {
  const {host, trigger, copies} = await mount(t);
  trigger.click();
  await flush();
  activeTab.value = 'my-work';
  const scope = effectScope();
  const url = 'https://github.com/rancher/rancher/issues/789';
  scope.run(() => useAssistantIssue('my-work', () => ({url, title:'private title', notes:'private notes'})));
  t.after(() => scope.stop());
  trigger.click();
  await flush();
  button(host, 'Copy prompt').click();
  await flush();
  assert.ok(copies.at(-1).includes(url));
  assert.doesNotMatch(copies.at(-1), /private title|private notes/);
  activeTab.value = 'home';
  await flush();
  assert.doesNotMatch(host.querySelector('[role=dialog]').textContent, /issues\/789|This issue/);
  assert.match(host.querySelector('.ai-prompt').textContent, /which workspace/);
});

test('retry recovers from unavailable settings and clipboard fallback keeps the exact command visible', async t => {
  let attempts = 0;
  const {host, copies} = await mount(t, () => {
    if (++attempts === 1) throw new Error('endpoint unavailable');
    return Response.json(configuration);
  });
  assert.match(host.querySelector('[role=alert]').textContent, /Try again/);
  button(host, 'Copy prompt').click();
  await flush();
  assert.match(copies.at(-1), /^Use the MCP server connected to this Runway workspace to /);
  button(host, 'Try again').click();
  await flush();
  assert.equal(attempts, 2);
  window.runtime.ClipboardSetText = async () => false;
  button(host, 'Copy command').click();
  await flush();
  assert.match(host.querySelector('[role=status]').textContent, /Select the text/);
  assert.match(host.querySelector('pre code').textContent, /codex mcp add/);
});
