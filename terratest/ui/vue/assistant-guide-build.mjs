import { readFileSync } from 'node:fs';

// Only these shipped guide sections can become assistant context. The build
// reads the repository docs; the browser never scans a user's workspace.
const selectedGuides = {
  'assistant': [
    [null, 'Use Runway from your own AI', 'connect AI MCP client Codex Claude VS Code discover connection commands configuration local desktop'],
  ],
  'desktop-guide': [
    ['home', 'Desktop Workflow', 'navigation jump find tool'],
    ['setup', 'What The App Builds', 'topologies environments deployment'],
    ['runs', 'Run Slots And Cleanup', 'run slots provisioning logs stop'],
    ['aws', 'Cleaning up leftover AWS resources', 'inventory orphaned resources'],
    ['images', 'Image Lookup', 'find build tag digest platform manifest'],
    ['pr-builds', 'PR Image Check', 'which build contains pull request commit fix'],
    ['helm', 'Helm Lab', 'configure chart values'],
    ['issues', 'Issue Radar', 'triage milestone issues ownership'],
    ['k3d', 'K3D Lab', 'create local kubernetes cluster'],
    ['steve', 'Steve Lab', 'local steve API'],
    ['cache', 'Cache Lab', 'capture compare SQL cache snapshots'],
  ],
  'advanced-usage': [
    ['setup', 'Rancher system chart preflight and readiness', 'stale webhook turtles fleet assets build compatibility'],
    ['setup', 'Configured Linode Downstreams', 'create downstream cluster Linode'],
  ],
  'issue-packages': [
    ['packages', 'Plan, record, preserve', 'write test case steps expected outcome save edit draft author'],
    ['packages', 'Validate against a baseline', 'frozen reproduction reproduce compare session finding'],
    ['packages', 'Reports and portable bundles', 'export import portable JSON zip report share bundle private notes outcomes sessions findings'],
    ['packages', 'Optional private GitHub archive', 'restore private backup archive'],
    ['packages', 'Link a case to Test Lab', 'link saved automated test plan'],
    ['history', 'Cluster history and evidence', 'retained history evidence'],
  ],
  'issue-readiness': [
    ['my-work', 'Daily My Work briefing', 'readiness briefing which issues can I test build'],
    ['pr-builds', 'Build evidence', 'image digest pair server agent fix'],
  ],
  'my-work': [['my-work', 'Release trackers', 'release tracker dates milestone plan import calendar']],
  'test-lab': [
    ['tests', 'Local workflow', 'run local tests suites test lab selections'],
    ['tests', 'Connected cluster history', 'compare test results baseline run pass fail cluster target selectors'],
    ['tests', 'Configuration preflight', 'cattle config required suite'],
    ['tests', 'One-time GitHub App registration', 'connect link GitHub Actions private repository sign in'],
    ['tests', 'Browse existing repository workflows', 'GitHub Actions GHA workflow manual dispatch trigger private repository runner'],
  ],
  'aws-cost-history': [['destroy', 'Costs & local data', 'cost estimate teardown billing history']],
};

function excerpt(text) {
  if (text.length <= 500) return text;
  const cropped = text.slice(0, 499);
  const sentence = [...cropped.matchAll(/[.!?](?=\s)/g)].at(-1);
  if (sentence?.index >= 100) return cropped.slice(0, sentence.index + 1);
  return cropped.slice(0, cropped.lastIndexOf(' ')).trimEnd() + '…';
}

function sectionPassages(body, keywords) {
  const passages = body.replace(/^```[^\n]*\n[\s\S]*?^```.*$/gm, '')
    .split(/\n\s*\n|\n(?=\d+\. |[-*] )/)
    .map(paragraph => paragraph.trim()
      .replace(/^[-*]\s+|^\d+\.\s+/, '')
      .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
      .replace(/\*\*|`/g, '').replace(/\s+/g, ' '))
    .filter(paragraph => paragraph.length > 30 && !paragraph.startsWith('|'));
  // Long sections cover several different workflows. Include the introduction
  // and the passages that actually describe this topic, even late in a guide.
  const words = keywords.toLowerCase().split(' ');
  const ranked = passages.map((passage, index) => ({index,
    score:words.filter(word => passage.toLowerCase().includes(word)).length,
  })).sort((a, b) => b.score - a.score);
  const keep = new Set([0, 1, ...ranked.slice(0, 5).map(item => item.index)]);
  return passages.filter((_, index) => keep.has(index)).map(excerpt);
}

export function buildAssistantGuides() {
  const guides = [];
  for (const [filename, topics] of Object.entries(selectedGuides)) {
    const source = 'docs/' + filename + '.md';
    const document = readFileSync(new URL('../../../' + source, import.meta.url), 'utf8');
    const headings = [...document.matchAll(/^#{1,3} (.+)$/gm)];
    for (const [workspace, title, keywords] of topics) {
      const index = headings.findIndex(heading => heading[1] === title);
      if (index < 0) throw new Error('Missing Runway guide section: ' + source + ' / ' + title);
      const heading = headings[index];
      const body = document.slice(heading.index + heading[0].length, headings[index + 1]?.index);
      const passages = sectionPassages(body, keywords);
      if (!passages.length) throw new Error('Empty Runway guide section: ' + source + ' / ' + title);
      const anchor = title.toLowerCase().replace(/[^\w -]/g, '').replace(/ /g, '-');
      guides.push({ workspace, title, source: source + '#' + anchor, keywords, passages });
    }
  }
  return guides;
}
