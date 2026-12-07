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

// Runway saves Go RFC 3339 timestamps. Browser date parsing alone can normalize
// impossible dates or interpret date-only strings in an unintended time zone.
const savedTimestamp = /^(\d{4}-\d{2}-\d{2})T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.(\d{1,9}))?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/;
function recordedTime(value) {
  const match = typeof value === 'string' && savedTimestamp.exec(value);
  if (!match) return null;
  const [, date, fraction = '0'] = match;
  // Parse the standard whole-second form so WebKit need not accept Go nanoseconds.
  const instant = Date.parse(value.replace(/\.\d+(?=Z|[+-])/, ''));
  if (!Number.isFinite(instant) || instant <= 0) return null;
  const calendarDate = new Date(date + 'T00:00:00Z').toISOString().slice(0, 10);
  if (calendarDate !== date) return null;
  // Go can preserve nine fractional digits; a millisecond comparison can
  // reverse the order of two nearby finish/start instants.
  return BigInt(Math.floor(instant / 1000)) * 1000000000n + BigInt(fraction.padEnd(9, '0'));
}

export function canCompareRun(run) {
  return Boolean(run?.id && run.clusterId && rancherTestHost(run.host) &&
    terminalRuns.has(run.status) && recordedTime(run.startedAt) !== null && Array.isArray(run.results) && run.results.length);
}

export function baselineOptions(selected, runs) {
  if (!canCompareRun(selected)) return [];
  const host = rancherTestHost(selected.host);
  const selectedStart = recordedTime(selected.startedAt);
  return runs.filter(run => {
    if (run.id === selected.id || run.clusterId !== selected.clusterId ||
      !canCompareRun(run) || rancherTestHost(run.host) !== host) return false;
    const start = recordedTime(run.startedAt);
    if (start >= selectedStart) return false;
    // Local Test Lab runs execute one at a time. Older records can lack a finish
    // time. If a finish was saved, check that it supports the recorded order.
    if (!run.finishedAt || run.finishedAt === '0001-01-01T00:00:00Z') return true;
    const finish = recordedTime(run.finishedAt);
    return finish !== null && finish >= start && finish <= selectedStart;
  });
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
