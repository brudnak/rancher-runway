import catalog from '../../runway-capabilities.json' with {type:'json'};
import { activeOperations } from '../../static/control_panel_runs.js';

const registrySource = 'terratest/ui/runway-capabilities.json';
const {home, workspaces:workspaceTools} = catalog;
const tools = new Map([home, ...workspaceTools].map(tool => [tool.id, tool]));
const ignored = new Set('a about am an and are as at be by can could do does for from give how i in into is it me my of on or our runway should show some tell that the their them there these this to use using want we what when where which will with would you your'.split(' '));
const aliases = {writing:'write', written:'write', wrote:'write', authoring:'write', authored:'write', creating:'create', creation:'create', configuring:'configure', running:'run', testing:'test', finding:'find', repositories:'repo', repository:'repo', gha:'workflow', checks:'check', ready:'readiness'};

function terms(text) {
  const words = String(text).toLowerCase().match(/[a-z0-9]+/g) || [];
  return [...new Set(words.filter(word => !ignored.has(word)).map(word =>
    aliases[word] || (word.length > 3 && !word.endsWith('ss') ? word.replace(/s$/, '') : word)
  ))];
}

// A teammate repeating a saved investigation needs the portable package. Keep
// named destinations such as Git and private backup on their own search paths.
function guideQueryTerms(query) {
  const handoff = /\b(?:share|send|hand[ -]?off|give|move|carry|transfer|copy|replay|reproduce|rerun)\b/i;
  const record = /\b(?:investigations?|cases?|packages?|findings?|results?|sessions?|evidence)\b/i;
  const recipient = /\b(?:teammates?|team|colleagues?|coworkers?|testers?|someone else|computers?|machines?|laptops?)\b/i;
  const namedDestination = /\b(?:git|github|repo(?:sitory)?|archive|backups?|markdown)\b/i;
  if (handoff.test(query) && record.test(query) && recipient.test(query) && !namedDestination.test(query)) {
    return terms(query + ' export portable bundle');
  }
  return terms(query);
}

// The production build supplies excerpts from explicitly selected guide sections.
// Tool names, navigation targets and descriptions always come from Home's registry.
const guides = typeof __RUNWAY_ASSISTANT_GUIDES__ === 'undefined' ? [] : __RUNWAY_ASSISTANT_GUIDES__;
let searchIndex;

function buildIndex() {
  const cards = [...tools.values()].map(tool => ({
    title:tool.label, source:registrySource, workspace:tool.id, keywords:tool.keywords,
    passages:[tool.description],
  }));
  const frequency = new Map();
  const entries = [...cards, ...guides].filter(item => item.workspace === null || tools.has(item.workspace)).map(item => {
    const title = new Set(terms(item.title));
    const keywords = new Set(terms(item.keywords));
    const passages = item.passages.map(excerpt => new Set(terms(excerpt)));
    const all = new Set([...title, ...keywords, ...passages.flatMap(passage => [...passage])]);
    for (const word of all) frequency.set(word, 1 + (frequency.get(word) || 0));
    return {item, title, keywords, passages, all};
  });
  return {entries, frequency};
}

function result(item, excerpt) {
  return {title:item.title, excerpt, source:item.source, workspace:item.workspace, workspaceLabel:tools.get(item.workspace)?.label || 'Runway assistant'};
}

