const issueAddress = /https:\/\/github\.com\/([\w.-]+\/[\w.-]+)\/issues\/(\d+)/gi;
const pullAddress = /https:\/\/github\.com\/([\w.-]+\/[\w.-]+)\/pull\/(\d+)/gi;
const shorthand = /\b([\w.-]+\/[\w.-]+)#(\d+)\b/gi;

export function isFixEnvironmentRequest(text = '') {
  const question = text.toLowerCase().replaceAll('’', "'").trim();
  if (/^(?:why\b|how (?:do|can|should|would) (?:i|we)\b|(?:please )?(?:explain|show me how|tell me how)\b)/.test(question)) return false;
  if (/\b(?:never|avoid|don'?t|do not)\s+(?:want (?:you )?to\s+)?(?:spin|stand|start|create|launch|deploy|provision|run|build|bring|set|prepare|find)\b/.test(question)) return false;
  return /\b(?:spin\s+(?:(?:me|us)\s+)?up|start|create|prepare|(?:bring|stand|set)\s+up|provision|launch|deploy|find|run|build\s+(?:(?:me|us)\s+)?(?:an?|the|this)\b)\b/.test(question)
    && /\b(?:envs?|environments?|rancher|cluster|installation|build|ha)\b/.test(question)
    && /\b(?:fix(?:es|ed)?|issue|bug|patch|pull request|pr|ticket)\b|#\d+/.test(question);
}

export function requestMatchesIssue(question, url) {
  const link = String(url).replace(/\/$/, '').toLowerCase();
  let text = String(question || '');
  for (const match of text.matchAll(issueAddress)) {
    if (match[0].toLowerCase() !== link) return false;
  }
  // Pull request numbers belong to the fix, not the selected issue.
  text = text.replace(/\b(?:pr|pull request)\s+(?:[\w.-]+\/[\w.-]+)?#?\d+\b/gi, '');
  for (const match of text.matchAll(shorthand)) {
    if ('https://github.com/' + match[1].toLowerCase() + '/issues/' + match[2] !== link) return false;
  }
  return [...text.matchAll(/(?:\bissue\s*#?\s*|(?:^|\s)#)(\d+)\b/gi)].every(match => link.endsWith('/' + match[1]));
}

export function requestMatchesFixes(question, prs) {
  const urls = prs.map(url => url.toLowerCase().replace(/\/$/, ''));
  const text = String(question || '');
  for (const match of text.matchAll(pullAddress)) {
    if (!urls.includes(match[0].toLowerCase())) return false;
  }
  for (const match of text.matchAll(/\b(?:pr|pull request)\s+([\w.-]+\/[\w.-]+)?#?(\d+)\b/gi)) {
    const suffix = (match[1] ? '/' + match[1].toLowerCase() : '') + '/pull/' + match[2];
    if (!urls.some(url => url.endsWith(suffix))) return false;
  }
  return true;
}

const allowedRegistries = ['stgregistry.suse.com', 'registry.suse.com', 'registry.rancher.com', 'docker.io'];
const digestPattern = /^sha256:[0-9a-f]{64}$/;
function pin(image, registry, repositoryPattern, tag) {
  if (!image?.found || image.error || image.platform !== 'linux/amd64' || !digestPattern.test(image.platformDigest || '')) return '';
  const expected = image.reference?.split('/');
  if (expected?.length !== 3 || expected[0] !== registry || expected[1] !== 'rancher') return '';
  const [repository, foundTag] = expected[2].split(':');
  if (!repositoryPattern.test(repository) || foundTag !== tag || expected[2] !== repository + ':' + tag) return '';
  return image.reference + '@' + image.platformDigest;
}

export function verifiedIssueBuilds(report, issue) {
  const clean = url => String(url || '').replace(/\/$/, '').toLowerCase();
  if (!issue?.url || clean(report?.issue?.html_url) !== clean(issue.url) || !report.linksComplete || !report.prsComplete || report.verdict !== 'ready' || report.platform !== 'linux/amd64') return [];
  const result = [], used = new Set();
  for (const build of report.builds || []) {
    if (!build.ready || !(build.requiredFixes > 0) || build.requiredFixes !== build.includedFixes || (report.targetLine && build.line !== report.targetLine)) continue;
    if (!allowedRegistries.includes(build.registry) || !/^[\w][\w.-]{0,127}$/.test(build.tag || '')) continue;
    const prs = build.provenFixPRs || [];
    const proof = new Set(prs.map(clean));
    if (proof.size !== build.requiredFixes || prs.length !== proof.size) continue;
    const qualified = (build.matches || []).filter(match => {
      if (!proof.has(clean(match.pr)) || match.server?.verdict !== 'included') return false;
      const pr = report.prs?.find(item => clean(item.pull?.url) === clean(match.pr));
      return pr && !pr.error && pr.pull.merged && (match.agent?.verdict === 'included' || (pr.pull.repository?.toLowerCase() === 'rancher/webhook' && match.agent?.verdict === 'not_applicable'));
    }).map(match => match.pr);
    const checked = new Set(qualified.map(clean));
    if (checked.size !== proof.size || (issue.fixUrl && !checked.has(clean(issue.fixUrl)))) continue;
    const server = pin(build.server, build.registry, /^rancher(?:-server)?$/, build.tag);
    const agent = pin(build.agent, build.registry, /^rancher-agent$/, build.tag);
    if (!server || !agent || used.has(server + ' ' + agent)) continue;
    used.add(server + ' ' + agent);
    result.push({server, agent, tag:build.tag, registry:build.registry, prs, checkedAt:report.checkedAt});
  }
  return result;
}

export function issueSetupRequest(action, values = {}) {
  const event = new CustomEvent('runway:issue-environment', {detail:{action, ...values}});
  document.getElementById('interactiveSetupRoot')?.dispatchEvent(event);
  return event.detail.result || {error:'The Setup editor is unavailable. Open Setup, then return to this issue.'};
}
