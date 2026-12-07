<script setup>
import { computed, ref, watch } from 'vue';
import { baselineOptions, canCompareRun, compareRunResults, comparisonGroups, resultLabel } from './test-run-comparison.mjs';

const props = defineProps({
  run: {type: Object, required: true},
  runs: {type: Array, required: true},
});
const baselineId = ref('');
const filter = ref('');
const page = ref(0);
const pageSize = 25;
const options = computed(() => baselineOptions(props.run, props.runs));
const baseline = computed(() => options.value.find(candidate => candidate.id === baselineId.value));
const selectionDifferences = computed(() => {
  if (!Array.isArray(baseline.value?.selection) || !Array.isArray(props.run.selection)) return [];
  const before = new Set(baseline.value.selection);
  const after = new Set(props.run.selection);
  return [
    {label: 'Only in baseline', selectors: [...before].filter(selector => !after.has(selector))},
    {label: 'Only in selected run', selectors: [...after].filter(selector => !before.has(selector))},
  ].filter(side => side.selectors.length);
});
const groups = computed(() => baseline.value ? compareRunResults(baseline.value, props.run) : null);
const groupLabels = Object.fromEntries(comparisonGroups);
const totalRows = computed(() => Object.values(groups.value || {}).reduce((sum, group) => sum + group.length, 0));
const rows = computed(() => {
  if (!groups.value) return [];
  return filter.value ? groups.value[filter.value] : Object.values(groups.value).flat();
});
const pageCount = computed(() => Math.ceil(rows.value.length / pageSize));
const visibleRows = computed(() => rows.value.slice(page.value * pageSize, (page.value + 1) * pageSize));

// Polling can remove, relink or replace either run while comparison is open.
watch(() => props.run.id, () => { baselineId.value = ''; });
watch(baseline, current => { if (!current) baselineId.value = ''; });
watch(baselineId, () => { filter.value = ''; page.value = 0; });
watch(filter, () => { page.value = 0; });
watch(pageCount, count => { page.value = Math.max(0, Math.min(page.value, count - 1)); });

function optionLabel(run) {
  const started = Date.parse(run.startedAt);
  const date = Number.isFinite(started) ? new Date(started).toLocaleString() : run.id;
  return [run.name || run.id, date, run.status].join(' · ');
}
</script>

<template>
  <section v-if="run.status !== 'running'" class="test-comparison" aria-label="Compare test results">
    <h4>Compare test results</h4>
    <p v-if="!canCompareRun(run)" class="test-caption">Comparison needs a finished run with a recorded start time, test results, a target host and a linked cluster history.</p>
    <p v-else-if="!options.length" class="test-caption">No earlier finished run with recorded tests for this cluster and target. To use this run as a baseline, open a later run.</p>
    <template v-else>
      <label>Baseline run
        <select v-model="baselineId">
          <option value="">Choose an earlier run…</option>
          <option v-for="candidate in options" :key="candidate.id" :value="candidate.id">{{ optionLabel(candidate) }}</option>
        </select>
      </label>
      <template v-if="baseline">
        <dl class="comparison-revisions">
          <div v-for="[label, record] in [['Baseline', baseline], ['Selected run', run]]" :key="label">
            <dt>{{ label }}</dt>
            <dd><strong>{{ record.name || record.id }}</strong> · {{ record.status }}</dd>
            <dd>Started <time :datetime="record.startedAt" :title="record.startedAt">{{ new Date(record.startedAt).toLocaleString() }}</time></dd>
            <dd>rancher/tests SHA <code>{{ record.sha || 'Not recorded' }}</code></dd>
            <dd>{{ Array.isArray(record.selection) ? record.selection.length + (record.selection.length === 1 ? ' test selector' : ' test selectors') : 'Selection not recorded' }} · {{ record.results.length }} recorded results</dd>
          </div>
        </dl>
        <details v-if="selectionDifferences.length" class="selection-differences">
          <summary>Selection differences</summary>
          <div v-for="side in selectionDifferences" :key="side.label">
            <strong>{{ side.label }} ({{ side.selectors.length }})</strong>
            <ul><li v-for="selector in side.selectors.slice(0, 10)" :key="selector"><code>{{ selector }}</code></li></ul>
            <p v-if="side.selectors.length > 10">Showing the first 10 selectors.</p>
          </div>
        </details>
        <p class="test-caption">Recorded suite and subtest events for {{ run.host }}. A test can be absent when selections differ or a run ends early.</p>
        <p v-if="baseline.results.length >= 5000 || run.results.length >= 5000" class="test-caption">At least one run reached the 5,000-result storage limit. Additional test events may have run.</p>
        <label>Outcome
          <select v-model="filter">
            <option value="">All outcomes ({{ totalRows }})</option>
            <option v-for="[key, label] in comparisonGroups" :key="key" :value="key">{{ label }} ({{ groups[key].length }})</option>
          </select>
        </label>
        <div v-if="visibleRows.length" class="comparison-results">
          <table>
            <caption class="lab-sr-only">Recorded changes from baseline to selected run</caption>
            <thead><tr><th scope="col">Test</th><th scope="col">Baseline</th><th scope="col">Selected run</th><th scope="col">Change</th></tr></thead>
            <tbody><tr v-for="row in visibleRows" :key="row.key">
              <th scope="row"><code>{{ row.name }}</code><small>{{ row.package }}</small></th>
              <td>{{ resultLabel(row.before) }}</td><td>{{ resultLabel(row.after) }}</td><td>{{ groupLabels[row.group] }}</td>
            </tr></tbody>
          </table>
        </div>
        <p v-else class="test-caption">No recorded tests match this outcome.</p>
        <nav v-if="pageCount > 1" class="test-inline-actions" aria-label="Comparison pages">
          <button type="button" class="test-link" :disabled="page === 0" @click="page--">Previous</button>
          <span class="test-caption" role="status">Page {{ page + 1 }} of {{ pageCount }}</span>
          <button type="button" class="test-link" :disabled="page + 1 >= pageCount" @click="page++">Next</button>
        </nav>
      </template>
    </template>
  </section>
</template>

<style scoped>
.test-comparison { display: grid; gap: .75rem; min-width: 0; margin: 1rem 0; padding: 1rem; border: 1px solid var(--runway-border); border-radius: 12px; }
.test-comparison h4, .test-comparison label { font-weight: 650; }
.test-comparison label { display: grid; gap: .3rem; font-size: .8rem; }
.test-comparison select { min-width: 0; max-width: 100%; width: fit-content; }
.comparison-revisions { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(15rem, 100%), 1fr)); gap: .75rem; font-size: .8rem; }
.comparison-revisions dt { color: var(--runway-muted); }
.comparison-revisions code, .comparison-results th { overflow-wrap: anywhere; }
.selection-differences { font-size: .8rem; overflow-wrap: anywhere; }
.selection-differences div { margin-top: .5rem; }
.comparison-results { overflow-x: auto; }
.comparison-results table { width: 100%; border-collapse: collapse; font-size: .8rem; }
.comparison-results th, .comparison-results td { padding: .45rem .35rem; text-align: left; vertical-align: top; border-bottom: 1px solid var(--runway-border); }
.comparison-results small { display: block; color: var(--runway-muted); font-weight: 400; }
</style>