export function searchRunwayKnowledge(query, workspaceId = 'home', limit = 3) {
  const text = String(query || '').slice(0, 4000).trim();
  if (!text || !Number.isFinite(limit) || limit < 1) return [];
  const words = guideQueryTerms(text);
  const workspace = tools.get(workspaceId);
  if (/^(?:how (?:do i|can i) (?:get started|use runway)|getting started|help|what can runway do)[?.!]*$/i.test(text)) {
    const guide = guides.find(item => item.workspace === 'home');
    return [guide ? result(guide, guide.passages[0]) : result({title:home.label, source:registrySource, workspace:home.id}, home.description)];
  }
  if (workspace && /^(?:(?:what can i do|help|what is available)(?: here| in this workspace)|what does this workspace do)[?.!]*$/i.test(text)) {
    return [result({title:workspace.label, workspace:workspace.id, source:registrySource}, workspace.description)];
  }
  if (!words.length) return [];
  searchIndex ||= buildIndex();
  const {entries, frequency} = searchIndex;
  const weighted = words.map(word => [word, 1 + Math.log((entries.length + 1) / (1 + (frequency.get(word) || 0)))]);
  const unknownTerms = words.some(word => !frequency.has(word));
  const totalWeight = weighted.reduce((sum, [,weight]) => sum + weight, 0);
  const asksAboutPrivateNotes = words.includes('private') && words.includes('note');
  const providerNames = words.filter(word => word === 'aws' || word === 'linode');
  const matches = [];
  for (const {item, title, keywords, passages, all} of entries) {
    if (providerNames.length && !providerNames.some(word => all.has(word))) continue;
    const matched = weighted.filter(([word]) => all.has(word));
    // A generic verb and noun can match a completely different task. When
    // only one or two terms match, require most of the query's information.
    if (unknownTerms && matched.length <= 2 && matched.reduce((sum, [,weight]) => sum + weight, 0) < totalWeight * 0.6) continue;
    const coverage = matched.length / words.length;
    const base = weighted.reduce((score, [word, weight]) =>
      score + ((title.has(word) ? 2 : 0) + (keywords.has(word) ? 2 : 0)) * weight, 0);
    let best = 0, bestScore = -1, bestPassage = -1;
    for (const [i, passage] of passages.entries()) {
      const score = weighted.reduce((sum, [word, weight]) => sum + (passage.has(word) ? weight : 0), 0);
      bestScore = Math.max(bestScore, score);
      const passageScore = score + (asksAboutPrivateNotes && passage.has('private') && passage.has('note') ? totalWeight : 0);
      if (passageScore > bestPassage) { best = i; bestPassage = passageScore; }
    }
    if (!base && bestScore <= 0) continue;
    const guide = item.source !== registrySource;
    const label = item.title.toLowerCase(), phrase = text.toLowerCase();
    const nameMatch = phrase === label ? 30 : label.includes(' ') && phrase.includes(label) ? 15 : 0;
    const score = (base + bestScore * 2) * coverage ** 2 + (item.workspace === workspaceId ? 0.4 : 0) + (guide ? 2 : 0) + nameMatch;
    matches.push({score, answer:result(item, item.passages[best])});
  }
  const answers = [];
  for (const {answer} of matches.sort((a, b) => b.score - a.score)) {
    if (answers.some(existing => existing.workspace === answer.workspace && existing.title === answer.title)) continue;
    const documented = answer.source === registrySource && matches.find(match => match.answer.workspace === answer.workspace
      && match.answer.title === answer.title && match.answer.source !== registrySource);
    answers.push(documented ? documented.answer : answer);
    if (answers.length >= Math.min(5, Math.floor(limit))) break;
  }
  return answers;
}

function githubIssueSelection(workspaceId, issue) {
  if (!issue || issue.workspace !== workspaceId || !['packages','my-work'].includes(workspaceId)) return null;
  const githubLink = /^https:\/\/github\.com\/([a-z\d-]{1,39})\/([\w.-]{1,100})\/(issues|pull)\/([1-9]\d{0,14})\/?$/i;
  const match = githubLink.exec(issue.url);
  if (!match || match[3] !== 'issues' || ['.', '..'].includes(match[2])) return null;
  const selected = {url:match[0].replace(/\/$/, '')};
  const title = String(issue.title || '').replace(/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/g, ' ').replace(/\s+/g, ' ').trim();
  const credential = /(?:https?:\/\/[^\s/]+@|\b(?:password|secret|token|api[_ -]?key)\s*[:=]\s*\S|\bbearer\s+\S|\b(?:gh[pousr]_|github_pat_|sk-|AKIA)[A-Za-z0-9_-]{12,})/i;
  if (title && !credential.test(title)) selected.title = [...title].slice(0,240).join('');
  const fix = githubLink.exec(issue.fixUrl);
  if (fix?.[3] === 'pull' && !['.', '..'].includes(fix[2])) selected.pullRequest = fix[0].replace(/\/$/, '');
  return selected;
}

