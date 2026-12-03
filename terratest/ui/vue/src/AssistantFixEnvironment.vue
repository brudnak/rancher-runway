<script setup>
import {computed, onMounted, onBeforeUnmount, ref, watch} from 'vue';
import {apiFetch, setActivePanelTab} from './store.js';
import {sameAssistantIssue} from './assistant-issue-context.mjs';
import {issueSetupRequest, requestMatchesFixes, requestMatchesIssue, verifiedIssueBuilds} from './assistant-fix-environment.mjs';
import {readReadinessStream} from './issue-readiness-request.mjs';

const props = defineProps({issue:Object, question:{type:String, default:''}, review:Object});
const emit = defineEmits(['navigate', 'update:review']);
const report = ref(props.review?.report || null), busy = ref(false), error = ref(props.review?.error || ''), progress = ref('');
const target = ref(null), row = ref(props.review?.row || 0), selected = ref(props.review?.selected || 0), transferred = ref(!!props.review?.transferred);
const current = computed(() => sameAssistantIssue(props.issue));
const matches = computed(() => props.issue && requestMatchesIssue(props.question, props.issue.url));
const builds = computed(() => report.value?.builds || []);
function remember(message = error.value) {
  emit('update:review', {report:report.value, error:message, row:row.value, selected:selected.value, transferred:transferred.value});
}
let controller;
async function check(expanded = false) {
  if (!current.value || !matches.value || busy.value) return;
  controller?.abort();
  const request = new AbortController();
  controller = request;
  const timeout = setTimeout(() => request.abort(), 250000);
  busy.value = true; report.value = null; error.value = ''; progress.value = ''; selected.value = 0;
  remember('The previous check stopped before finishing.');
  try {
    const response = await apiFetch('/api/issue-readiness', {method:'POST', headers:{'Content-Type':'application/json', Accept:'application/x-ndjson'},
      body:JSON.stringify({issueUrl:props.issue.url, expanded}), signal:request.signal});
    if (!response.ok) throw new Error(await response.text() || 'Runway could not check this issue.');
    const result = response.headers.get('Content-Type')?.includes('application/x-ndjson')
      ? await readReadinessStream(response, event => { if (controller === request) progress.value = event.message || ''; })
      : await response.json();
    if (controller !== request || !current.value) return;
    // Keep only the evidence shown to the tester in this conversation.
    report.value = {checkedAt:result.checkedAt, title:result.title, detail:result.detail, builds:verifiedIssueBuilds(result, props.issue).filter(build => requestMatchesFixes(props.question, build.prs))};
    refreshTarget();
  } catch (cause) {
    if (controller === request && current.value) error.value = cause.name === 'AbortError' ? 'The check stopped before all evidence arrived.' : cause.message;
  } finally {
    clearTimeout(timeout);
    if (controller === request) { busy.value = false; remember(); }
  }
}
function refreshTarget() {
  target.value = issueSetupRequest('targets');
  if (!target.value.targets?.[row.value]) row.value = 0;
}
function prepare() {
  const build = builds.value[selected.value];
  if (!current.value || !build || !target.value?.targets?.[row.value]) return;
  const result = issueSetupRequest('apply', {index:row.value, revision:target.value.revision, server:build.server, agent:build.agent});
  if (!result.applied) {target.value = result; return;}
  transferred.value = true;
  remember();
  setActivePanelTab('setup');
  emit('navigate');
}
function cancel() {controller?.abort();}
watch(current, value => {if (!value) cancel();});
watch([row, selected], () => { if (report.value) remember(); });
onMounted(() => {
  if (!props.review) check();
  else if (report.value && current.value && !transferred.value) refreshTarget();
});
onBeforeUnmount(() => {controller?.abort(); controller = null;});
</script>

<template>
  <section class="issue-environment" aria-label="Environment for an issue fix">
    <strong>{{ issue ? issue.title || issue.url : 'Choose an issue' }}</strong>
    <p v-if="transferred" role="status">Pinned images added to AWS HA Setup. Review the plan there to launch.</p>
    <p v-else-if="!issue">Open an issue in My Work or an Issue Package linked to a GitHub issue, then ask again.</p>
    <p v-else-if="!matches">Your request names a different issue. Open that issue in Runway and ask again.</p>
    <p v-else-if="!current">The selected issue changed. Ask again from the issue you want to test.</p>
    <template v-else>
      <small>{{ issue.url }}</small>
      <p v-if="busy" role="status">{{ progress || 'Checking linked fixes and Rancher server and agent images…' }} <button type="button" @click="cancel">Cancel</button></p>
      <p v-else-if="error" role="alert">{{ error }} <button type="button" @click="check()">Retry</button></p>
      <template v-else-if="report">
        <template v-if="builds.length">
          <p class="issue-environment-check">Checked {{ new Date(report.checkedAt).toLocaleString() }} · <button type="button" @click="check()">Check again</button></p>
          <label>Verified build<select v-model="selected"><option v-for="(build,i) in builds" :value="i" :key="build.server+build.agent">{{build.tag}} · {{build.registry}}</option></select></label>
          <details><summary>Image digests and fix evidence</summary>
            <span>Linux/amd64</span>
            <code>{{ builds[selected].server }}</code><code>{{ builds[selected].agent }}</code>
            <span v-for="pr in builds[selected].prs" :key="pr">{{pr}}</span>
          </details>
          <p v-if="target?.error" role="alert">{{target.error}} <button type="button" @click="refreshTarget">Refresh target</button></p>
          <template v-else-if="target?.targets?.length">
            <label v-if="target.targets.length > 1">Setup row<select v-model="row"><option v-for="item in target.targets" :key="item.index" :value="item.index">{{item.label}}</option></select></label>
            <p>{{target.targets[row].label}} in AWS HA Setup<span v-if="target.targets[row].value"> currently uses <code>{{target.targets[row].value}}</code></span><span v-else> is empty</span>.{{target.mode === 'manual' ? ' This switches to From a version and keeps your manual commands.' : ''}} Review the plan in Setup before launching.</p>
            <button type="button" @click="prepare">Review in AWS HA Setup</button>
          </template>
        </template>
        <template v-else><p>{{report.detail || report.title || 'Runway could not verify a matching build.'}} No pinned server and agent pair qualified for this issue<span v-if="issue.fixUrl"> and its linked fix</span>.</p><button type="button" @click="check(true)">Search more builds</button></template>
      </template>
    </template>
  </section>
</template>

<style scoped>
.issue-environment{display:grid;gap:.55rem;min-width:0}.issue-environment small,.issue-environment details span{color:var(--runway-muted)}.issue-environment small,.issue-environment code,.issue-environment span{overflow-wrap:anywhere}.issue-environment details code,.issue-environment details span{display:block;margin:.35rem 0}.issue-environment label{display:grid;gap:.25rem}.issue-environment select{max-width:100%;color:inherit;background:var(--runway-card);padding:.4rem;border:1px solid var(--runway-border);border-radius:5px}.issue-environment button,.issue-environment summary{cursor:pointer;color:var(--runway-accent)}.issue-environment button{justify-self:start;text-decoration:underline;text-underline-offset:2px}
</style>
