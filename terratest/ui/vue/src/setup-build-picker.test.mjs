import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { setImmediate as tick } from 'node:timers/promises';
import { runInNewContext } from 'node:vm';
import { parseHTML } from 'linkedom';
import { buildDateLabel, filterIndexedBuilds, pickRancherBuild } from '../../static/setup_build_picker.js';

const template = readFileSync(new URL('../../templates/interactive_setup.html', import.meta.url), 'utf8');
const build = (line, sha, day) => {
  const version = `v${line}.0-${sha}-head`;
  return { line, version, webhook: 'v0.12.1', created: `2026-11-${day}`,
    agentReference: `stgregistry.suse.com/rancher/rancher-agent:${version}`,
    reportPath: `reports/v${line}/${version}.md`, reference: `stgregistry.suse.com/rancher/rancher-server:${version}` };
};
const head = build('2.17', 'aaaaaaa', '18');
const otherLine = build('2.16', 'bbbbbbb', '17');
const older = build('2.17', 'ccccccc', '16');
const page = (builds, total = builds.length, nextOffset = builds.length) =>
  ({ builds, total, nextOffset, more: nextOffset < total });

function fixture(t, docker = false) {
  const { document, Event } = parseHTML(template);
  const dialog = document.querySelector('#setupBuildPicker');
  const get = selector => dialog.querySelector(selector);
  const requests = [];
  // The lightweight DOM has no layout, modal lifecycle, or select-value setter.
  Object.defineProperty(get('[data-age]'), 'value', { writable: true, value: '' });
  t.mock.method(document.defaultView.HTMLElement.prototype, 'focus', function () { document.activeElement = this; });
  document.defaultView.HTMLElement.prototype.scrollIntoView = () => {};
  dialog.showModal = () => { dialog.open = true; };
  dialog.close = () => { dialog.open = false; dialog.dispatchEvent(new Event('close')); };
  const previous = { document: globalThis.document, window: globalThis.window, fetch: globalThis.fetch };
  globalThis.document = document;
  globalThis.window = { location: { href: 'http://localhost/setup-editor' } };
  globalThis.fetch = (url, { signal }) => new Promise(resolve => requests.push({
    q: url.searchParams, signal,
    reply: data => resolve(Response.json(data)), fail: text => resolve(new Response(text, { status: 502 })),
  }));
  t.after(() => Object.assign(globalThis, previous));
  const open = (version = '') => pickRancherBuild(dialog, {
    endpoint: '/setup-editor/api/rancher-builds', token: t.name, docker,
    label: 'Rancher 1', version, escapeHtml: value => String(value).replaceAll('<', '&lt;'),
  });
  return { dialog, get, open, requests, Event };
}

test('overview filtering combines words and uses UTC calendar dates', () => {
  assert.deepEqual(filterIndexedBuilds([head, otherLine], 'SUSe aaa v0.12'), [head]);
  assert.deepEqual(filterIndexedBuilds([head, otherLine], 'absent'), []);
  assert.equal(buildDateLabel(head, Date.parse('2026-11-18T00:00:01Z')), 'Today');
  assert.equal(buildDateLabel(otherLine, Date.parse('2026-11-18T23:59:59Z')), 'Yesterday');
});