export function assistantWorkspaceSnapshot(workspaceId, state, currentIssue = null) {
  const workspace = tools.get(workspaceId);
  const snapshot = {workspace:workspace?.label || 'Unknown'};
  const selected = githubIssueSelection(workspaceId, currentIssue);
  if (selected) snapshot.issue = selected;
  if (Array.isArray(state?.workspace?.runs)) snapshot.recordedRuns = state.workspace.runs.length;
  if (Array.isArray(state?.clusters?.items)) snapshot.listedClusters = state.clusters.items.length;
  if (Array.isArray(state?.runOperations) || typeof state?.setup?.running === 'boolean') {
    snapshot.activeCloudOperations = activeOperations(state).length;
  }
  if (typeof state?.workspace?.canStartIsolatedRun === 'boolean') {
    snapshot.canStartIsolatedRun = state.workspace.canStartIsolatedRun;
  }
  return snapshot;
}

const metrics = [
  ['recordedRuns', 'Recorded runs'],
  ['listedClusters', 'Listed clusters'],
  ['activeCloudOperations', 'Active cloud operations'],
  ['canStartIsolatedRun', 'Can start an isolated run'],
];

export function localWorkspaceAnswer(query, snapshot) {
  const text = String(query || '').trim().toLowerCase();
  if (/^(?:(?:which|what) (?:github )?issue (?:is (?:open|selected|this)|am i (?:viewing|looking at))|(?:summari[sz]e|describe|show me) (?:this issue|the (?:current|selected|open) issue|the issue i(?:'m|’m| am) (?:viewing|looking at)))[?.!]*$/.test(text)) {
    if (!snapshot.issue) return 'Open an issue in My Work or an Issue Package linked to a GitHub issue.';
    const {url, title, pullRequest} = snapshot.issue;
    return [title, url, pullRequest && 'Linked pull request: ' + pullRequest].filter(Boolean).join('\n');
  }
  if (/^(?:where am i|(?:what|which) (?:page|workspace|screen)(?: am i (?:in|on)| is (?:open|this)))[?.!]*$/.test(text)) {
    return 'Current workspace: ' + snapshot.workspace + '.';
  }
  if (!/^(?:how many|(?:show |give me )?(?:the )?(?:number|count) of)\b/.test(text)) return '';
  // Answer only unqualified counts supported by this snapshot. Historical,
  // filtered or named-resource queries need different evidence.
  const noun = text.replace(/^(?:how many|(?:show |give me )?(?:the )?(?:number|count) of)\s+/, '')
    .replace(/(?: (?:do (?:i|we) have|are there|are listed|are recorded))?[?.!]*$/, '');
  const metric = /^(?:recorded |saved )?runs?$/.test(noun) ? metrics[0]
    : /^(?:listed )?clusters?$/.test(noun) ? metrics[1]
    : /^(?:active |running )(?:cloud )?operations?$/.test(noun) ? metrics[2] : null;
  if (!metric) return '';
  return Object.hasOwn(snapshot, metric[0]) ? metric[1] + ': ' + snapshot[metric[0]] + '.'
    : metric[1] + ' have not loaded in this window.';
}

export function formatAssistantContext(snapshot, results = []) {
  const lines = ['Current Runway workspace: ' + snapshot.workspace];
  const current = [...tools.values()].find(tool => tool.label === snapshot.workspace);
  if (current) lines.push('Workspace purpose: ' + current.description);
  if (snapshot.issue) {
    lines.push('Selected GitHub issue: ' + snapshot.issue.url);
    if (snapshot.issue.title) lines.push('Issue title: ' + snapshot.issue.title);
    if (snapshot.issue.pullRequest) lines.push('Linked pull request: ' + snapshot.issue.pullRequest);
    lines.push('The available issue information is limited to its title and links.');
  }
  for (const [key,label] of metrics) {
    if (Object.hasOwn(snapshot, key)) lines.push(label + ': ' + snapshot[key]);
  }
  for (const item of results.slice(0, 5)) {
    lines.push('', item.workspaceLabel + ' / ' + item.title + ' (' + item.source + ')', item.excerpt);
  }
  return lines.join('\n');
}
