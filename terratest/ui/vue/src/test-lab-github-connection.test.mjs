import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';
import test from 'node:test';
import { parseHTML } from 'linkedom';
import { compileScript, parse } from '@vue/compiler-sfc';
import { normalizeRepositoryInput } from './test-lab-repo-input.mjs';

const { window } = parseHTML('<html><body></body></html>');
window.HTMLElement.prototype.scrollIntoView = () => {};
Object.assign(globalThis, { window, document: window.document, Document: window.Document, SVGElement: window.SVGElement,
  Element: window.Element, CustomEvent: window.CustomEvent });

const hook = registerHooks({ load(url, context, next) {
  if (url.endsWith('/store.js')) return { format: 'module', shortCircuit: true,
    source: "import {ref} from 'vue'; export const activeTab=ref('tests'), setActivePanelTab=tab=>{activeTab.value=tab}, apiFetch=(...args)=>globalThis.fetch(...args), refreshStatus=ref(''), openLogModal=()=>{};" };
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default { render: () => null }';
  if (['TestLabPanel', 'LocalLabConfirm', 'ControlPanelPanels', 'IssuePackagesPanel', 'IssuePackageSharing', 'IssuePackageLibrary'].some(name => url.endsWith('/' + name + '.vue'))) {
    const { descriptor } = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, { id: 'connection', inlineTemplate: true }).content;
  } else if (url.endsWith('/TestLabGitHubWorkflows.vue')) {
    source = "import {h} from 'vue'; export default {props:['repository','request'], render(){return h('section', {'data-workflows':this.repository})}}";
  }
  return { format: 'module', source, shortCircuit: true };
} });
const { createApp, nextTick } = await import('vue');
const { default: TestLabPanel } = await import('./TestLabPanel.vue');
const { default: ControlPanelPanels } = await import('./ControlPanelPanels.vue');
const { activeTab, setActivePanelTab } = await import('./store.js');
hook.deregister();

const settle = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick(); };
const button = (host, label) => [...host.querySelectorAll('button')].find(el => el.textContent.trim() === label);
async function press(host, label) {
  const control = button(host, label);
  assert.ok(control && !control.disabled, label);
  control.click();
  await settle();
}
async function mount(t) {
  const fixture = {
    github: { clientId: 'client', slug: 'runway', login: 'alice', connected: true,
      repository: 'alice/tests', repositoryStatus: 'Connected' },
    keychain: true, repos: [], verificationError: '', listError: '', calls: [], links: [],
  };
  globalThis.fetch = async (path, options = {}) => {
    if (path === '/api/cluster-workspaces') return Response.json({clusters:[]});
    assert.equal(path, '/api/test-lab');
    if (!options.body) return Response.json({library: {catalog: {entries:[]}, plans:[], runs:[], github: fixture.github}, keychain: fixture.keychain});
    const payload = JSON.parse(options.body);
    const {action} = payload;
    fixture.calls.push(action);
    if (action === 'github-start') return Response.json({
      userCode: 'TEST-CODE', url: 'https://github.com/login/device', interval: 5,
      expiresAt: new Date(Date.now() + fixture.expiresIn * 1000).toISOString(),
    });
    if (action === 'github-poll') return fixture.poll();
    if (action === 'github-status') return fixture.verificationError
      ? new Response(fixture.verificationError, { status: 403 }) : Response.json(fixture.github);
    if (action === 'github-create') return Response.json(fixture.createResult);
    if (action === 'github-link') {
      fixture.links.push(payload);
      fixture.github.repository = payload.repository;
      return Response.json({full_name: payload.repository});
    }
    assert.equal(action, 'github-repositories');
    return fixture.listError ? new Response(fixture.listError, {status:403}) : Response.json({repositories: fixture.repos});
  };
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(TestLabPanel);
  app.mount(host);
  t.after(() => { app.unmount(); host.remove(); });
  await settle();
  assert.deepEqual(fixture.calls, [], 'local run builder should not initiate GitHub verification');
  await press(host, 'GitHub connection');
  return { fixture, host };
}

test('a dropped device poll keeps the code and retries after backoff', async t => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: Date.now() });
  const { fixture, host } = await mount(t);
  fixture.expiresIn = 120;
  let polls = 0;
  fixture.poll = () => {
    if (++polls === 1) throw new TypeError('private network details');
    return Response.json({ connected: true });
  };
  await press(host, 'Reconnect GitHub');
  t.mock.timers.tick(5000); await settle();
  assert.equal(polls, 1);
  assert.match(host.textContent, /TEST-CODE/);
  assert.doesNotMatch(host.textContent, /private network details/);
  t.mock.timers.tick(9999); await settle();
  assert.equal(polls, 1);
  t.mock.timers.tick(1); await settle();
  assert.equal(polls, 2);
  assert.doesNotMatch(host.textContent, /TEST-CODE/);
  assert.match(host.textContent, /GitHub authorized/);
});