test('only the opened line loads history and only the previewed build can be applied', async t => {
  const { get, open, requests } = fixture(t);
  const picked = open();
  assert.equal(requests[0].q.get('days'), '30');
  requests[0].reply(page([head, otherLine]));
  await tick();
  assert.equal(requests.length, 1);
  const toggle = get('.setup-build-toggle');
  const panel = get('#' + toggle.getAttribute('aria-controls'));
  assert.equal(panel.hidden, true);
  toggle.click();
  assert.equal(toggle.getAttribute('aria-expanded'), 'true');
  assert.equal(panel.hidden, false);
  assert.equal(panel.getAttribute('aria-labelledby'), toggle.id);
  assert.equal(requests[1].q.get('line'), head.line);
  assert.equal(requests[1].q.get('exclude'), head.version);
  assert.equal(requests[1].q.get('limit'), '5');
  assert.equal(requests[2].q.get('report'), head.reportPath);
  assert.equal(get('[data-use]').disabled, true);
  requests[1].reply(page([older]));
  await tick();
  assert.deepEqual([...panel.querySelectorAll('time')].map(time => time.textContent), [older.created]);
  const row = panel.querySelector('li button');
  row.click();
  assert.equal(row.getAttribute('aria-current'), 'true');
  assert.equal(document.activeElement, get('[data-review-title]'));
  assert.equal(get('[data-review-title]').textContent, 'Selected build');
  assert.equal(requests[2].signal.aborted, true);
  assert.equal(requests[3].q.get('report'), older.reportPath);
  requests[2].reply(head);
  await tick();
  assert.equal(get('[data-use]').disabled, true);
  requests[3].reply({ ...older, charts: { fleet: '105+up1' }, catalogVersions: { fleet: ['older'] } });
  await tick();
  assert.match(get('[data-evidence]').textContent, /105\+up1Missing from/);
  assert.equal(get('[data-reference]').textContent, older.reference);
  get('[data-use]').click();
  assert.equal(await picked, older.reference);
});

const chartWarning = 'rancher-webhook@111.0.2+up0.12.2 was withdrawn in rancher/charts#9921. <img>';

test('an external chart warning leaves the exact matching build selectable', async t => {
  const view = fixture(t);
  const { get, open, requests } = view;
  const selected = open();
  const tag = 'v2.16.1-83eabe0-head';
  const reference = 'stgregistry.suse.com/rancher/rancher-server:' + tag;
  requests[0].reply(page([]));
  await tick();
  searchHistory(view, tag);
  requests[1].reply(page([{ ...otherLine, version: tag, reportPath: `reports/v2.16/${tag}.md`, reference }]));
  await tick();
  get('.setup-build-toggle').click();
  requests[2].reply({
    reference, agentReference: reference.replace('rancher-server:', 'rancher-agent:'),
    chartWarning, catalogStatus: chartWarning, catalogBranch: 'dev-v2.16<img>',
    charts: { 'rancher-webhook': '111.0.2+up0.12.2' },
    catalogVersions: { 'rancher-webhook': ['111.0.2+up0.12.2-rc.3'] },
  });
  await tick();
  assert.ok(get('[data-chart-warning]').textContent.includes(chartWarning));
  assert.equal(get('[data-evidence]').textContent.split('rancher/charts#9921').length, 2);
  assert.match(get('[data-evidence]').textContent, /Missing from dev-v2\.16/);
  assert.doesNotMatch(get('[data-evidence]').textContent, /assets catalog/);
  assert.equal(get('[data-evidence] img'), null);
  assert.equal(get('[data-use]').disabled, false);
  get('[data-use]').click();
  assert.equal(await selected, reference);
});

test('review promotes a chart warning once on the affected card and preserves approval and Helm text', () => {
  const source = readFileSync(new URL('../../static/setup/plan.js', import.meta.url), 'utf8');
  const { document } = parseHTML(template);
  const ui = {
    planCardsEl: document.querySelector('#planCards'), planFallbackEl: document.querySelector('#planFallback'),
    resolvedPlanHeadingEl: null, reviewResolverLogSummaryEl: null, isLinodeDockerDeployment: () => false,
    escapeHtml: value => value.replaceAll('<', '&lt;'), planCommandCopies: [],
  };
  const render = runInNewContext(source.slice(source.indexOf('const parseResolvedPlanText'), source.indexOf('const completionCopy')) +
    '\nrenderPlanCards', ui);
  render(`HA 1
System chart preflight: Warning: ${chartWarning}
Requested Rancher: v2.16.1-83eabe0-head
Helm command 1:
helm install rancher chart
HA 2
System chart preflight: Verified webhook
Helm command 1:
helm install rancher chart2`);
  const [first, second] = ui.planCardsEl.querySelectorAll('.setup-ha-card');
  const warning = first.querySelector('.setup-ha-card-body > [data-chart-warning]');
  assert.ok(warning.textContent.includes(chartWarning));
  assert.equal(first.textContent.split('rancher/charts#9921').length, 2);
  assert.equal(first.querySelector('img'), null);
  assert.equal(second.querySelector('[data-chart-warning]'), null);
  assert.match(second.textContent, /Verified webhook/);
  assert.equal(document.querySelector('[data-response-action="continue"]').disabled, false);
  assert.deepEqual([...ui.planCommandCopies], ['helm install rancher chart', 'helm install rancher chart2']);
});

