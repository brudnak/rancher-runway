<script setup>
import { computed, ref } from 'vue';
import Icon from './HelmLabIcon.vue';
import { testRepoURL } from './test-lab.mjs';
import { apiFetch } from './store.js';

const props = defineProps({
  repository: { type: String, required: true },
  request: { type: Function, required: true },
});

const loading = ref(false);
const result = ref(null);
const error = ref('');
const reviewing = ref(0);
const inspectedID = ref(0);
const reviewResult = ref(null);
const reviewError = ref('');
const actionsURL = computed(() => testRepoURL(props.repository) + '/actions');

async function load() {
  if (loading.value) return;
  loading.value = true;
  inspectedID.value = 0;
  reviewResult.value = null;
  reviewError.value = '';
  error.value = '';
  result.value = null;
  try {
    result.value = await props.request('github-workflows', { repository: props.repository });
  } catch (cause) {
    error.value = cause.message;
  } finally {
    loading.value = false;
  }
}

async function inspect(workflow) {
  if (reviewing.value || loading.value) return;
  reviewing.value = workflow.id;
  inspectedID.value = workflow.id;
  reviewError.value = '';
  reviewResult.value = null;
  try {
    reviewResult.value = await props.request('github-workflow-review', { repository: props.repository, id: String(workflow.id) });
  } catch (cause) {
    reviewError.value = cause.message;
  } finally {
    reviewing.value = 0;
  }
}

async function openGitHub(event) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  try {
    const response = await apiFetch('/api/open-url', { method: 'POST', body: JSON.stringify({ url: event.currentTarget.href }) });
    if (!response.ok) throw new Error(await response.text());
  } catch (cause) {
    error.value = 'Could not open GitHub: ' + cause.message;
  }
}

function workflowURL(path) {
  const filename = /^\.github\/workflows\/([^/]+\.ya?ml)$/i.exec(path || '')?.[1];
  return filename ? actionsURL.value + '/workflows/' + encodeURIComponent(filename) : actionsURL.value;
}
</script>

<template>
  <section class="test-form-card github-workflows" aria-label="Repository workflows">
    <div class="test-inline-actions">
      <h4>GitHub Actions workflows</h4>
      <a :href="actionsURL" target="_blank" rel="noreferrer" @click="openGitHub">Open Actions on GitHub ↗</a>
    </div>
    <p>Check which workflows can run manually, then choose the branch and inputs on GitHub. Test Lab runs stay local. A GitHub runner needs its own Rancher connection and credentials.</p>
    <button class="test-button" :disabled="loading || !!reviewing" @click="load"><Icon name="refresh"/>{{ loading ? 'Loading workflows…' : result ? 'Refresh workflows' : error ? 'Retry workflow list' : 'Browse workflows' }}</button>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="result">
      <p v-if="!result.workflows?.length" role="status">No workflows found in {{ repository }}. Open Actions on GitHub to add a workflow.</p>
      <ul v-else>
        <li v-for="workflow in result.workflows" :key="workflow.id">
          <a :href="workflowURL(workflow.path)" target="_blank" rel="noreferrer" @click="openGitHub">{{ workflow.name || workflow.path }} ↗</a>
          <span class="workflow-controls"><small>{{ workflow.state?.replaceAll('_', ' ') }}</small>
            <button v-if="workflow.state === 'active'" class="test-link" :disabled="!!reviewing" @click="inspect(workflow)">{{ reviewing === workflow.id ? 'Checking…' : 'Check manual trigger' }}</button>
          </span>
          <p v-if="inspectedID === workflow.id && reviewError" role="alert">{{ reviewError }}</p>
          <div v-if="inspectedID === workflow.id && reviewResult" class="workflow-check" role="status">
            <p v-if="reviewResult.state !== 'active'">This workflow is {{ reviewResult.state?.replaceAll('_', ' ') }}. Open it on GitHub to review its status.</p>
            <template v-else-if="reviewResult.manual">
              <p>Manual trigger on <code>{{ reviewResult.branch }}</code>. Open the workflow on GitHub and choose <strong>Run workflow</strong> if your account has write access.</p>
              <p v-if="reviewResult.inputs?.length">Inputs: <span v-for="(input, index) in reviewResult.inputs" :key="input.name">{{ index ? ', ' : '' }}<code>{{ input.name }}</code>{{ input.required ? ' (required)' : '' }}</span>.</p>
            </template>
            <p v-else>No manual trigger on <code>{{ reviewResult.branch }}</code>. Open the workflow on GitHub to see its event-driven runs.</p>
          </div>
        </li>
      </ul>
      <p v-if="result.total_count > (result.workflows?.length || 0)" class="test-caption">Showing the first {{ result.workflows.length }} of {{ result.total_count }} workflows. Open Actions on GitHub for the complete list.</p>
    </template>
  </section>
</template>

<style scoped>
.github-workflows { margin-top: 1rem; }
.github-workflows .test-inline-actions { justify-content: space-between; }
.github-workflows ul { list-style: none; padding: 0; margin: .65rem 0 0; }
.github-workflows li { display: flex; align-items: baseline; justify-content: space-between; flex-wrap: wrap; column-gap: 1rem; row-gap: .25rem; padding: .4rem 0; }
.workflow-controls { display: flex; align-items: center; gap: .75rem; }
.workflow-check, .github-workflows li > p { flex-basis: 100%; }
.github-workflows a { text-decoration: underline; text-underline-offset: .15em; overflow-wrap: anywhere; }
</style>
