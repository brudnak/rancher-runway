import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';
import test from 'node:test';
import { compileScript, parse } from '@vue/compiler-sfc';
import { parseHTML } from 'linkedom';
import { baselineOptions, compareRunResults, resultLabel } from './test-run-comparison.mjs';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document: window.document, Element: window.Element, SVGElement: window.SVGElement, CustomEvent: window.CustomEvent});
// Linkedom supplies a getter only; Vue assigns select.value on native select controls.
const selectValue = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, 'value');
Object.defineProperty(window.HTMLSelectElement.prototype, 'value', {...selectValue, set(value) {
  const match = [...this.options].find(option => option.value === value);
  if (match) match.selected = true;
}});
const hook = registerHooks({load(url, context, next) {
  let source;
  if (['TestLabPanel', 'TestLabActivity', 'TestRunComparison'].some(name => url.endsWith('/' + name + '.vue'))) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'test-runs', inlineTemplate: true}).content;
  } else if (url.endsWith('.vue')) source = 'export default {render: () => null}';
  else if (url.endsWith('/store.js')) {
    source = "import {ref} from 'vue'; export const activeTab = ref('tests'), setActivePanelTab = () => {}, apiFetch = (...args) => globalThis.fetch(...args);";
  } else return next(url, context);
  return {format: 'module', source, shortCircuit: true};
}});
const {createApp, nextTick} = await import('vue');
const {default: TestLabPanel} = await import('./TestLabPanel.vue');
hook.deregister();

const outcome = (pkg, status, name = 'TestSuite/Verify') => ({package: pkg, name, status, elapsed: 0});
const old = {
  id:'old', name:'Before upgrade', clusterId:'cluster-a', host:'RANCHER.TEST:443', sha:'a'.repeat(40),
  selection:['common', 'before'], status:'passed', startedAt:'2026-12-01T10:00:00Z', results:[
    outcome('validation/network', 'pass'), outcome('validation/storage', 'fail'),
    outcome('validation/old', 'pass'), outcome('validation/skip', 'pass'), outcome('validation/unfinished', 'pass'),
  ],
};
const current = {
  ...old, id:'new', name:'After upgrade', host:'https://rancher.test', sha:'b'.repeat(40), status:'failed',
  selection:['common', 'after', 'extra'], startedAt:'2026-12-02T10:00:00Z', results:[
    outcome('validation/network', 'fail'), outcome('validation/storage', 'pass'),
    outcome('validation/new', 'pass'), outcome('validation/skip', 'skip'), outcome('validation/unfinished', 'run'),
  ],
};

test('only recorded terminal runs with the same linked cluster and normalized target are eligible', () => {
  const others = [
    {...old, id:'live', status:'running'}, {...old, id:'future', status:'queued'}, {...old, id:'empty', results:[]},
    {...old, id:'no-results', results:null}, {...old, id:'other-history', clusterId:'cluster-b'}, {...old, id:'unlinked', clusterId:''},
    {...old, id:'other-host', host:'another.test'}, {...old, id:'other-port', host:'rancher.test:8443'},
    {...old, id:'no-target', host:''}, {...old, id:'insecure', host:'http://rancher.test'}, {...old, id:'canceled', status:'canceled'},
    {...old, id:'interrupted', status:'interrupted'}, current,
  ];
  assert.deepEqual(baselineOptions(current, [old, ...others]).map(run => run.id), ['old', 'canceled', 'interrupted']);
  assert.deepEqual(baselineOptions({...current, clusterId:''}, [old, {...old, clusterId:''}]), []);
  assert.deepEqual(baselineOptions({...current, status:'running'}, [old]), []);
});

test('baselines must predate the selected run on an unambiguous saved timeline', () => {
  for (const startedAt of [current.startedAt, '2026-12-02T05:00:00-05:00', '2026-12-02T10:00:01Z',
    '', undefined, 0, '0', '0001-01-01T00:00:00Z', '1970-01-01T00:00:00Z', 'invalid', '2026-10-32T10:00:00Z',
    '2026-02-30T10:00:00Z', '2026-12-01', '2026-12-01T10:00:00']) {
    assert.deepEqual(baselineOptions(current, [{...old, startedAt}]), [], String(startedAt));
  }
  assert.deepEqual(baselineOptions({...current, startedAt: ''}, [old]), []);
  assert.deepEqual(baselineOptions(current, [{...old, finishedAt:'2026-12-02T10:01:00Z'}]), []);
  assert.deepEqual(baselineOptions(current, [{...old, finishedAt:'2026-11-01T10:01:00Z'}]), []);
  const previous = {...old, startedAt:'2026-12-02T04:59:59.999999999-05:00', finishedAt:current.startedAt};
  assert.deepEqual(baselineOptions(current, [previous]), [previous]);
  assert.deepEqual(baselineOptions(current, [{...old, finishedAt: '2026-12-02T10:00:00.000000001Z'}]), []);
  const close = {...current, startedAt:'2026-12-02T10:00:00.000000002Z'};
  const first = {...old, startedAt:'2026-12-02T10:00:00.000000001Z'};
  assert.deepEqual(baselineOptions(close, [first]), [first]);
});

