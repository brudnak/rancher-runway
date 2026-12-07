import assert from 'node:assert/strict';
import test from 'node:test';
import { buildAssistantGuides } from '../assistant-guide-build.mjs';
import { workspaceTools } from './home-workspace.mjs';

globalThis.__RUNWAY_ASSISTANT_GUIDES__ = buildAssistantGuides();
const {searchRunwayKnowledge, assistantWorkspaceSnapshot, formatAssistantContext, localWorkspaceAnswer} =
  await import('./assistant-knowledge.mjs');

test('local answers identify the corresponding shipped passage and navigable workspace', () => {
  const examples = [
    ['How do I write a test case?', 'packages', 'docs/issue-packages.md#plan-record-preserve', /case/i],
    ['How do I export a portable bundle?', 'packages', 'docs/issue-packages.md#reports-and-portable-bundles', /export.*bundle/i],
    ['How do I browse GitHub Actions workflows?', 'tests', 'docs/test-lab.md#browse-existing-repository-workflows', /Browse workflows/],
    ['Which build includes my PR?', 'pr-builds', 'docs/desktop-guide.md#pr-image-check', /digest|commit|pull request/i],
    ['How do I get started?', 'home', 'docs/desktop-guide.md#desktop-workflow', /Home|AI connections/],
    ['How do I connect my local MCP client?', null, 'docs/assistant.md#use-runway-from-your-own-ai', /MCP|client|Codex/i],
  ];
  for (const [question, workspace, source, detail] of examples) {
    const answer = searchRunwayKnowledge(question, 'home')[0];
    assert.equal(answer?.workspace, workspace, question);
    assert.equal(answer.source, source);
    assert.match(answer.excerpt, detail);
  }
  assert.equal(searchRunwayKnowledge('Clean up Linode resources')[0].workspace, 'linode');
  assert.deepEqual(searchRunwayKnowledge('chocolate croissant recipe', 'packages'), []);
  assert.deepEqual(searchRunwayKnowledge('', 'setup'), []);
  assert.deepEqual(searchRunwayKnowledge('Which build?', 'setup', 0), []);
});

test('all catalogued tools have local help and help-here resolves only known workspaces', () => {
  for (const tool of workspaceTools) {
    assert.equal(searchRunwayKnowledge(tool.label)[0].workspace, tool.id, tool.label);
    const [answer] = searchRunwayKnowledge('What can I do here?', tool.id);
    assert.equal(answer.workspaceLabel, tool.label);
    assert.equal(answer.excerpt, tool.description);
  }
  assert.deepEqual(searchRunwayKnowledge('What can I do here?', 'https://invalid'), []);
});

test('shared workspace text uses allowlisted counts and omits identities, paths, and log contents', () => {
  const state = {
    panel:{sessionId:'sensitive-id', repoRoot:'/sensitive-path'},
    workspace:{runs:[{name:'private-name', logs:'secret'}], canStartIsolatedRun:false},
    clusters:{items:[{url:'https://sensitive.example'}]}, runOperations:[
      {operation:'setup', runId:'secret', running:true}, {operation:'cleanup', running:false},
    ], other:{apiKey:'fake-private-field'},
  };
  const snapshot = assistantWorkspaceSnapshot('packages', state);
  assert.deepEqual(snapshot, {workspace:'Issue Packages', recordedRuns:1, listedClusters:1, activeCloudOperations:1, canStartIsolatedRun:false});
  const references = searchRunwayKnowledge('write a test case', 'packages', 1);
  assert.equal(formatAssistantContext(snapshot, references),
    'Current Runway workspace: Issue Packages\nWorkspace purpose: Organize test plans, sessions, and evidence.\nRecorded runs: 1\nListed clusters: 1\nActive cloud operations: 1\nCan start an isolated run: false\n\n' +
    'Issue Packages / ' + references[0].title + ' (' + references[0].source + ')\n' + references[0].excerpt);
  assert.doesNotMatch(formatAssistantContext(snapshot, references), /sensitive|private-name|fake-private-field|secret/);
  assert.deepEqual(assistantWorkspaceSnapshot('/unknown/private-id', {}), {workspace:'Unknown'});
});

test('offline answers describe observed counts and preserve unknown or filtered facts', () => {
  const empty = assistantWorkspaceSnapshot('home', {});
  assert.equal(localWorkspaceAnswer('How many clusters do we have?', empty), 'Listed clusters have not loaded in this window.');
  const observed = assistantWorkspaceSnapshot('runs', {workspace:{runs:[]}, clusters:{items:[]}, runOperations:[]});
  assert.equal(localWorkspaceAnswer('How many runs are recorded?', observed), 'Recorded runs: 0.');
  assert.equal(localWorkspaceAnswer('How many active cloud operations are there?', observed), 'Active cloud operations: 0.');
  assert.equal(localWorkspaceAnswer('Where am I?', observed), 'Current workspace: Runs.');
  assert.equal(localWorkspaceAnswer('How many runs failed?', observed), '');
  assert.equal(localWorkspaceAnswer('How many clusters are there in production?', observed), '');
});

test('the selected issue is a bounded title and canonical GitHub links from the active workspace', () => {
  const issue = {workspace:'packages',url:'https://github.com/rancher/rancher/issues/123/',title:'Fix\n\u202edeserializer 🙂',fixUrl:'https://github.com/rancher/steve/pull/45/', notes:'private'};
  const get = fields => assistantWorkspaceSnapshot('packages', {}, {...issue, ...fields}).issue;
  assert.deepEqual(get({}), {url:'https://github.com/rancher/rancher/issues/123',title:'Fix deserializer 🙂',pullRequest:'https://github.com/rancher/steve/pull/45'});
  assert.equal([...get({title:'🙂'.repeat(300)}).title].length, 240);
  assert.equal(get({title:'token=fixture-private-value'}).title, undefined);
  assert.equal(get({workspace:'my-work'}), undefined);
  for (const invalid of ['https://github.com/org/repo/issues/3?q=private','https://github.com/org/../issues/3','https://user:pass@github.com/org/repo/issues/2','https://other.example/org/repo/issues/3']) assert.equal(get({url:invalid}), undefined);
  assert.equal(get({fixUrl:'https://github.com/org/repo/issues/456'}).pullRequest, undefined);
  const snapshot = {workspace:'Issue Packages',issue:get({})};
  assert.match(localWorkspaceAnswer('Which issue is open?', snapshot), /Fix deserializer/);
  assert.match(localWorkspaceAnswer('Summarize the issue I’m looking at', snapshot), /rancher\/steve\/pull\/45/);
  assert.match(localWorkspaceAnswer('Which issue is open?', {workspace:'Home'}), /Open an issue/);
  assert.match(formatAssistantContext(snapshot), /limited to its title and links/);
  assert.doesNotMatch(formatAssistantContext(snapshot), /private/);
});