test('device expiry during backoff clears the code before another poll', async t => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: Date.now() });
  const { fixture, host } = await mount(t);
  fixture.expiresIn = 9;
  fixture.poll = () => { throw new DOMException('private timeout details', 'AbortError'); };
  await press(host, 'Reconnect GitHub');
  t.mock.timers.tick(5000); await settle();
  assert.match(host.textContent, /TEST-CODE/);
  t.mock.timers.tick(4000); await settle();
  assert.doesNotMatch(host.textContent, /TEST-CODE|private timeout details/);
  assert.match(host.textContent, /sign-in expired/);
  assert.equal(fixture.calls.filter(action => action === 'github-poll').length, 1);
});

test('a failed account verification hides repository actions and recovers with a successful check', async t => {
  const { fixture, host } = await mount(t);
  assert.ok(host.querySelector('[data-workflows="alice/tests"]'));
  fixture.verificationError = 'GitHub authorization expired';
  await press(host, 'Verify connection');
  assert.match(host.textContent, /Account needs verification/);
  assert.match(host.textContent, /GitHub authorization expired/);
  assert.equal(button(host, 'Browse available'), undefined);
  assert.equal(host.querySelector('[data-workflows]'), null);
  fixture.verificationError = '';
  fixture.github.repositoryStatus = 'Repository unavailable';
  await press(host, 'Verify connection');
  assert.match(host.textContent, /Account connected/);
  assert.match(host.textContent, /Grant the App access to alice\/tests/);
  assert.equal(host.querySelector('[data-workflows]'), null);
  fixture.github.repositoryStatus = 'Connected';
  await press(host, 'Verify connection');
  assert.ok(host.querySelector('[data-workflows="alice/tests"]'));
});

test('repository inputs accept GitHub root and clone URLs and reject other origins and paths', () => {
  const slug = 'Example-Org/private_tests.v2';
  for (const input of [slug, slug + '.git', ' https://github.com/' + slug + '/ ', 'https://GitHub.com/' + slug + '.git']) {
    assert.equal(normalizeRepositoryInput(input), slug, input);
  }
  for (const input of ['', 'https://example.com/org/repo', 'https://github.com.example.com/org/repo',
    'https://user@github.com/org/repo', 'http://github.com/org/repo', 'https://github.com/org/repo/actions',
    'https://github.com/org/%2e%2e', 'https://github.com/org/..', 'org/.', 'org/repo?query', 'org/repo#test']) {
    assert.equal(normalizeRepositoryInput(input), '', input);
  }
});

test('correcting an invalid paste enables confirmation and connects the displayed repository', async t => {
  const { fixture, host } = await mount(t);
  const field = host.querySelector('input[placeholder="your-account/rancher-runway-tests"]');
  const type = async (input, value) => {
    input.value = value;
    input.dispatchEvent(new window.Event('input', {bubbles: true}));
    await settle();
  };
  await type(field, 'https://example.com/team/tests');
  assert.equal(button(host, 'Connect repository…').disabled, true);
  assert.equal(field.getAttribute('aria-invalid'), 'true');
  assert.ok(host.querySelector('#test-github-repo-error'));
  await type(field, 'https://github.com/team/tests.git');
  assert.equal(host.querySelector('#test-github-repo-error'), null);
  await press(host, 'Connect repository…');
  const dialog = host.querySelector('.lab-confirm');
  assert.match(dialog.textContent, /“team\/tests”/);
  assert.equal(fixture.links.length, 0);
  await type(dialog.querySelector('input'), 'confirm');
  await press(dialog, 'Connect repository');
  assert.equal(fixture.links.length, 1);
  assert.equal(fixture.links[0].repository, 'team/tests');
  assert.equal(host.querySelector('.lab-confirm'), null);
});

test('empty repository results explain installation access and stale choices disappear on list failure or account change', async t => {
  const { fixture, host } = await mount(t);
  await press(host, 'Browse available');
  assert.match(host.textContent, /No active private repositories/);
  assert.ok(host.querySelector('a[href="https://github.com/apps/runway/installations/new"]'));
  fixture.repos = [{full_name:'alice/other'}];
  await press(host, 'Refresh repository list');
  await press(host, 'alice/other');
  assert.equal(host.querySelector('input[placeholder="your-account/rancher-runway-tests"]').value, 'alice/other');
  fixture.listError = 'GitHub denied repository access';
  await press(host, 'Refresh repository list');
  assert.equal(button(host, 'alice/other'), undefined);
  assert.match(host.textContent, /GitHub denied repository access/);
  fixture.listError = '';
  await press(host, 'Browse available');
  fixture.github = {...fixture.github, login: 'bob', repository: '', repositoryStatus: ''};
  await press(host, 'Verify connection');
  assert.equal(button(host, 'alice/other'), undefined);
  assert.equal(host.querySelector('input[placeholder="your-account/rancher-runway-tests"]').value, '');
  assert.equal(button(host, 'Connect repository…').disabled, true);
});