test('a missing result, an unfinished result, and a matching test name in another package stay distinct', () => {
  const groups = compareRunResults(old, current);
  assert.deepEqual(groups.regression.map(row => row.package), ['validation/network']);
  assert.deepEqual(groups.recovery.map(row => row.package), ['validation/storage']);
  assert.equal(groups.skipped[0].after.status, 'skip');
  assert.equal(resultLabel(groups.incomplete[0].after), 'Started only');
  assert.equal(resultLabel(groups.selectedOnly[0].before), 'Not recorded');
  assert.equal(resultLabel(groups.baselineOnly[0].after), 'Not recorded');
});

const settle = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick(); };
const byText = (host, text) => [...host.querySelectorAll('button')].find(button => button.textContent.trim() === text);
async function click(button) { assert.ok(button && !button.disabled); button.click(); await settle(); }
async function select(element, value) {
  const option = [...element.querySelectorAll('option')].find(option => option.value === value);
  assert.ok(option, value);
  option.selected = true;
  element.dispatchEvent(new window.Event('change'));
  await settle();
}

test('Test Lab compares two saved runs, pages the recorded rows, and forgets a removed baseline on refresh', async t => {
  const unchanged = Array.from({length: 30}, (_, i) => outcome('validation/common', 'pass', 'TestCommon/' + i));
  let runs = [
    {...current, results: [...current.results, ...unchanged]},
    {...old, results: [...old.results, ...unchanged]},
    {...old, id:'unrelated', name:'Other history', clusterId:'cluster-b'},
    {...old, id:'moved', name:'Different target', host:'different.test'},
    {...old, id:'legacy', name:'Unlinked legacy', clusterId:''},
    {...current, id:'later', name:'Following week', startedAt:'2026-12-09T10:00:00Z'},
    {...current, id:'simultaneous', name:'Tied start', startedAt:'2026-12-02T05:00:00-05:00'},
    {...old, id:'undated', name:'Unknown start', startedAt:'0001-01-01T00:00:00Z'},
    {...old, id:'invalid-date', name:'Invalid start', startedAt:'bad date'},
  ];
  const calls = [];
  globalThis.fetch = async (url, init = {}) => {
    if (url === '/api/cluster-workspaces') return Response.json({clusters:[{id:'cluster-a', name:'QA', url:'https://rancher.test'}]});
    assert.equal(url, '/api/test-lab');
    if (!init.body) return Response.json({library:{catalog:{entries:[]},plans:[],runs,github:{}}});
    const {action, id} = JSON.parse(init.body);
    calls.push({action, id});
    assert.equal(action, 'logs');
    return Response.json({text:'Saved activity ' + id});
  };
  const host = document.createElement('div');
  const app = createApp(TestLabPanel);
  app.mount(host);
  t.after(() => app.unmount());
  await settle();
  await click(byText(host, 'Activity & results'));
  await click([...host.querySelectorAll('.test-history button')].find(button => button.textContent.includes(current.name)));
  const comparison = host.querySelector('[aria-label="Compare test results"]');
  const picker = comparison.querySelector('select');
  assert.deepEqual([...picker.querySelectorAll('option')].map(option => option.value), ['', 'old']);
  const before = calls.length;
  await select(picker, 'old');
  assert.deepEqual([...comparison.querySelectorAll('time')].map(time => time.getAttribute('datetime')), [old.startedAt, current.startedAt]);
  assert.ok([...comparison.querySelectorAll('time')].every(time => time.textContent.trim()));
  assert.match(comparison.textContent, new RegExp('rancher/tests SHA ' + old.sha));
  assert.match(comparison.textContent, /2 test selectors · 35 recorded results/);
  assert.match(comparison.textContent, /3 test selectors · 35 recorded results/);
  assert.match(comparison.querySelector('details').textContent, /Only in baseline \(1\)before/);
  assert.match(comparison.querySelector('details').textContent, /Only in selected run \(2\)afterextra/);
  assert.match(comparison.textContent, new RegExp(current.sha));
  const rows = () => [...comparison.querySelectorAll('tbody tr')];
  assert.equal(rows().length, 25);
  assert.deepEqual(rows().slice(0, 2).map(row => row.querySelector('small').textContent), ['validation/network','validation/storage']);
  assert.match(rows()[0].textContent, /PassedFailedPass → fail/);
  assert.match(rows()[1].textContent, /FailedPassedFail → pass/);
  await click(byText(comparison, 'Next'));
  assert.equal(rows().length, 11);
  const filter = comparison.querySelectorAll('select')[1];
  await select(filter, 'baselineOnly');
  assert.equal(rows().length, 1);
  assert.match(rows()[0].textContent, /validation\/oldPassedNot recorded/);
  assert.equal(calls.length, before, 'comparison uses only saved records');
  runs = runs.filter(run => run.id !== old.id);
  await click(byText(host, 'Refresh'));
  assert.doesNotMatch(comparison.textContent, new RegExp(old.sha));
  assert.match(comparison.textContent, /No earlier finished run/);
  runs.push(old);
  await click(byText(host, 'Refresh'));
  assert.equal(comparison.querySelector('table'), null, 'returning candidates must be explicitly selected again');
  await click([...host.querySelectorAll('.test-history button')].find(button => button.textContent.includes(old.name)));
  const oldest = host.querySelector('[aria-label="Compare test results"]');
  assert.equal(oldest.querySelector('select'), null);
  assert.match(oldest.textContent, /No earlier finished run.*open a later run/);
});
