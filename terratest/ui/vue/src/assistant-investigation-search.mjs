import {requestMatchesIssue, requestMatchesFixes} from './assistant-fix-environment.mjs';

// Search the saved package snapshot, including the case definitions frozen into
// completed sessions. Drafts, private notes, attachments and log bodies are never indexed.
const stop = new Set(('a about again all an and any are as at be been by can case cases could current did do does ' +
  'evidence expected for from give had has have how i in into is issue it last latest me most my of on or our ' +
  'outcome outcomes package past plan previous recorded results saved session sessions show steps test tested tests ' +
  'that the their them there these this time to us verify was we were what which with would').split(' '));
const ignoreSecret = /-----BEGIN [^\n]*PRIVATE KEY-----|\b(?:authorization|password|passwd|token|secret|api[_ -]?key|client[_ -]?secret|access[_ -]?key(?:[_ -]?id)?)\s*[:=]\s*\S|\bbearer\s+\S|\b(?:gh[pousr]_|github_pat_|sk-|AKIA)[A-Za-z0-9_-]{12,}|https?:\/\/[^\s/]+@|[?&](?:sig|signature|x-amz-signature)=/i;
const validID = id => typeof id === 'string' && /^[a-zA-Z0-9_-]{1,96}$/.test(id);
const array = value => Array.isArray(value) ? value : [];
const outcomeSet = new Set(['passed','failed','blocked','skipped','not-run']);
const aliases = {failing:'failed', failures:'failed', failure:'failed', fail:'failed', pass:'passed', successful:'passed', checks:'check', checkboxes:'checkbox'};

function words(text) {
  return [...new Set((text.toLowerCase().match(/[\p{L}\p{N}]+/gu) || []).filter(word => !stop.has(word))
    .map(word => aliases[word] || (word.length > 4 && !word.endsWith('ss') ? word.replace(/s$/, '') : word)))];
}

function cleanField(value) {
  if (typeof value !== 'string' || ignoreSecret.test(value)) return '';
  return value.replace(/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/g,' ').replace(/\s+/g,' ').trim();
}

export function isInvestigationEvidenceQuestion(query) {
  return /\b(?:what (?:did we (?:test|observe|verify|check)|(?:was|were) (?:tested|observed)|(?:passed|failed)|(?:are|were) (?:the |our )?(?:steps|cases|results))|(?:test|case|session) (?:outcomes?|results?)|(?:last|previous|frozen|saved) (?:time|plan|cases?|session)|(?:this|our|the) (?:test plan|investigation)|expected (?:outcome|result)|(?:steps|cases) (?:verify|cover|check))\b/i.test(String(query || ''));
}

export function runtimeImageEvidenceLimit(query) {
  const text = String(query || '').toLowerCase();
  if (!/\b(?:image|digest|tag|build|sha256|head)\b/.test(text)) return '';
  // A request for test-writing guidance can legitimately match a case whose
  // expected result mentions an image. A question about actual runtime identity cannot.
  if (/\b(?:which|what) (?:saved )?(?:steps|cases|tests) (?:check|verify|cover|should)\b/.test(text)) return '';
  const actual = /\b(?:ran|was running|actually running|was deployed|was installed|was used|did (?:[^?!.]{0,80} )?(?:run|use|deploy|install|match)|runtime (?:image|digest)|deployed (?:image|digest))\b/.test(text);
  return actual ? 'The runtime image identity is unknown from saved case text and pass/fail outcomes. Open the completed session’s Frozen environment and check Container images & immutable IDs for the observed image and its timestamp.' : '';
}

function observedDate(value) {
  if (typeof value !== 'string' || !/^\d{4}-\d\d-\d\dT/.test(value) || value.startsWith('0001-')) return '';
  const time = Date.parse(value);
  return Number.isFinite(time) ? new Date(time).toISOString() : '';
}

function caseRecord(pkg, item, session, outcome) {
  if (!validID(item?.id)) return null;
  const title = cleanField(item.title).slice(0,240);
  const fields = [];
  function add(label, text) {
    const value = cleanField(text);
    if (value) fields.push({label,value,terms:new Set(words(value))});
  }
  add('Expected', item.expected);
  for (const [i, step] of array(item.steps).slice(0,100).entries()) {
    add('Step ' + (i+1), step?.instruction);
    add('Step ' + (i+1) + ' expected', step?.expected);
  }
  if (!title && !fields.length && !outcome) return null;
  const kind = session ? 'session' : 'plan';
  const source = ['Package ' + pkg.id, session ? 'completed session ' + session.id : 'saved plan', 'case ' + item.id];
  if (validID(pkg.revision)) source.push('package revision ' + pkg.revision);
  const observedAt = observedDate(session ? session.finishedAt : pkg.updatedAt);
  if (observedAt) source.push(observedAt);
  return {id:[pkg.id,kind,session?.id,item.id].filter(Boolean).join('/'), packageId:pkg.id,
    revision:validID(pkg.revision) ? pkg.revision : '', sessionId:session?.id || '', caseId:item.id, observedAt, kind,
    source:source.join(' / '), title:title || 'Untitled case', outcome, fields, titleTerms:new Set(words(title))};
}