test('a completed create with a local save failure recovers through Connect repository', async t => {
  const {fixture, host} = await mount(t);
  const name = 'alice/rancher-runway-tests';
  const warning = `GitHub created ${name}, but Runway could not save the connection. Choose Connect repository to finish.`;
  fixture.createResult = {full_name: name, linkWarning: warning};
  async function confirm(label) {
    const dialog = host.querySelector('.lab-confirm');
    const input = dialog.querySelector('input');
    input.value = 'confirm';
    input.dispatchEvent(new window.Event('input', {bubbles:true}));
    await settle();
    await press(dialog, label);
  }
  await press(host, 'Create private repository…');
  await confirm('Create private repository');
  assert.equal(host.querySelector('.lab-confirm'), null);
  assert.ok(host.querySelector('[role="alert"]').textContent.includes(warning));
  assert.equal(host.querySelector('input[placeholder="your-account/rancher-runway-tests"]').value, name);
  await press(host, 'Connect repository…');
  await confirm('Connect repository');
  assert.equal(fixture.links[0].repository, name);
  assert.equal(fixture.calls.filter(action => action === 'github-create').length, 1);
});

for (const origin of ['package', 'library']) {
  test('GitHub connection returns to the open ' + origin + ' archive', async t => {
    const pkg = {id:'pkg-a', title:'Upgrade investigation', revision:'1', cases:[], sessions:[]};
    const requests = [];
    globalThis.fetch = async (path, options = {}) => {
      const action = options.body ? JSON.parse(options.body).action : '';
      requests.push([path, action]);
      if (path === '/api/cluster-workspaces') return Response.json({clusters:[]});
      if (path === '/api/test-lab' && !action) return Response.json({library:{catalog:{entries:[]}, plans:[], runs:[], github:{}}});
      assert.equal(path, '/api/issue-packages');
      if (!action) return Response.json({packages:[pkg], library:{buckets:[], unfiled:[pkg.id]}});
      if (action === 'draft-read') return Response.json({draft:{revision:''}, currentPlanFingerprint:'fixture'});
      assert.equal(action, 'report');
      return Response.json({markdown:'Package report'});
    };
    setActivePanelTab('packages');
    const host = document.createElement('div');
    const app = createApp(ControlPanelPanels);
    app.mount(host);
    t.after(() => { app.unmount(); setActivePanelTab('tests'); });
    await settle();
    const packages = host.querySelector('[aria-label="Issue Packages workspace"]');
    if (origin === 'package') {
      packages.querySelector('.pl-package').click();
      await settle();
      await press(packages, 'Report & share');
      await press(packages, 'Private backup');
      const notes = packages.querySelector('input[type=checkbox]');
      notes.checked = true;
      notes.dispatchEvent(new window.Event('change', {bubbles:true}));
    } else {
      await press(packages, 'Open private archive');
    }
    const repository = packages.querySelector('.ps-archive input');
    repository.value = 'team/unfinished-backup';
    repository.dispatchEvent(new window.Event('input', {bubbles:true}));
    await press(packages, 'Manage GitHub connection');
    assert.equal(activeTab.value, 'tests');
    const tests = host.querySelector('[aria-label="Test Lab workspace"]');
    assert.equal(button(tests, 'GitHub connection').getAttribute('aria-current'), 'page');
    assert.match(tests.textContent, /Connect your account/);
    await press(tests, 'Back to private archive');
    assert.equal(activeTab.value, 'packages');
    assert.equal(packages.querySelector('.ps-archive input').value, 'team/unfinished-backup');
    assert.equal(button(packages, 'Private backup').getAttribute('aria-pressed'), 'true');
    if (origin === 'package') {
      assert.equal(packages.querySelector('.tp-package-heading h3').textContent, pkg.title);
      assert.equal(packages.querySelector('input[type=checkbox]').checked, true);
    }
    assert.ok(requests.every(([,action]) => ['', 'report', 'draft-read'].includes(action)));
    setActivePanelTab('tests');
    await settle();
    assert.equal(button(tests, 'Back to private archive'), undefined);
  });
}