test('paging keeps focus and line history stays usable after a verification failure', async t => {
  const { dialog, get, open, requests, Event } = fixture(t);
  const picked = open();
  requests[0].reply(page([head, otherLine]));
  await tick();
  get('.setup-build-toggle').click();
  const dates = ['17', '16', '15', '14', '13', '12'];
  const history = dates.map(day => build('2.17', 'abcde' + day, day));
  requests[1].reply(page(history.slice(0, 5), 6));
  requests[2].fail('Registry offline');
  await tick();
  assert.equal(get('[data-use]').disabled, true);
  assert.match(get('[data-detail-error]').textContent, /Registry offline/);
  const more = get('[data-more]');
  more.focus();
  more.click();
  assert.equal(requests[3].q.get('offset'), '5');
  requests[3].reply(page(history.slice(5), 6, 6));
  await tick();
  const rows = [...get('[data-history-list]').querySelectorAll('li button')];
  assert.equal(rows.length, 6);
  assert.equal(document.activeElement, rows.at(-1));
  assert.equal(more.hidden, true);
  rows.at(-1).click();
  get('[data-latest]').click();
  assert.equal(requests[4].signal.aborted, true);
  assert.equal(requests[5].q.get('report'), head.reportPath);
  assert.equal(get('[data-history-list]').querySelector('[aria-current]'), null);
  const filter = get('[data-history-filter] input');
  filter.value = 'old-webhook';
  filter.dispatchEvent(new Event('input'));
  await new Promise(resolve => setTimeout(resolve, 200));
  assert.equal(requests[6].q.get('q'), 'old-webhook');
  const toggles = dialog.querySelectorAll('.setup-build-toggle');
  toggles[1].click();
  assert.equal(toggles[0].getAttribute('aria-expanded'), 'false');
  assert.equal(requests[5].signal.aborted, true);
  assert.equal(requests[6].signal.aborted, true);
  requests[6].reply(page(history));
  requests[7].reply(page([]));
  await tick();
  assert.match(get('[data-history-status]').textContent, /No other builds/);
  toggles[1].click();
  assert.equal(requests[8].signal.aborted, true);
  dialog.close();
  assert.equal(await picked, '');
});

test('a server-only preview cannot be selected or cached as a verified pair', async t => {
  const { get, open, requests } = fixture(t);
  const picked = open();
  requests[0].reply(page([head]));
  await tick();
  get('.setup-build-toggle').click();
  requests[1].reply(page([]));
  requests[2].reply({ reference: head.reference });
  await tick();
  assert.equal(get('[data-use]').disabled, true);
  assert.match(get('[data-detail-error-message]').textContent, /matching agent/);
  get('[data-detail-retry]').click();
  assert.equal(requests[3].q.get('report'), head.reportPath);
  requests[3].reply(head);
  await tick();
  assert.match(get('[data-detail-status]').textContent, /Server and agent verified/);
  assert.ok(get('[data-evidence]').textContent.includes(head.agentReference));
  get('[data-use]').click();
  assert.equal(await picked, head.reference);
});

