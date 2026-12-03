import { activeOperations } from "../../static/control_panel_runs.js";
import catalog from '../../runway-capabilities.json' with { type: 'json' };

// Home and assistant clients discover the same workspaces.
export const workspaceTools = catalog.workspaces;

export const toolGroups = [
  { id: 'operate', title: 'Deploy & operate', description: 'From a reviewed plan to a running environment.' },
  { id: 'investigate', title: 'Investigate & prepare', description: 'Understand the change before you test it.' },
  { id: 'local', title: 'Your local workspace', description: 'Fast experiments and a workspace that fits you.' },
];

export const guidedPaths = [
  { id: 'issue', label: 'Validate an issue', icon: 'folder', description: 'Follow an issue from discovery and assignment through test preparation, reproduction, validation, and closure.', steps: [
    { tab: 'my-work', title: 'Bring in your work', detail: 'Pull a milestone for yourself or prepare unassigned issues. Missing issue packages get a starter in a milestone bucket.' },
    { tab: 'packages', title: 'Plan & preserve', detail: 'Write manual cases, record sessions against known versions, and attach existing lab evidence.' },
    { tab: 'packages', title: 'Report & share', detail: 'Preview a Markdown report, export a portable bundle, or back up to your private GitHub repository.' },
  ] },
  { id: 'deploy', label: 'Deploy Rancher', icon: 'globe', description: 'Plan the environment, follow the run, then connect to the cluster.', steps: [
    { tab: 'setup', title: 'Choose & review', detail: 'Select a topology and version. Resolve the plan and approve it in Setup.' },
    { tab: 'runs', title: 'Follow the run', detail: 'Watch the operation and its logs while infrastructure comes online.' },
    { tab: 'clusters', title: 'Connect & test', detail: 'Open Rancher or use the recorded kubeconfig when the cluster is ready.' },
  ] },
  { id: 'change', label: 'Test a change', icon: 'branch', description: 'Build a chain of evidence from the PR to a release you can test.', steps: [
    { tab: 'pr-builds', title: 'Find the evidence', detail: 'Check which published images declare the PR commit in their ancestry.' },
    { tab: 'images', title: 'Inspect the build', detail: 'Use Inspect server in the PR result to carry its exact digest into Image Lookup.' },
    { tab: 'helm', title: 'Prepare the release', detail: 'Choose chart values, then review and export your Helm command. Nothing executes here.' },
  ] },
  { id: 'local', label: 'Experiment locally', icon: 'flask', description: 'Choose the lab that fits the question. Each creates its own local environment.', steps: [
    { tab: 'k3d', title: 'Need Kubernetes?', detail: 'Launch a K3s cluster in Docker for a small, reusable Kubernetes environment.' },
    { tab: 'steve', title: 'Need the Steve API?', detail: 'Go straight to Steve Lab. It creates its own k3d cluster; no K3D Lab setup is needed.' },
    { tab: 'images', title: 'Need a specific build?', detail: 'Find and inspect the exact image for your test without starting another environment.' },
  ] },
];

export function workspaceTool(tab) { return workspaceTools.find(tool => tool.id === tab); }
export function resumableTab(tab) { if(tab==='settings')return ''; return workspaceTool(tab === 'lifecycle' ? 'runs' : tab)?.id || ''; }
export function filterWorkspaceTools(query) {
  const words = String(query || '').toLowerCase().trim().split(/\s+/).filter(Boolean);
  return workspaceTools.filter(tool => words.every(word => `${tool.label} ${tool.description} ${tool.keywords} ${tool.kind}`.toLowerCase().includes(word)));
}
const rows = value => Array.isArray(value) ? value : [];
const activeCloudKeys = [
  ['awsCleanup', 'AWS cleanup', 'aws'], ['cleanupBatch', 'Run cleanup', 'destroy'],
  ['setup', 'AWS provisioning', 'runs'], ['linodeSetup', 'Linode provisioning', 'runs'],
  ['readiness', 'Readiness checks', 'runs'], ['downstream', 'Downstream provisioning', 'runs'],
  ['cleanup', 'Run cleanup', 'destroy'], ['linodeCleanup', 'Linode cleanup', 'destroy'],
];
export function homeSnapshot(state = {}, { bootPending = false, error = '' } = {}) {
  state ||= {};
  const cloud = activeOperations(state).map(([key, fallbackLabel, operation]) => {
    const [, label, tab] = activeCloudKeys.find(([name]) => name === key) || [key, fallbackLabel, 'runs'];
    return { id: `${key}:${operation.runId || ''}`, operation: key, label, tab, runId: operation.runId || '' };
  });
  const k3d = rows(state.k3d?.clusters).filter(item => ['creating', 'running'].includes(item.status)).length;
  const steve = rows(state.steve?.runs).filter(item => ['starting', 'running', 'serving'].includes(item.status)).length;
  const localBusy = Boolean(state.k3d?.operation?.running || state.steve?.operation?.running);
  const runs = rows(state.workspace?.runs).length;
  const provisioning = cloud.some(item => ['setup', 'linodeSetup', 'downstream'].includes(item.operation));
  const status = error ? { tone: 'warning', label: bootPending ? 'Status unavailable' : 'Last known status', title: 'Let’s refresh the picture.', detail: bootPending ? 'The startup check did not finish. You can explore the tools while Setup waits for a fresh safety check.' : 'The last refresh failed. Activity below may have changed; refresh before acting.', action: 'runs', actionLabel: 'Review workspace checks' }
    : bootPending ? { tone: 'checking', label: 'Checking workspace', title: 'Getting your bearings.', detail: 'Reading local state and checking for active work. Explore the guide while the safety check finishes.', action: 'runs', actionLabel: 'View workspace checks' }
    : cloud.length ? { tone: 'active', label: 'Work in progress', title: provisioning ? 'Your environment is taking shape.' : 'A cloud operation is running.', detail: 'Keep Runway open. You can switch tools and follow the operation in its workspace.', action: cloud[0].tab, actionLabel: cloud[0].tab === 'runs' ? 'Follow the active run' : 'View active cleanup' }
    : { tone: 'quiet', label: 'Workspace loaded', title: runs ? 'Pick up where you left off.' : 'Choose where to begin.', detail: runs ? 'Your recorded runs and tools are ready to explore. Choose your next step below.' : 'Start with a cloud deployment, investigate a build, or try a local experiment.', action: runs ? 'runs' : 'setup', actionLabel: runs ? 'Explore your runs' : 'Plan a deployment' };
  return { ...status, cloud, provisioning, k3d, steve, localBusy, runs, checking: bootPending && !error, stale: Boolean(error), known: !bootPending, aws: rows(state.aws?.items).length, awsRefreshing: Boolean(state.aws?.refreshing) };
}
