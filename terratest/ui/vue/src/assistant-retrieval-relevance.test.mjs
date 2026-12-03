import assert from 'node:assert/strict';
import test from 'node:test';
import {buildAssistantGuides} from '../assistant-guide-build.mjs';
import {runtimeImageEvidenceLimit, searchSavedInvestigation} from './assistant-investigation-search.mjs';

globalThis.__RUNWAY_ASSISTANT_GUIDES__ = buildAssistantGuides();
const {searchRunwayKnowledge} = await import('./assistant-knowledge.mjs');

test('guide retrieval connects sharing language to a portable investigation and preserves explicit destinations', () => {
  const portable = 'docs/issue-packages.md#reports-and-portable-bundles';
  for (const question of [
    'Can I carry the results across machines?',
    'How can someone else replay the investigation on their laptop?',
    'How can I send a teammate my saved investigation without my private notes?',
  ]) {
    const [hit] = searchRunwayKnowledge(question, 'packages');
    assert.equal(hit?.source, portable, question);
    assert.match(hit.excerpt, /export|portable bundle|Markdown report/i);
    if (question.includes('private notes')) assert.match(hit.excerpt, /private package notes are excluded/i);
  }
  const [backup] = searchRunwayKnowledge('How do I restore a private backup?', 'packages');
  assert.equal(backup?.source, 'docs/issue-packages.md#optional-private-github-archive');
  assert.deepEqual(searchRunwayKnowledge('What charts should I install on my bicycle?', 'packages'), []);
});

test('public build and workflow instructions retain their evidence and network limits', () => {
  const [build] = searchRunwayKnowledge('Does a mutable head tag prove the fix was running during my last test?', 'pr-builds');
  assert.equal(build?.source, 'docs/desktop-guide.md#pr-image-check');
  assert.match(build.excerpt, /mutable.*re-check/i);
  const [workflow] = searchRunwayKnowledge('Can a private runner reach my Rancher when I launch the workflow from GitHub?', 'tests');
  assert.equal(workflow?.source, 'docs/test-lab.md#browse-existing-repository-workflows');
  assert.match(workflow.excerpt, /network access and credentials/);
});

test('qualifying a question by issue selects only that issue’s last completed observation', () => {
  const issueUrl = 'https://github.com/rancher/rancher/issues/42';
  const frozen = {id:'chart', title:'Check chart refresh', expected:'A refreshed chart', steps:[]};
  const session = (id, day, status) => ({id, status, finishedAt:`2026-11-${day}T00:00:00Z`, cases:[frozen],
    results:[{caseId:'chart', outcome:'blocked', notes:'private observation canary'}],
    environment:{images:['rancher/rancher:v2.16-head']}, evidence:[{name:'private attachment canary'}]});
  const pkg = {id:'package-a', revision:'revision-4', issueUrl, notes:'private package canary',
    cases:[{...frozen, title:'Later edited case title'}], sessions:[
      session('active','13','active'), session('prior','10','completed'), session('last','12','completed'),
    ]};
  for (const qualifier of ['rancher/rancher#42', issueUrl, 'issue #42']) {
    const hits = searchSavedInvestigation(pkg, 'What did we test for ' + qualifier + ' last time?');
    assert.deepEqual(hits.map(item => [item.sessionId, item.title]), [['last', 'Check chart refresh']]);
    assert.match(hits[0].excerpt, /Recorded outcome: blocked/);
    assert.doesNotMatch(JSON.stringify(hits), /private .*? canary|Later edited case title/);
  }
  for (const qualifier of ['rancher/webhook#42', 'https://github.com/rancher/other/issues/42', 'issue #421']) {
    const query = 'What did we test for chart refresh in ' + qualifier + ' last time?';
    assert.deepEqual(searchSavedInvestigation(pkg, query), [], qualifier);
  }
});

test('a passing case expecting a mutable head tag cannot answer which image actually ran', () => {
  const planned = {id:'refresh', title:'Refresh chart index', expected:'Deploy succeeds on rancher/rancher:head'};
  const pkg = {id:'package-b', cases:[planned], sessions:[{id:'completed', status:'completed',
    finishedAt:'2026-11-12T00:00:00Z', cases:[planned], results:[{caseId:'refresh', outcome:'passed'}],
    environment:{images:['rancher/rancher:head']}}]};
  for (const question of [
    'Which immutable digest ran during my last chart test?',
    'Did the chart test run on the new head image?',
  ]) {
    assert.deepEqual(searchSavedInvestigation(pkg, question), []);
    assert.match(runtimeImageEvidenceLimit(question), /unknown.*[Ff]rozen environment/);
  }
  assert.equal(runtimeImageEvidenceLimit('Which steps verify the head image?'), '');
  assert.ok(searchSavedInvestigation(pkg, 'Which steps verify the head image?').length);
});
