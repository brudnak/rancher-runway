import { rancherTestHost } from './rancher-connection.mjs';

const terminalRuns = new Set(['passed', 'failed', 'canceled', 'interrupted']);
export const comparisonGroups = [
  ['regression', 'Pass → fail'],
  ['recovery', 'Fail → pass'],
  ['skipped', 'Skipped'],
  ['incomplete', 'No final outcome'],
  ['selectedOnly', 'Only in selected run'],
  ['baselineOnly', 'Only in baseline'],
  ['unchanged', 'Unchanged'],
];

export function canCompareRun(run) {
  return Boolean(run?.id && run.clusterId && rancherTestHost(run.host) &&
    terminalRuns.has(run.status) && Array.isArray(run.results) && run.results.length);
}

export function baselineOptions(selected, runs) {
  if (!canCompareRun(selected)) return [];
  const host = rancherTestHost(selected.host);
  return runs.filter(run => run.id !== selected.id && run.clusterId === selected.clusterId &&
    canCompareRun(run) && rancherTestHost(run.host) === host);
}

function outcomeGroup(before, after) {
  if (!before) return 'selectedOnly';
  if (!after) return 'baselineOnly';
  if (before.status === 'pass' && after.status === 'fail') return 'regression';
  if (before.status === 'fail' && after.status === 'pass') return 'recovery';
  if (before.status === 'skip' || after.status === 'skip') return 'skipped';
  if (before.status === after.status && ['pass', 'fail'].includes(before.status)) return 'unchanged';
  return 'incomplete';
}

export function resultLabel(record) {
  if (!record) return 'Not recorded';
  return {pass: 'Passed', fail: 'Failed', skip: 'Skipped', run: 'Started only'}[record.status] ||
    'No final outcome';
}

export function compareRunResults(baseline, selected) {
  const matches = new Map();
  // Go emits nested tests and suites with names that can recur in other packages.
  for (const [side, run] of [['before', baseline], ['after', selected]]) {
    for (const result of run.results) {
      if (!result.package || !result.name) continue;
      const key = JSON.stringify([result.package, result.name]);
      if (!matches.has(key)) matches.set(key, {key, package: result.package, name: result.name});
      matches.get(key)[side] = result;
    }
  }
  const groups = Object.fromEntries(comparisonGroups.map(([key]) => [key, []]));
  for (const row of matches.values()) {
    row.group = outcomeGroup(row.before, row.after);
    groups[row.group].push(row);
  }
  return groups;
}
