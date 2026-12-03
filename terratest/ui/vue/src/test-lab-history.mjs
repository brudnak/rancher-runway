import { computed, ref } from 'vue';
import { groupClusterRecords } from './cluster-workspace.mjs';

export function useTestRunHistory(runs, clusters, fetchLog, reportError) {
  const historyCluster = ref('');
  const selectedRun = ref('');
  const paused = ref(false);
  const log = ref('');
  let logRequest = 0;

  const visibleRuns = computed(() => runs.value.filter(record =>
    !historyCluster.value || record.clusterId === historyCluster.value
  ));
  const historyClusters = computed(() => clusters.value.filter(cluster =>
    cluster.id === historyCluster.value || runs.value.some(record => record.clusterId === cluster.id)
  ));
  const runGroups = computed(() => groupClusterRecords(visibleRuns.value, clusters.value));
  const run = computed(() => visibleRuns.value.find(record => record.id === selectedRun.value));

  function selectRun(id) {
    if (id !== selectedRun.value) {
      logRequest++;
      selectedRun.value = id;
      log.value = '';
      paused.value = false;
    }
  }

  function syncSelection() {
    if (!runs.value.length || !clusters.value.some(cluster => cluster.id === historyCluster.value)) {
      historyCluster.value = '';
    }
    if (!run.value) {
      selectRun(visibleRuns.value.find(record => record.status === 'running')?.id || '');
    }
  }

  async function refreshLog() {
    const id = selectedRun.value;
    if (!id || paused.value) return;
    const current = ++logRequest;
    try {
      const result = await fetchLog(id);
      if (current === logRequest && !paused.value) log.value = result.text || '';
    } catch (error) {
      if (current === logRequest && !paused.value) reportError(error);
    }
  }

  async function filterHistory(clusterId) {
    historyCluster.value = clusterId;
    syncSelection();
    await refreshLog();
  }

  async function openRun(id) {
    if (historyCluster.value && !visibleRuns.value.some(record => record.id === id)) {
      historyCluster.value = '';
    }
    selectRun(id);
    paused.value = false;
    await refreshLog();
  }

  return { historyCluster, historyClusters, selectedRun, paused, log, run, runGroups,
    syncSelection, refreshLog, filterHistory, openRun };
}
