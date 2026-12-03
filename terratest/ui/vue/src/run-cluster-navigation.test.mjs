import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document: window.document, Document: window.Document, SVGElement: window.SVGElement,
  Element: window.Element, CustomEvent: window.CustomEvent, localStorage: {getItem: () => null}});
window.location = new URL('http://runway.test/');
window.HTMLElement.prototype.scrollIntoView = () => {};
globalThis.fetch = async (path) => {
  assert.ok(['/api/cluster-workspaces', '/api/issue-packages', '/api/preflight', '/api/state'].includes(path), path);
  return Response.json({});
};

// Mount the actual panels and their store. Stub individual cards so their identity
// is observable and the fixture never starts any provider or cluster operations.
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default { render: () => null }';
  if (/\/(ClustersPanel|WorkspaceRunsPanel)\.vue$/.test(url)) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'test', inlineTemplate: true}).content;
  } else if (url.endsWith('/ClusterCard.vue')) {
    source = `import {h} from 'vue'; export default { props: ['cluster'], setup(props) {
      const initial = props.cluster.id;
      return () => h('article', {'data-cluster-workspace-id': props.cluster.id, 'data-mounted-for': initial});
    }}`;
  }
  return {format: 'module', source, shortCircuit: true};
}});
const {createApp, h, nextTick} = await import('vue');
// The desktop store normally polls until the app exits. Drive state manually here.
const setIntervalForApp = window.setInterval;
window.setInterval = () => 0;
const {default: Clusters} = await import('./ClustersPanel.vue');
const {default: Runs} = await import('./WorkspaceRunsPanel.vue');
const {state, activeTab, logs, loadLogs, loadDockerLogs, loadSteveLogs, openCleanupLogs, closeLogModal, stopStream} = await import('./store.js');
window.setInterval = setIntervalForApp;
hook.deregister();

const runA = {runId: 'run-a'};
const runB = {runId: 'run-b'};
const items = [runA, runB].map(({runId}) => ({id: runId+'-ha', name: runId, runId, haIndex: 1}));

function mount(t) {
  state.value = {workspace: {runs: [runA,runB]}, clusters: {items}};
  activeTab.value = 'clusters';
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({render: () => h('div', [h(Runs), h(Clusters)])});
  app.mount(host);
  t.after(() => {app.unmount(); host.remove()});
  return host;
}
async function search(host, query) {
  const input = host.querySelector('input[type="search"]');
  input.value = query;
  input.dispatchEvent(new window.Event('input'));
  await nextTick();
  return input;
}

test('View clusters opens the chosen run even when the cluster panel has a stale filter', async t => {
  const host = mount(t);
  const input = await search(host, 'no-such-cluster');
  assert.match(host.textContent, /No workspaces match/);
  activeTab.value = 'runs';
  host.querySelector('[data-run-action="view-clusters"][data-run-id="run-b"]').click();
  await nextTick();
  assert.equal(activeTab.value, 'clusters');
  assert.equal(input.value, '');
  assert.equal(host.querySelector('[data-cluster-workspace-id]')?.dataset.clusterWorkspaceId, 'run-b-ha');
});

test('switching management Ranchers resets cluster-local card state', async t => {
  const host = mount(t);
  assert.equal(host.querySelector('[data-cluster-workspace-id]')?.dataset.mountedFor, 'run-a-ha');
  const btn = [...host.querySelectorAll('button')].find(el => el.textContent.startsWith('Run run-b'));
  btn.click();
  await nextTick();
  assert.equal(host.querySelector('[data-cluster-workspace-id]')?.dataset.mountedFor, 'run-b-ha');
});

for (const query of ['', 'run-b']) {
  test(`AWS destroy opens its own active logs with cluster filter ${JSON.stringify(query)}`, async t => {
    const host = mount(t);
    await search(host, query);
    state.value.linodeCleanup = {runId: 'old-run', finishedAt: '2026-01-01T10:00:00Z', output: ['old log']};
    state.value.cleanup = {runId: 'run-a', running: true, output: ['current log']};
    await nextTick();
    const open = [...host.querySelectorAll('button')].find(el => el.textContent.includes('Open destroy logs'));
    assert.ok(open, 'active teardown should remain visible');
    open.click();
    assert.equal(logs.mode, 'cleanup');
    assert.equal(logs.rawText, 'current log');
  });
}

test('late snapshot responses cannot replace another cluster or destroy log', async t => {
  const requests = [];
  t.mock.method(globalThis, 'fetch', (path, {signal}) => new Promise((resolve, reject) => {
    requests.push({path, signal, resolve, reject});
  }));
  t.after(closeLogModal);
  const pod = loadLogs('cluster-a', 'cattle-system', 'pod-a');
  closeLogModal();
  const dockerA = loadDockerLogs({id: 'cluster-a'});
  closeLogModal();
  const dockerB = loadDockerLogs({id: 'cluster-b'});
  assert.deepEqual(requests.map(request => request.path), [
    '/api/logs?cluster=cluster-a&namespace=cattle-system&pod=pod-a',
    '/api/docker-logs?cluster=cluster-a', '/api/docker-logs?cluster=cluster-b',
  ]);
  assert.deepEqual(requests.map(request => request.signal.aborted), [true, true, false]);
  requests[1].reject(new Error('late error from cluster A'));
  await dockerA;
  assert.equal(logs.loading, true);
  assert.equal(logs.rawText, '');
  requests[2].resolve(Response.json({text: 'cluster B output'}));
  await dockerB;
  assert.equal(logs.visibleText, 'cluster B output');
  closeLogModal();

  const steve = loadSteveLogs({runId: 'old-steve-run'});
  closeLogModal();
  state.value.cleanup = {running: true, runId: 'run-c', output: ['current destroy log']};
  openCleanupLogs();
  requests[3].reject(new Error('late Steve log error'));
  requests[0].resolve(Response.json({text: 'late pod A output'}));
  await Promise.all([pod, steve]);
  assert.equal(logs.mode, 'cleanup');
  assert.equal(logs.visibleText, 'current destroy log');
  assert.equal(logs.loading, false);
});

test('Start live on a recent pod log follows that pod and only polls once at a time', async t => {
  const pending = [];
  let tick;
  t.mock.method(globalThis, 'fetch', (path) => new Promise(resolve => {
    assert.equal(path, '/api/logs?cluster=cluster-a&namespace=system&pod=pod-a');
    pending.push(resolve);
  }));
  t.mock.method(window, 'setInterval', callback => { tick = callback; return 1; });
  t.mock.method(window, 'clearInterval', () => {});
  t.after(closeLogModal);

  const tail = loadLogs('cluster-a', 'system', 'pod-a');
  stopStream(); // The modal's Start live button.
  assert.equal(logs.mode, 'live');
  assert.equal(logs.loading, false);
  await Promise.resolve();
  const firstPoll = tick();
  assert.equal(pending.length, 2, 'one recent tail and one outstanding live poll');
  pending[1](Response.json({text: 'new live output'}));
  pending[0](Response.json({text: 'old snapshot'}));
  await Promise.all([tail, firstPoll]);
  assert.equal(logs.visibleText, 'new live output');
  assert.equal(logs.liveState, 'live');
  stopStream(); // Stop live.
  assert.equal(logs.liveState, 'stopped');
});
