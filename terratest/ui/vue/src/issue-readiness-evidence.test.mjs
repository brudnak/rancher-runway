import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {parseHTML} from 'linkedom';
import {buildReadinessEvidence} from './issue-readiness-evidence.mjs';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document: window.document, Element: window.Element, SVGElement: window.SVGElement});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default {render: () => null}';
  if (url.endsWith('/IssueReadinessReport.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'report', inlineTemplate: true}).content;
  }
  return {format: 'module', source, shortCircuit: true};
}});
const {default: Report} = await import('./IssueReadinessReport.vue');
hook.deregister();
const {createApp} = await import('vue');

test('copying a build selects its exact registry evidence and announces clipboard success or failure on that row', async t => {
  const serverDigest = 'sha256:' + 'a'.repeat(64);
  const agentDigest = 'sha256:' + 'b'.repeat(64);
  const componentDigest = 'sha256:' + 'c'.repeat(64);
  const componentImage = 'registry-a/rancher/rancher-webhook:v0.12';
  const issueUrl = 'https://github.com/rancher/rancher/issues/10';
  const prUrl = 'https://github.com/rancher/webhook/pull/20';
  const tag = 'v2.16-head';
  const build = {
    registry: 'registry-a', label: 'A', tag, ready: true, includedFixes: 1, requiredFixes: 1,
    server: {found: true, reference: 'registry-a/rancher/rancher-server:' + tag, platformDigest: serverDigest},
    agent: {found: true, reference: 'registry-a/rancher/rancher-agent:' + tag, platformDigest: agentDigest},
    matches: [{pr: prUrl, server: {verdict: 'included', reason: 'Matched chart pin.', componentImage, componentDigest, chartUrl: 'https://github.com/rancher/charts/blob/rev/values.yaml'},
      agent: {verdict: 'not_applicable', reason: 'Server selected the component.'}}],
  };
  const report = {
    checkedAt: '2026-12-01T12:00:00Z', platform: 'linux/arm64', complete: false, prs: [], warnings: [],
    issue: {html_url: issueUrl, body: 'Unrelated issue body'},
    builds: [{...build, registry: 'registry-b', matches: []}, build],
  };
  const copied = [];
  window.runtime = {ClipboardSetText: value => copied.push(value)};
  const host = document.createElement('div');
  const app = createApp(Report, {report});
  app.mount(host);
  t.after(() => app.unmount());

  const [first, second] = host.querySelectorAll('.readiness-copy');
  const button = row => row.querySelector('button');
  const status = row => row.querySelector('[role=status]').textContent;
  const click = async row => {button(row).click(); await new Promise(resolve => setImmediate(resolve));};
  assert.notEqual(button(first).getAttribute('aria-label'), button(second).getAttribute('aria-label'));
  await click(second);
  assert.equal(copied.length, 1);
  for (const field of [issueUrl, 'Registry: registry-a', 'Tag: ' + tag, report.checkedAt, report.platform, 'Overall issue scan: Incomplete',
    'Required fixes proven: 1 / 1', build.server.reference, serverDigest, build.agent.reference, agentDigest,
    prUrl, 'Server: included — Matched chart pin.', 'Agent: not applicable', 'Component image: ' + componentImage, 'Component platform digest: ' + componentDigest, build.matches[0].server.chartUrl]) {
    assert.ok(copied[0].includes(field), 'Missing ' + field);
  }
  assert.doesNotMatch(copied[0], /registry-b|Unrelated issue body/);
  assert.equal(status(second), 'Build evidence copied.');
  assert.equal(status(first), '');

  window.runtime.ClipboardSetText = () => false;
  await click(first);
  assert.match(status(first), /Could not copy.*desktop clipboard rejected/i);
  assert.equal(status(second), '');
  assert.equal(button(first).disabled, false);
  const fallback = first.closest('article').querySelector('textarea');
  assert.ok(fallback.hasAttribute('readonly'));
  assert.equal(fallback.value, buildReadinessEvidence(report, report.builds[0]));
  assert.equal(second.closest('article').querySelector('textarea'), null);

  window.runtime.ClipboardSetText = value => copied.push(value);
  await click(first);
  assert.equal(host.querySelector('textarea'), null);
  assert.equal(status(first), 'Build evidence copied.');
});

test('partial builds keep missing platform digests and comparisons distinct from registry lookup failures', () => {
  const brief = buildReadinessEvidence({}, {
    server: {reference: 'registry/rancher:head', found: true, digest: 'manifest-list'},
    agent: {reference: 'registry/agent:head', found: false, error: 'Registry timed out'},
    matches: [{pr: 'only-pr', server: {verdict: 'not_included'}}],
  });
  assert.match(brief, /Platform: Unavailable/);
  assert.match(brief, /Build availability: Unconfirmed/);
  assert.match(brief, /Platform digest: Unavailable\n  Registry digest: manifest-list/);
  assert.match(brief, /Lookup failed: Registry timed out/);
  assert.match(brief, /Server: not included\n  Agent: unknown/);
  assert.doesNotMatch(brief, /Image not found|undefined|null|0 \/ 0/);

  const absent = buildReadinessEvidence({}, {agent: {found: false, reference: 'registry/agent:head'}});
  assert.match(absent, /Server image: Reference unavailable\n  Image observation unavailable/);
  assert.match(absent, /Agent image: registry\/agent:head\n  Image not found/);
  assert.match(absent, /No PR comparisons recorded/);
});