test('exact HA image requires the same agent tag and registry, including legacy servers', async t => {
  const { get, open, requests, Event } = fixture(t);
  const picked = open();
  requests[0].reply(page([]));
  await tick();
  const reference = head.reference.replace('/rancher-server:', '/rancher:');
  get('[data-direct]').open = true;
  get('[data-direct-image]').value = reference;
  for (const agentReference of [older.agentReference, head.agentReference.replace('stgregistry.suse.com', 'docker.io')]) {
    get('[data-direct-form]').dispatchEvent(new Event('submit'));
    assert.equal(requests.at(-1).q.get('docker'), '0');
    requests.at(-1).reply({ reference, agentReference });
    await tick();
    assert.equal(get('[data-use]').disabled, true);
    assert.match(get('[data-detail-error-message]').textContent, /matching agent/);
  }
  get('[data-detail-retry]').click();
  requests.at(-1).reply({ reference, agentReference: head.agentReference });
  await tick();
  assert.equal(get('[data-use]').disabled, false);
  get('[data-use]').click();
  assert.equal(await picked, reference);
});

test('exact image verification supports moving tags and enforces Docker compatibility', async t => {
  const { dialog, get, open, requests, Event } = fixture(t, true);
  const picked = open();
  assert.match(get('[data-direct-image]').placeholder, /\/rancher\/rancher:/);
  requests[0].reply(page([]));
  await tick();
  get('[data-direct]').open = true;
  get('[data-direct-image]').value = head.reference;
  get('[data-direct-form]').dispatchEvent(new Event('submit'));
  requests[1].reply(head);
  await tick();
  assert.equal(get('[data-use]').disabled, true);
  assert.match(get('[data-detail-error-message]').textContent, /Linode Docker/);
  const reference = 'docker.io/rancher/rancher:v2.17-head';
  get('[data-direct-image]').value = reference;
  get('[data-direct-form]').dispatchEvent(new Event('submit'));
  assert.equal(requests[2].q.get('reference'), reference);
  assert.equal(requests[2].q.get('docker'), '1');
  requests[2].reply({ reference, moving: true });
  await tick();
  assert.equal(get('[data-use]').textContent, 'Use moving tag');
  get('[data-use]').click();
  assert.equal(await picked, reference);
  assert.equal(dialog.open, false);
});

test('closing cancels pending discovery and reopening ignores the late response', async t => {
  const { dialog, get, open, requests } = fixture(t);
  const first = open();
  dialog.close();
  assert.equal(await first, '');
  const second = open();
  assert.equal(requests[0].signal.aborted, true);
  requests[0].reply(page([head]));
  await tick();
  assert.equal(get('[data-builds]').children.length, 0);
  requests[1].reply(page([otherLine]));
  await tick();
  assert.equal(get('[data-line]').textContent, otherLine.line);
  dialog.close();
  assert.equal(await second, '');
});

test('returning to a verified head reuses it and refresh checks the open line again', async t => {
  const { dialog, get, open, requests } = fixture(t);
  const picked = open();
  requests[0].reply(page([head]));
  await tick();
  get('.setup-build-toggle').click();
  requests[1].reply(page([older]));
  requests[2].reply(head);
  await tick();
  get('[data-history-list] button').click();
  get('[data-latest]').click();
  await tick();
  assert.equal(requests.length, 4);
  assert.equal(requests[3].signal.aborted, true);
  assert.equal(get('[data-use]').disabled, false);
  get('[data-refresh]').click();
  requests[4].reply(page([head]));
  await tick();
  assert.equal(requests[5].q.get('refresh'), '1');
  assert.equal(requests[6].q.get('report'), head.reportPath);
  assert.equal(get('[data-use]').disabled, true);
  requests[5].fail('History unavailable');
  requests[6].reply(head);
  await tick();
  assert.equal(get('[data-use]').disabled, false);
  assert.match(get('[data-history-error]').textContent, /History unavailable/);
  get('[data-history-error] button').click();
  requests[7].reply(page([]));
  await tick();
  assert.match(get('[data-history-status]').textContent, /No other builds/);
  dialog.close();
  assert.equal(await picked, '');
});