const indexes = new WeakMap();
function records(pkg) {
  const cached = indexes.get(pkg);
  if (cached && cached.revision === pkg.revision && pkg.revision) return cached.rows;
  const rows = [];
  for (const item of array(pkg.cases).slice(0,250)) {
    const record = caseRecord(pkg,item,null,'');
    if (record) rows.push(record);
  }
  for (const session of array(pkg.sessions).slice(0,500)) {
    if (session?.status !== 'completed' || !validID(session.id)) continue;
    const results = new Map(array(session.results).filter(r=>r&&outcomeSet.has(r.outcome)).map(r=>[r.caseId,r.outcome]));
    for (const item of array(session.cases).slice(0,250)) {
      const record = caseRecord(pkg,item,session,results.get(item?.id) || '');
      if (record) rows.push(record);
    }
  }
  if (pkg.revision) indexes.set(pkg,{revision:pkg.revision,rows});
  return rows;
}

function snippet(value, terms) {
  if (value.length <= 240) return value;
  const text = value.toLowerCase();
  const at = terms.map(word=>text.indexOf(word)).filter(index=>index>=0).sort((a,b)=>a-b)[0] || 0;
  const begin = Math.max(0, at - 55);
  return (begin ? '…' : '') + value.slice(begin,begin+235).trim() + (begin+235<value.length ? '…' : '');
}

export function searchSavedInvestigation(pkg, query) {
  if (!validID(pkg?.id) || typeof query !== 'string' || !query.trim() || query.length>16000) return [];
  if (runtimeImageEvidenceLimit(query)) return [];
  const linkedFix = typeof pkg.fixUrl === 'string' ? [pkg.fixUrl] : [];
  if (!requestMatchesIssue(query,pkg.issueUrl) || !requestMatchesFixes(query,linkedFix)) return [];
  // Exact issue and PR references restrict the package; they are not case search terms.
  const text = query.toLowerCase().replace(/https:\/\/github\.com\/[\w.-]+\/[\w.-]+\/(?:issues|pull)\/\d+\/?|\b(?:pr|pull request)\s+(?:[\w.-]+\/[\w.-]+)?#?\d+\b|\b[\w.-]+\/[\w.-]+#\d+\b|\bissue\s*#?\s*\d+\b|(?:^|\s)#\d+\b/g,' ').slice(0,2000);
  const outcome = words(text).find(word=>outcomeSet.has(word)) || (/\bnot[- ]run\b/.test(text) ? 'not-run' : '');
  const latest = /\b(?:last time|latest|last (?:completed )?session|most recent)\b/.test(text);
  const historic = latest || !!outcome || /\b(?:did we|sessions?|frozen|observed|recorded results?|happened)\b/.test(text);
  const plan = /\b(?:current|saved|checkpoint|plan)\b/.test(text);
  const searchable = words(text).filter(word => !outcomeSet.has(word) && !['not','run','completed','checkpoint','recent','frozen','happened','observe','check','list','before','changed','change','summarize','describe','actually','specifically','around'].includes(word));
  if (!searchable.length && !isInvestigationEvidenceQuestion(text) && !outcome && !latest && !plan) return [];
  let latestSession;
  if (latest) {
    let latestDate = '';
    for (const session of array(pkg.sessions)) {
      const finished = session?.status === 'completed' && observedDate(session.finishedAt);
      if (finished && finished >= latestDate) {
        latestDate = finished;
        latestSession = session;
      }
    }
    if (!validID(latestSession?.id)) return [];
  }
  const ranked = [];
  for (const row of records(pkg)) {
    if (latestSession && row.sessionId !== latestSession.id) continue;
    if (historic && !plan && row.kind!=='session' || plan && !historic && row.kind!=='plan') continue;
    if (outcome && row.outcome!==outcome) continue;
    const matched = tokenSet => searchable.filter(word=>tokenSet.has(word)).length;
    const titleMatch = matched(row.titleTerms);
    const fields = row.fields.map((field,index)=>({field,index,score:matched(field.terms)})).sort((a,b)=>b.score-a.score || a.index-b.index);
    const top = fields[0]?.score || 0;
    if (searchable.length && !titleMatch && !top) continue;
    const lines=[];
    if (row.kind==='session') lines.push('Recorded outcome: ' + (row.outcome || 'unknown'));
    for (const {field} of fields.slice(0,2)) lines.push(field.label + ': ' + snippet(field.value,searchable));
    if (!lines.length) lines.push('Saved case title only.');
    const {fields:_fields,titleTerms:_titleTerms,outcome:_outcome,...hit}=row;
    hit.excerpt = lines.join('\n');
    ranked.push({hit,score:titleMatch*3+top*2});
  }
  return ranked.sort((a,b)=>b.score-a.score || (a.hit.kind===b.hit.kind ? b.hit.observedAt.localeCompare(a.hit.observedAt) : a.hit.kind==='plan' ? -1 : 1))
    .slice(0,4).map(result=>result.hit);
}

export function formatInvestigationEvidence(results) {
  return results.map(item=>item.source + '\n' + item.title + '\n' + item.excerpt).join('\n\n');
}
