<script setup>
import { computed, ref, watch } from 'vue';
import ClusterAssignment from './ClusterAssignment.vue';
import Icon from './HelmLabIcon.vue';
import LabRecordName from './LabRecordName.vue';
import TestRunComparison from './TestRunComparison.vue';
import { writeTextToClipboard } from './clipboard.js';
import { clusterDisplayName } from './cluster-workspace-store.mjs';
import { openIssuePackage } from './issue-packages-store.mjs';
import { testDuration, testRunSummary } from './test-lab.mjs';

const props = defineProps({
  history: {type: Object, required: true},
  runs: {type: Array, required: true},
  activeRun: Object,
  pending: Boolean,
});
const emit = defineEmits(['open', 'build', 'refresh', 'stop', 'remove', 'rename', 'assign', 'notice', 'error']);
const wrap = defineModel('wrap', {type: Boolean});
const issuesOnly = defineModel('issuesOnly', {type: Boolean});
const { historyCluster, historyClusters, selectedRun, paused, log, run, runGroups, filterHistory } = props.history;
const summary = computed(() => testRunSummary(run.value?.results || []));
const shownResults = computed(() => (run.value?.results || []).filter(result => !issuesOnly.value || result.status === 'fail'));
const page = ref(0);
const pageSize = 50;
const pageCount = computed(() => Math.ceil(shownResults.value.length / pageSize));
const visibleResults = computed(() => shownResults.value.slice(page.value * pageSize, (page.value + 1) * pageSize));
watch([selectedRun, issuesOnly], () => { page.value = 0; });
watch(pageCount, count => { page.value = Math.max(0, Math.min(page.value, count - 1)); });

async function copyReport() {
  const result = run.value;
  const events = (result.results || []).map(test =>
    `${test.status.toUpperCase()} ${test.package} ${test.name} (${testDuration(test.elapsed)})`);
  const report = [`# ${result.name}`, '', `Target: ${result.host}`, `Source: rancher/tests@${result.sha}`,
    `Status: ${result.status}`, `Tags: ${result.tags}`, '', ...events, '', result.error || ''].join('\n');
  try {
    await writeTextToClipboard(report);
    emit('notice', 'Result summary copied.');
  } catch (error) {
    emit('error', error.message);
  }
}
</script>

<template>
  <div class="test-stage">
    <div class="test-section-heading">
      <div><h3>Activity &amp; results</h3><p>Live activity and saved test runs.</p></div>
      <button v-if="activeRun" type="button" class="test-button test-danger" :disabled="pending" @click="emit('stop', activeRun)">
        <Icon name="stop"/>Stop active run
      </button>
    </div>
    <div v-if="!runs.length" class="test-empty">
      <Icon name="pulse"/><h4>No test runs yet.</h4>
      <button type="button" class="test-button test-primary" @click="emit('build')">Build a run</button>
    </div>
    <div v-else class="test-activity-grid">
      <aside class="test-history">
        <label v-if="historyClusters.length" class="test-history-filter">Cluster
          <select :value="historyCluster" aria-label="Filter test history by cluster" @change="filterHistory($event.target.value)">
            <option value="">All clusters</option>
            <option v-for="cluster in historyClusters" :key="cluster.id" :value="cluster.id">{{ clusterDisplayName(cluster.id) }}</option>
          </select>
        </label>
        <template v-for="group in runGroups" :key="group.id">
          <h5 class="test-history-group">{{ group.name }} <span>{{ group.records.length }}</span></h5>
          <button v-for="item in group.records" :key="item.id" type="button" :class="{selected: item.id === selectedRun}" @click="emit('open', item.id)">
            <span :class="'test-status status-' + item.status">{{ item.status }}</span>
            <strong>{{ item.name }}</strong>
            <small>{{ item.startedAt ? new Date(item.startedAt).toLocaleString() : '' }}</small>
            <small>{{ item.sha?.slice(0, 9) || 'Not loaded' }}</small>
          </button>
        </template>
        <p v-if="!runGroups.length" class="test-caption">No results for this cluster yet.</p>
      </aside>
      <div v-if="run" :key="run.id" class="test-run-detail">
        <div class="test-card-heading">
          <div><LabRecordName :name="run.name" :disabled="pending || run.status === 'running'" label="Result name" @save="emit('rename', run.id, $event)"/>
            <p>{{ run.stage }} · {{ run.host }}</p>
          </div>
          <button type="button" class="test-button" @click="copyReport">Copy summary</button>
        </div>
        <ClusterAssignment :cluster-id="run.clusterId" :host="run.host" :disabled="pending || run.status === 'running'" @assign="emit('assign', run.id, $event)"/>
        <div class="test-result-counts">
          <span><strong>{{ summary.passed }}</strong> passed</span><span><strong>{{ summary.failed }}</strong> failed</span>
          <span><strong>{{ summary.skipped }}</strong> skipped</span><span v-if="summary.running"><strong>{{ summary.running }}</strong> running</span>
        </div>
        <div v-if="run.packageLink" class="test-message"><div>
          <strong>{{ run.packageEvidenceSaved ? 'Result preserved in its package' : run.status === 'running' ? 'Result will be copied to the package when finished' : 'Package evidence needs attention' }}</strong>
          <p v-if="run.packageEvidenceError">{{ run.packageEvidenceError }}. The original result remains here. Open Issue Packages to retry preservation.</p>
          <button type="button" class="test-link" @click="openIssuePackage(run.packageLink.packageId, run.packageLink.sessionId)">Open package session</button>
        </div></div>
        <div v-if="run.error" class="test-message test-error">{{ run.error }}</div>
        <TestRunComparison :run="run" :runs="runs"/>
        <div class="test-log-toolbar">
          <strong>Activity</strong>
          <label class="test-check"><input v-model="wrap" type="checkbox"/>Wrap lines</label>
          <label class="test-check"><input v-model="paused" type="checkbox"/>Pause view</label>
          <button type="button" class="test-link" @click="emit('refresh')">Refresh</button>
        </div>
        <pre class="test-log" :class="{'test-wrap':wrap}" tabindex="0" aria-label="Test activity log">{{ log || 'Waiting for output. The first run may need to download Go modules and compile the suite.' }}</pre>
        <div class="test-log-toolbar">
          <strong>Test results</strong><label class="test-check"><input v-model="issuesOnly" type="checkbox"/>Failures only</label>
        </div>
        <div class="test-results">
          <div v-for="result in visibleResults" :key="JSON.stringify([result.package, result.name])">
            <span :class="'test-status status-' + result.status">{{ result.status }}</span>
            <code>{{ result.name }}</code><small>{{ testDuration(result.elapsed) }}</small>
          </div>
          <p v-if="!shownResults.length" class="test-caption">{{ issuesOnly ? 'No failing test results recorded.' : 'No test events recorded yet.' }}</p>
        </div>
        <nav v-if="pageCount > 1" class="test-inline-actions" aria-label="Test result pages">
          <button type="button" class="test-link" :disabled="page === 0" @click="page--">Previous</button>
          <span class="test-caption" role="status">Page {{ page + 1 }} of {{ pageCount }}</span>
          <button type="button" class="test-link" :disabled="page + 1 >= pageCount" @click="page++">Next</button>
        </nav>
        <p class="test-caption">Counts include suite and subtest events. Known configuration values are redacted; review logs before sharing. Canceling a test does not remove resources.</p>
        <button v-if="run.status !== 'running'" type="button" class="test-link test-danger" @click="emit('remove', run.id)">Delete this local result…</button>
      </div>
      <div v-else class="test-empty">Choose a run to inspect its results.</div>
    </div>
  </div>
</template>