test('refresh rechecks the build being reviewed, even if the release head changed', async t => {
  const { get, open, requests } = fixture(t);
  const picked = open(older.reference);
  requests[0].reply(page([head]));
  await tick();
  get('.setup-build-toggle').click();
  requests[1].reply(page([older]));
  requests[2].reply(head);
  await tick();
  get('[data-history-list] button').click();
  const firstVerification = requests[3];
  get('[data-refresh]').click();
  const newHead = build('2.17', 'eeeeeee', '19');
  requests[4].reply(page([newHead]));
  await tick();
  assert.equal(firstVerification.signal.aborted, true);
  firstVerification.reply(older);
  requests[5].reply(page([head, older]));
  await tick();
  assert.equal(get('[data-use]').disabled, true);
  assert.equal(requests[6].q.get('report'), older.reportPath);
  requests[6].reply(older);
  await tick();
  assert.equal(get('[data-reference]').textContent, older.reference);
  assert.match(get('[data-target]').textContent, new RegExp(older.version));
  assert.match(get('[data-detail-status]').textContent, /Matches the version field/);
  assert.match(get('[data-history-list] [aria-current]').textContent, /ccccccc/);
  get('[data-use]').click();
  assert.equal(await picked, older.reference);
});

test('changing the date window clears the previous review before another build can be used', async t => {
  const { dialog, get, open, requests, Event } = fixture(t);
  const picked = open();
  requests[0].reply(page([head]));
  await tick();
  get('.setup-build-toggle').click();
  requests[1].reply(page([older]));
  requests[2].reply(head);
  await tick();
  get('[data-history-list] button').click();
  get('[data-age]').value = '7';
  get('[data-age]').dispatchEvent(new Event('change'));
  assert.equal(requests[3].signal.aborted, true);
  requests[3].reply(older);
  requests[4].reply(page([head]));
  await tick();
  assert.equal(Boolean(get('[data-use]')), false);
  assert.equal(get('.setup-build-toggle').getAttribute('aria-expanded'), 'false');
  assert.equal(requests.length, 5);
  dialog.close();
  assert.equal(await picked, '');
});

function searchHistory(view, query) {
  const { get, Event } = view;
  const input = get('[data-search]');
  input.value = query;
  input.dispatchEvent(new Event('input'));
  assert.equal(get('[data-search-history]').hidden, false);
  get('[data-search-form]').dispatchEvent(new Event('submit', { cancelable: true }));
}

test('an older tag can be found outside the latest heads and is verified only when opened', async t => {
  const view = fixture(t, true);
  const { get, open, requests } = view;
  const selection = open();
  requests[0].reply(page([head, otherLine]));
  await tick();
  searchHistory(view, '2.17.0-ccccccc');
  assert.equal(requests[1].q.get('identity'), '2.17.0-ccccccc');
  assert.equal(requests[1].q.get('days'), '30');
  requests[1].reply({ ...page([older]), warnings: ['2.15: offline'], stale: true });
  await tick();
  assert.match(get('[data-status]').textContent, /1 matching build.*Partial history/);
  assert.match(get('[data-index-note]').textContent, /saved index.*commit prefix/);
  assert.equal(get('[data-version]').textContent, older.version);
  assert.equal(requests.length, 2);
  get('.setup-build-toggle').click();
  assert.equal(requests[2].q.get('report'), older.reportPath);
  assert.equal(requests[2].q.get('docker'), '1');
  assert.equal(get('[data-use]').disabled, true);
  const verified = older.reference.replace('/rancher-server:', '/rancher:');
  requests[2].reply({ ...older, reference: verified });
  await tick();
  get('[data-use]').click();
  assert.equal(await selection, verified);
});

