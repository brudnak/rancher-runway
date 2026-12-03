import test from 'node:test';
import assert from 'node:assert/strict';
import { ref } from 'vue';
import { useTestRunHistory } from './test-lab-history.mjs';

const records = [
  { id: 'run-a', clusterId: 'cluster-a', status: 'running' },
  { id: 'run-b', clusterId: 'cluster-b', status: 'passed' },
];

function fixture(fetchLog = async id => ({ text: id })) {
  const runs = ref(records.map(record => ({ ...record })));
  const clusters = ref([{ id: 'cluster-a' }, { id: 'cluster-b' }]);
  const errors = [];
  const history = useTestRunHistory(runs, clusters, fetchLog, error => errors.push(error));
  return { history, runs, errors };
}

test('cluster filter scopes the detail, pending active selection, and logs', async () => {
  const { history, runs } = fixture();
  history.syncSelection();
  await history.refreshLog();
  assert.equal(history.run.value.id, 'run-a');
  assert.equal(history.log.value, 'run-a');

  await history.filterHistory('cluster-b');
  assert.equal(history.run.value, undefined);
  assert.equal(history.log.value, '');
  assert.deepEqual(history.runGroups.value.map(group => group.id), ['cluster-b']);
  history.syncSelection();
  assert.equal(history.selectedRun.value, '');

  await history.openRun('run-b');
  assert.equal(history.historyCluster.value, 'cluster-b');
  runs.value[1].clusterId = 'cluster-a';
  history.syncSelection();
  assert.equal(history.run.value, undefined);
  assert.equal(history.log.value, '');
  assert.deepEqual(history.runGroups.value, []);

  await history.openRun('run-a'); // Follow active run or open a linked result.
  assert.equal(history.historyCluster.value, '');
  assert.equal(history.run.value.id, 'run-a');
  assert.equal(history.log.value, 'run-a');
});

test('switching runs and pausing ignores old responses, including A → B → A', async () => {
  const requests = [];
  const { history, errors } = fixture(id => new Promise((resolve, reject) => {
    requests.push({ id, resolve, reject });
  }));
  const first = history.openRun('run-a');
  const second = history.openRun('run-b');
  const third = history.openRun('run-a');
  assert.deepEqual(requests.map(request => request.id), ['run-a', 'run-b', 'run-a']);
  requests[2].resolve({ text: 'latest A' });
  requests[1].reject(new Error('stale error from B'));
  requests[0].resolve({ text: 'old A' });
  await Promise.all([first, second, third]);
  assert.equal(history.log.value, 'latest A');
  assert.deepEqual(errors, []);

  const refresh = history.refreshLog();
  history.paused.value = true;
  requests[3].resolve({ text: 'late during pause' });
  await refresh;
  assert.equal(history.log.value, 'latest A');
});
