import {sameWorkScope} from './release-trackers.mjs';

export const homeLayouts = [
  {id:'continue',title:'Continue working',description:'Pick up recent issue packages and return to your last workspace. Your readiness briefing stays close by.',icon:'undo'},
  {id:'ready',title:'Ready to test',description:'Lead with verified fixes, workflow status, and issues that need test plans. Recent work is one step away.',icon:'check'},
];
export const normalizeHomeLayout = value => homeLayouts.some(item=>item.id===value)?value:'continue';

const issueKey = url => String(url).trim().replace(/\/$/, '').toLowerCase();

export function homeBriefing(report, snapshot) {
  const matches = report && snapshot && (report.trackerId || snapshot.trackerId
    ? report.trackerId === snapshot.trackerId
    : sameWorkScope(report.config, snapshot.config));
  const excluded = new Set();
  if (!matches) return {available: false, entries: [], excluded, green: 0, builds: 0};

  const current = new Map((snapshot.issues || []).map(issue => [issueKey(issue.html_url), issue]));
  const entries = [];
  for (const entry of report.entries || []) {
    const issue = current.get(issueKey(entry.issueUrl));
    if (!issue || issue.state === 'closed') continue;
    if ((issue.labels || []).some(label => label.name?.trim().toLowerCase() === 'qa/none')) continue;
    const changed = Date.parse(issue.updated_at) > Date.parse(report.startedAt);
    if ((entry.closed || entry.qaNone) && !changed) excluded.add(issue.html_url);
    else entries.push({...entry, changed});
  }
  const proven = entries.filter(entry => !entry.changed && entry.verdict === 'ready');
  return {available: true, entries, excluded, green: proven.filter(entry => entry.workflow?.greenLight === true).length, builds: proven.length};
}

const verdictLabels = {
  ready: 'Build available · confirm workflow',
  awaiting_build: 'Waiting for a matching build',
  in_progress: 'Fix PR still open',
  unmerged_closed: 'Fix PR closed without merging',
  no_prs: 'No linked PR found',
  review_links: 'Review linked PRs',
  unknown: 'More evidence needed',
};

export function homeIssuePreview(rows, briefing) {
  const observations = new Map(briefing.entries.map(entry => [issueKey(entry.issueUrl), entry]));
  const items = [];
  for (const {issue, closed, qaNone} of rows) {
    if (closed || qaNone) continue;
    const key = issueKey(issue.html_url);
    const entry = observations.get(key);
    const build = !entry?.changed && entry?.verdict === 'ready';
    const green = build && entry.workflow?.greenLight === true;
    let label = 'Not scanned yet';
    if (green) label = 'Ready for QA';
    else if (entry?.changed) label = 'Updated since scan';
    else if (entry) label = verdictLabels[entry.verdict] || (entry.verdict === 'pending' ? 'Awaiting check' : 'More evidence needed');
    items.push({issue, label, green, build});
  }
  return items.sort((a, b) => Number(b.green) - Number(a.green) || Number(b.build) - Number(a.build)).slice(0, 3);
}