test('history typing stays local and late search responses cannot replace a new query', async t => {
  const view = fixture(t);
  const { dialog, get, open, requests, Event } = view;
  const selection = open();
  requests[0].reply(page([head]));
  await tick();
  const input = get('[data-search]');
  input.value = 'abcdef0';
  input.dispatchEvent(new Event('input'));
  assert.equal(requests.length, 1);
  searchHistory(view, input.value);
  searchHistory(view, 'ccccccc');
  assert.equal(requests[1].signal.aborted, true);
  requests[2].reply(page([older]));
  requests[1].reply(page([head]));
  await tick();
  assert.equal(get('[data-version]').textContent, older.version);
  get('.setup-build-toggle').click();
  input.value = '2.17';
  input.dispatchEvent(new Event('input'));
  assert.equal(requests[3].signal.aborted, true);
  requests[3].reply(older);
  await tick();
  assert.equal(get('[data-version]').textContent, head.version);
  assert.equal(get('[data-use]'), null);
  dialog.close();
  assert.equal(await selection, '');
});

test('long commit searches distinguish observed revisions and permit explicit prefix-only selection', async t => {
  const view = fixture(t);
  const { get, open, requests } = view;
  const selection = open();
  requests[0].reply(page([head]));
  await tick();
  const commit = 'ccccccc' + '1'.repeat(33);
  searchHistory(view, commit);
  const candidates = [older, build('2.16', 'ccccccc', '15'), build('2.15', 'ccccccc', '14')];
  requests[1].reply(page(candidates));
  await tick();
  const buttons = get('[data-builds]').querySelectorAll('.setup-build-toggle');
  buttons[0].click();
  requests[2].reply({ ...older, chartWarning, ossRevision: 'ccccccc' + '2'.repeat(33) });
  await tick();
  assert.equal(get('[data-use]').disabled, true);
  assert.match(get('[data-detail-status]').textContent, /OSS commit differs/);
  buttons[1].click();
  requests[3].reply({ ...candidates[1], ossRevision: commit });
  await tick();
  assert.equal(get('[data-use]').disabled, false);
  assert.match(get('[data-detail-status]').textContent, /matches the observed OSS revision/);
  buttons[2].click();
  requests[4].reply(candidates[2]);
  await tick();
  assert.equal(get('[data-use]').textContent, 'Use prefix match');
  assert.match(get('[data-detail-status]').textContent, /Only the 7-character tag prefix/);
  get('[data-use]').click();
  assert.equal(await selection, candidates[2].reference);
});

test('retry and refresh preserve the history page, and a shorter index returns to a valid page', async t => {
  const view = fixture(t);
  const { dialog, get, open, requests } = view;
  const selection = open();
  requests[0].reply(page([]));
  await tick();
  searchHistory(view, 'ccccccc');
  requests[1].reply(page([older], 21, 20));
  await tick();
  get('[data-next-page]').click();
  assert.equal(requests[2].q.get('offset'), '20');
  requests[2].fail('Index unavailable');
  await tick();
  get('[data-retry]').click();
  assert.equal(requests[3].q.get('offset'), '20');
  requests[3].reply(page([older], 21, 21));
  await tick();
  get('.setup-build-toggle').click();
  requests[4].reply(older);
  await tick();
  assert.equal(get('[data-use]').disabled, false);
  get('[data-refresh]').click();
  assert.equal(requests[5].q.get('offset'), '20');
  requests[5].reply(page([older], 21, 21));
  await tick();
  assert.equal(requests[6].q.get('report'), older.reportPath);
  requests[6].reply(older);
  await tick();
  get('[data-refresh]').click();
  assert.equal(requests[7].q.get('offset'), '20');
  requests[7].reply(page([], 1, 1));
  await tick();
  assert.equal(requests[8].q.get('offset'), '0');
  requests[8].reply(page([older]));
  await tick();
  assert.match(get('[data-status]').textContent, /^1 matching build /);
  assert.equal(get('[data-match-pages]').hidden, true);
  dialog.close();
  assert.equal(await selection, '');
});
