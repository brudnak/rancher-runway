<script setup>
import {computed, nextTick, onBeforeUnmount, ref, shallowRef, watch} from 'vue';
import Icon from './HelmLabIcon.vue';
import FixEnvironment from './AssistantFixEnvironment.vue';
import LaunchCard from './AssistantLaunchCard.vue';
import {assistantLaunchRequest, changeLaunchTarget, prepareLaunchPlan} from './assistant-launch.mjs';
import {isFixEnvironmentRequest} from './assistant-fix-environment.mjs';
import {captureAssistantIssue} from './assistant-issue-context.mjs';
import {investigationEvidenceTarget, investigationEvidenceNotice, isInvestigationEvidenceQuestion, runtimeImageEvidenceLimit, searchInvestigationEvidence, formatInvestigationEvidence, openInvestigationEvidence} from './assistant-investigation-evidence.mjs';
import SavedNotes from './AssistantSavedNotes.vue';
import {matchingSavedNotes, requestedNoteDraft, requestedNoteSearch, savedNoteContext} from './assistant-saved-notes.mjs';
import MarkdownReply from './IssuePackageMarkdown.vue';
import Connection from './AssistantConnection.vue';
import {activeTab, apiFetch, openSetupLogs, setActivePanelTab, state} from './store.js';
import {workspaceTool,workspaceTools} from './home-workspace.mjs';
import {assistantMessages, assistantModes, assistantNavigationTargets} from './assistant-chat.mjs';
import {assistantWorkspaceSnapshot, formatAssistantContext, localWorkspaceAnswer, searchRunwayKnowledge} from './assistant-knowledge.mjs';
import {assistantPlanTarget, sendAssistantCaseTitles} from './issue-package-assistant-handoff.mjs';
import {caseTitlesError, parseCaseTitles} from './issue-package-titles.mjs';

const emit = defineEmits(['open']);
const launcher = ref(null), dialog = ref(null), questionField = ref(null), lastTurn = ref(null), caseField = ref(null);
const opened = ref(false), provider = ref('local'), ready = ref(false), attach = ref(false);
const threads = ref({}), drafts = ref({}), models = ref({}), errors = ref({});
const evidenceSelection = ref([]), noteSelection = ref([]), sourceError = ref('');
const savedNotes = ref([]), notesEditor = ref(null);
const noteVersion = note => JSON.stringify([note.id, note.revision]);
const pending = ref(null), caseDraft = ref(null), caseError = ref('');
let controller, chatGPTIdentity;
const local = computed(() => provider.value === 'local');
const label = computed(() => assistantModes.find(mode => mode.id === provider.value)?.label || '');
const selectedIssueURL = computed(() => captureAssistantIssue()?.url || '');
watch(selectedIssueURL, () => { attach.value = false; }, {flush:'sync'});
const evidenceScope = computed(() => {
  const target = investigationEvidenceTarget.value;
  return JSON.stringify([activeTab.value, target?.id, target?.revision, selectedIssueURL.value]);
});
const turns = computed(() => (threads.value[provider.value] || []).filter(turn =>
  !turn.evidenceScope || turn.evidenceScope === evidenceScope.value));
const question = computed({get:() => drafts.value[provider.value] || '', set:value => { drafts.value[provider.value] = value; }});
const navigation = computed(() => assistantNavigationTargets(question.value, workspaceTools));
const fixRequest = computed(() => isFixEnvironmentRequest(question.value));
const directLaunch = computed(() => assistantLaunchRequest(question.value));
const lastLaunch = computed(() => {
  const turn = turns.value.at(-1);
  return turn?.launch && {...turn.launch, target:turn.review?.target || turn.launch.target};
});
const launchRequest = computed(() => directLaunch.value || assistantLaunchRequest(question.value, lastLaunch.value));
const noteDraft = computed(() => requestedNoteDraft(question.value));
const noteSearch = computed(() => requestedNoteSearch(question.value));
const localCommand = computed(() => !!noteDraft.value || noteSearch.value !== null || !!launchRequest.value || fixRequest.value || navigation.value.length > 0);
const error = computed(() => errors.value[provider.value] || '');
const snapshot = computed(() => assistantWorkspaceSnapshot(activeTab.value, state.value, captureAssistantIssue()));
const matches = computed(() => question.value.trim() ? searchRunwayKnowledge(question.value, activeTab.value) : []);
const contextText = computed(() => formatAssistantContext(snapshot.value, matches.value));
// Broad searches can examine thousands of frozen cases. Typing waits for a
// short pause; an explicit local Send always searches the current text immediately.
const evidenceMatches = shallowRef([]), settledEvidenceQuery = ref('');
const evidenceQuery = computed(() => opened.value && !localCommand.value ? question.value.trim() : '');
watch([evidenceQuery,investigationEvidenceTarget], ([query,target],_,onCleanup) => {
  evidenceMatches.value = [];
  settledEvidenceQuery.value = '';
  if (!query || !target) return;
  const timer = setTimeout(() => {
    evidenceMatches.value = searchInvestigationEvidence(target,query);
    settledEvidenceQuery.value = query;
  }, 150);
  onCleanup(() => clearTimeout(timer));
}, {flush:'sync'});
const chosenEvidence = computed(() => evidenceMatches.value.filter(row => evidenceSelection.value.includes(row.id)));
const noteMatches = computed(() => opened.value && !localCommand.value && question.value.trim()
  ? matchingSavedNotes(savedNotes.value, question.value) : []);
const chosenNotes = computed(() => noteMatches.value.filter(note => noteSelection.value.includes(noteVersion(note))));
const outboundContext = computed(() => {
  const sources = [
    attach.value ? contextText.value : '',
    chosenEvidence.value.length ? formatInvestigationEvidence(chosenEvidence.value) : '',
    ...chosenNotes.value.map(note => savedNoteContext(note)),
  ].filter(Boolean);
  const limit = runtimeImageEvidenceLimit(question.value);
  if (sources.length && limit) sources.push(limit);
  return sources.join('\n\n');
});
const contextTooLarge = computed(() => !local.value && !localCommand.value && new TextEncoder().encode(outboundContext.value).length > 16 * 1024);
watch([provider,question,evidenceScope,opened], () => {
  evidenceSelection.value = [];
  noteSelection.value = [];
  sourceError.value = '';
}, {flush:'sync'});
watch([evidenceScope,opened], () => {
  if (pending.value?.evidenceScope) controller?.abort();
}, {flush:'sync'});
const suggestions = computed(() => investigationEvidenceTarget.value
  ? ['What did we test last time for this issue?', 'Which cases are in the current plan?']
  : ['How do I write a test case?', 'Which builds contain my fix?']);
const workspaceLabel = computed(() => workspaceTool(activeTab.value)?.label || 'Home');
const proposed = computed(() => parseCaseTitles(caseDraft.value?.text || ''));
const caseProblem = computed(() => caseTitlesError(proposed.value));

async function openDialog() {
  if (opened.value) return;
  emit('open');
  opened.value = true;
  ready.value = false;
  await nextTick();
  dialog.value.showModal();
  questionField.value?.focus();
}
function closeDialog() {
  dialog.value?.close();
  opened.value = false;
  launcher.value?.focus({preventScroll:true});
}
function resetMode() {
  ready.value = false;
  attach.value = false;
  caseDraft.value = null;
}
watch(provider,resetMode,{flush:'sync'});
function clearCredentialHistory() {
  if (pending.value) controller?.abort();
  threads.value[provider.value] = [];
  errors.value[provider.value] = '';
  caseDraft.value = null;
  evidenceSelection.value = [];
  noteSelection.value = [];
  attach.value = false;
}
function checkIdentity(accountId) {
  if (chatGPTIdentity && accountId !== chatGPTIdentity) clearCredentialHistory();
  chatGPTIdentity = accountId;
}
function clearConversation() {
  clearCredentialHistory();
  drafts.value[provider.value] = '';
}
function scrollToLast() { nextTick(() => lastTurn.value?.scrollIntoView?.({block:'nearest'})); }
async function send() {
  const text = question.value.trim(), selected = provider.value;
  if (!text || pending.value || contextTooLarge.value || (!local.value && !ready.value && !localCommand.value)) return;
  if (noteDraft.value || noteSearch.value !== null) {
    const handled = noteDraft.value
      ? notesEditor.value?.draftFromText(noteDraft.value)
      : notesEditor.value?.openSearch(noteSearch.value);
    if (handled) {
      drafts.value[selected] = '';
      errors.value[selected] = '';
      attach.value = false;
    }
    return;
  }
  if (navigation.value.length) {
    const targets = navigation.value.map(({id,label}) => ({id,label}));
    threads.value[selected] = [...(threads.value[selected] || []),{question:text,answer:'',localAction:true,navigation:targets,sources:[]}];
    drafts.value[selected] = '';
    errors.value[selected] = '';
    attach.value = false;
    if (targets.length === 1) openWorkspace(targets[0].id);
    else scrollToLast();
    return;
  }
  if (launchRequest.value || fixRequest.value) {
    const launch = launchRequest.value;
    const previous = turns.value.at(-1);
    const repeat = launch && launch.tag === previous?.launch?.tag &&
      (!directLaunch.value || !['started','discarded'].includes(previous.review.phase));
    if (repeat) {
      const turn = turns.value.at(-1);
      turn.followup = text;
      if (launch.target && launch.target !== turn.review.target) void changeLaunchTarget(launch, turn.review, launch.target);
    } else {
      threads.value[selected] = [...(threads.value[selected] || []), {question:text, answer:'', localAction:true, key:Symbol('launch review'), review:launch ? {} : null, launch, issue:launch ? null : captureAssistantIssue(), sources:[]}];
      if (launch) void prepareLaunchPlan(launch, threads.value[selected].at(-1).review, launch.target);
    }
    drafts.value[selected] = '';
    errors.value[selected] = '';
    attach.value = false;
    scrollToLast();
    return;
  }
  const citedEvidence = local.value && settledEvidenceQuery.value !== text
    ? searchInvestigationEvidence(investigationEvidenceTarget.value,text)
    : local.value ? evidenceMatches.value : chosenEvidence.value;
  const citedNotes = (local.value ? noteMatches.value : chosenNotes.value).map(note => ({...note}));
  // A reply can repeat any attached issue title or excerpt. Keep both sides of
  // that turn out of later requests, including after a different issue opens.
  const sharedIssue = !local.value && attach.value && selectedIssueURL.value;
  const privateScope = citedEvidence.length || citedNotes.length || sharedIssue ? evidenceScope.value : '';
  const savedQuestion = isInvestigationEvidenceQuestion(text);
  const guideSources = (local.value && !citedEvidence.length && !citedNotes.length && !savedQuestion) || (!local.value && attach.value) ? matches.value : [];
  const shared = local.value ? '' : outboundContext.value;
  errors.value[selected] = '';
  pending.value = {question:text, evidenceScope:privateScope};
  scrollToLast();
  controller = new AbortController();
  try {
    let answer;
    if (selected === 'local') {
      const limit = runtimeImageEvidenceLimit(text);
      if (limit) {
        answer = limit;
      } else if (citedEvidence.length || citedNotes.length) {
        const excerpts = [...citedEvidence.map(source => source.title + '\n' + source.excerpt), ...citedNotes.map(note => note.text)];
        answer = excerpts.map((excerpt,index) => '[' + (index + 1) + '] ' + excerpt).join('\n\n');
      } else if (savedQuestion) {
        answer = investigationEvidenceNotice.value || (investigationEvidenceTarget.value
          ? 'This package has no matching saved case or session for that question.'
          : 'Open an Issue Package, or select its issue in My Work, to search saved cases and sessions.');
      } else {
        answer = localWorkspaceAnswer(text,snapshot.value) || (guideSources.length ? 'Relevant Runway guidance' : 'I couldn’t find a matching Runway guide. Try a workspace name or a shorter question.');
      }
    } else {
      if (citedNotes.length) {
        await notesEditor.value.confirmSelection(citedNotes);
        if (controller.signal.aborted) return;
        if (outboundContext.value !== shared) throw new Error('Your selected sources changed. Review the updated preview before sending.');
      }
      const messages = assistantMessages(turns.value.filter(turn => !turn.localAction && !turn.evidenceScope), text);
      const model = (models.value[selected] || '').trim();
      const response = await apiFetch('/api/assistant', {method:'POST',signal:controller.signal,
        body:JSON.stringify({action:'chat',provider:selected,messages,...(model ? {model} : {}),...(shared ? {context:shared} : {})})});
      answer = (await response.json()).reply;
      if (typeof answer !== 'string' || !answer.trim()) throw new Error('The provider returned an empty reply. Try again.');
    }
    if (controller.signal.aborted) return;
    threads.value[selected] = [...(threads.value[selected] || []), {
      question:text, answer, sources:guideSources, context:shared, evidenceScope:privateScope, evidence:citedEvidence, notes:citedNotes,
    }];
    drafts.value[selected] = '';
    attach.value = false;
    scrollToLast();
  } catch (cause) {
    if (!controller.signal.aborted) errors.value[selected] = cause.message || 'Could not send this question.';
  } finally { pending.value = null; controller = null; }
}
function questionKey(event) {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && event.keyCode !== 229) {
    event.preventDefault();
    if (!event.repeat) send();
  }
}
function openWorkspace(id) {
  if (id !== 'home' && !workspaceTool(id)) return;
  closeDialog();
  setActivePanelTab(id);
}
function viewLaunchLogs(id, target) {
  openWorkspace('runs');
  openSetupLogs(target === 'linode-docker-cattle', id);
}
function selectMatchingEvidence(event) {
  evidenceSelection.value = event.target.checked ? evidenceMatches.value.map(row => row.id) : [];
}
function showEvidence(source) {
  if (openInvestigationEvidence(source)) closeDialog();
  else sourceError.value = 'This saved source changed. Ask again to see the current version.';
}
function draftCases(turn, index) {
  if (!assistantPlanTarget.value) return;
  const lines = turn.answer.split(/\r?\n/);
  const list = lines.filter(line => /^\s*(?:\d+[.)]|[-*+•])\s+/.test(line));
  caseDraft.value = {index, target:{...assistantPlanTarget.value}, text:parseCaseTitles(list.length ? list.join('\n') : turn.answer).join('\n')};
  caseError.value = '';
  nextTick(() => caseField.value?.focus());
}
function reviewCases() {
  if (caseProblem.value || !proposed.value.length || !caseDraft.value) return;
  const result = sendAssistantCaseTitles(caseDraft.value.target.id,caseDraft.value.text);
  if (!result.ok) { caseError.value = result.error || 'The selected package is no longer available.'; return; }
  caseDraft.value = null;
  closeDialog();
}
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <button ref="launcher" type="button" class="panel-nav-anchor ra-launch" aria-label="Open Runway assistant" title="Runway assistant" aria-haspopup="dialog" :aria-expanded="opened" aria-controls="runway-assistant-dialog" @click="openDialog">
    <Icon name="chat"/><span class="panel-nav-anchor-label">Ask</span>
  </button>
  <Teleport to="body">
    <dialog id="runway-assistant-dialog" ref="dialog" class="ra-dialog" aria-labelledby="runway-assistant-title" @cancel.prevent="closeDialog" @keydown.stop>
      <div v-if="opened" class="ra-shell">
        <header class="ra-head">
          <div class="ra-title"><span class="ra-symbol"><Icon name="chat"/></span><h2 id="runway-assistant-title">Runway assistant</h2></div>
          <button type="button" class="ra-icon-button" aria-label="Close assistant" @click="closeDialog"><Icon name="close"/></button>
        </header>
        <div class="ra-mode">
          <label>Answer with <select v-model="provider" :disabled="!!pending"><option v-for="mode in assistantModes" :key="mode.id" :value="mode.id">{{mode.label}}</option></select></label>
          <button v-if="turns.length" type="button" class="ra-link" :disabled="!!pending" @click="clearConversation">New chat</button>
        </div>
        <SavedNotes ref="notesEditor" :busy="!!pending" @notes="savedNotes=$event"/>
        <Connection v-if="!local" :key="provider" class="ra-connection" :provider="provider" :label="label" :model="models[provider]" :busy="!!pending" @available="ready=$event" @model="models[provider]=$event" @credentials-changed="clearCredentialHistory" @identity="checkIdentity"/>
        <div class="ra-scroll">
          <div v-if="!turns.length && !pending" class="ra-intro">
            <h3>{{local ? 'How can I help with Runway?' : 'What are you working on?'}}</h3>
            <p>{{local ? 'Search the built-in guides and jump straight to a workspace. This mode works offline.' : 'This conversation stays in this window. Sending a message shares recent turns in this chat with ' + label + '.'}}</p>
            <div v-if="local" class="ra-suggestions">
              <button v-for="example in suggestions" :key="example" type="button" @click="question=example; send()">{{example}} <span aria-hidden="true">↗</span></button>
            </div>
          </div>
          <ol class="ra-thread" aria-label="Conversation">
            <li v-for="(turn,index) in turns" :key="turn.key || provider + index">
              <div class="ra-question"><span class="ra-sr">You</span>{{turn.question}}</div>
              <div v-if="turn.followup" class="ra-question">{{turn.followup}}</div>
              <div v-if="turn.navigation" class="ra-navigation">
                <p>{{turn.navigation.length===1 ? 'Opened '+turn.navigation[0].label+'.' : 'Which workspace would you like to open?'}}</p>
                <button v-for="target in turn.navigation" :key="target.id" type="button" class="ra-link" @click="openWorkspace(target.id)">Open {{target.label}} →</button>
              </div>
              <LaunchCard v-else-if="turn.launch" :request="turn.launch" :review="turn.review" @runs="viewLaunchLogs" @setup="openWorkspace('setup')"/>
              <FixEnvironment v-else-if="turn.localAction" v-model:review="turn.review" :issue="turn.issue" :question="turn.question" @navigate="closeDialog"/>
              <div v-else class="ra-answer"><strong>{{label}}</strong>
                <p v-if="local">{{turn.answer}}</p>
                <MarkdownReply v-else :content="turn.answer" absolute-links-only aria-label="Assistant reply"/>
              </div>
              <ul v-if="turn.sources.length" class="ra-sources" aria-label="Runway guide sources">
                <li v-for="source in turn.sources" :key="source.source+source.title">
                  <strong>{{ source.title }}</strong><p>{{ source.excerpt }}</p>
                  <small>{{source.source}}</small>
                  <button v-if="source.workspace==='home' || workspaceTool(source.workspace)" type="button" class="ra-link" @click="openWorkspace(source.workspace)">Open {{ source.workspaceLabel || workspaceTool(source.workspace)?.label || 'Home' }} →</button>
                </li>
              </ul>
              <div v-if="turn.evidence?.length || turn.notes?.length" class="ra-evidence-sources" aria-label="Saved sources">
                <small>{{local ? 'Saved sources' : 'Saved sources sent with this turn'}}</small>
                <div v-for="(source,n) in turn.evidence" :key="source.id">
                  <button type="button" class="ra-link" @click="showEvidence(source)">[{{n+1}}] {{source.title}} →</button><small>{{source.source}}</small>
                </div>
                <button v-for="(note,n) in turn.notes" :key="note.id" type="button" class="ra-link" @click="notesEditor?.openNote(note.id)">[{{(turn.evidence?.length || 0)+n+1}}] Saved note →</button>
              </div>
              <details v-if="turn.context" class="ra-details"><summary>Context sent with this turn</summary><pre>{{turn.context}}</pre></details>
              <button v-if="!turn.localAction && turn.answer" type="button" class="ra-link ra-save-note" @click="notesEditor?.draftFromReply(turn.answer)">Save note</button>
              <button v-if="!local && !turn.localAction && assistantPlanTarget && caseDraft?.index!==index" type="button" class="ra-link" @click="draftCases(turn,index)">Draft test cases</button>
              <div v-if="caseDraft?.index===index" class="ra-case-draft">
                <label>Case titles for {{caseDraft.target.title}} <textarea :ref="el => caseField=el" v-model="caseDraft.text" rows="4" placeholder="One title per line"/></label>
                <p v-if="caseError || caseProblem" role="alert">{{caseError || caseProblem}}</p>
                <div><button type="button" class="ra-link" @click="caseDraft=null">Cancel</button><button type="button" class="ra-review" :disabled="!proposed.length || !!caseProblem" @click="reviewCases">Review {{proposed.length}} {{proposed.length===1?'case':'cases'}} in plan →</button></div>
              </div>
            </li>
            <li v-if="pending"><div class="ra-question">{{pending.question}}</div><p class="ra-working" role="status">Waiting for {{label}}…</p></li>
          </ol>
          <span ref="lastTurn"></span>
        </div>
        <form class="ra-compose" @submit.prevent="send">
          <p v-if="error || sourceError" class="ra-error" role="alert">{{error || sourceError}}</p>
          <template v-if="!local && !localCommand">
            <label class="ra-check"><input type="checkbox" v-model="attach" :disabled="!!pending"> Include Runway context and guide excerpts</label>
            <label v-if="evidenceMatches.length" class="ra-check ra-evidence-consent"><input type="checkbox" :checked="chosenEvidence.length>0" :disabled="!!pending" @change="selectMatchingEvidence"> Include saved case evidence from {{investigationEvidenceTarget?.title}} ({{evidenceMatches.length}})</label>
            <details v-if="chosenEvidence.length && evidenceMatches.length>1" class="ra-details">
              <summary>Choose excerpts · {{chosenEvidence.length}} selected</summary>
              <label v-for="source in evidenceMatches" :key="source.id" class="ra-check"><input type="checkbox" v-model="evidenceSelection" :value="source.id" :disabled="!!pending">{{source.title}}</label>
            </details>
            <details v-if="noteMatches.length" class="ra-details ra-note-consent">
              <summary>Include saved notes{{chosenNotes.length ? ' · '+chosenNotes.length+' selected' : ' ('+noteMatches.length+')'}}</summary>
              <label v-for="note in noteMatches" :key="note.id" class="ra-check"><input type="checkbox" v-model="noteSelection" :value="noteVersion(note)" :disabled="!!pending">{{note.text}}</label>
            </details>
            <details v-if="outboundContext" class="ra-details" open><summary>Preview what {{label}} receives</summary><pre>{{outboundContext}}</pre></details>
            <p v-if="contextTooLarge" class="ra-error" role="alert">Select fewer excerpts or notes to keep this message’s context within 16 KB.</p>
          </template>
          <label class="ra-sr" for="runway-assistant-question">Message to {{label}}</label>
          <textarea id="runway-assistant-question" ref="questionField" v-model="question" rows="3" :disabled="!!pending" :placeholder="local ? 'Ask about Runway…' : 'Message ' + label + '…'" @keydown="questionKey"/>
          <div class="ra-bottom"><span>{{local || localCommand ? 'On this device · ' + workspaceLabel : 'Sending to ' + label}}</span>
            <button v-if="pending" type="button" class="ra-send" @click="controller?.abort()">Stop</button>
            <button v-else type="submit" class="ra-send" :disabled="!question.trim() || contextTooLarge || (!local && !ready && !localCommand)">Send <Icon name="arrow"/></button>
          </div>
        </form>
        <p class="ra-sr" role="status" aria-live="polite">{{turns.length ? (turns.at(-1).localAction ? 'Runway' : label) + ' replied. ' + turns.length + ' replies in this conversation.' : ''}}</p>
      </div>
    </dialog>
  </Teleport>
</template>

<style scoped>
.ra-launch {
  color: var(--runway-accent);
}

.ra-dialog {
  position: fixed;
  inset: 12px 12px 12px auto;
  margin: 0;
  width: min(465px,calc(100vw - 24px));
  height: calc(100% - 24px);
  max-width: none;
  max-height: none;
  border: 1px solid var(--runway-border);
  border-radius: 14px;
  padding: 0;
  background: var(--runway-card);
  color: var(--runway-ink);
  box-shadow: 0 16px 60px #0003;
  overflow: hidden;
}

.ra-dialog::backdrop {
  background: rgb(13 23 23 / .22);
}

.ra-shell {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  font-size: 14px;
  line-height: 1.5;
}

.ra-head,.ra-mode,.ra-bottom,.ra-title,.ra-case-draft>div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.ra-head {
  padding: 16px 18px 12px;
}

.ra-title {
  justify-content: flex-start;
}

.ra-title h2 {
  font-size: 17px;
  font-weight: 680;
}

.ra-symbol {
  display: grid;
  place-items: center;
  background: var(--runway-accent-soft);
  color: var(--runway-accent);
  width: 32px;
  height: 32px;
  border-radius: 9px;
}

.ra-dialog .hl-icon,.ra-launch .hl-icon {
  width: 17px;
  height: 17px;
}

.ra-icon-button {
  padding: 8px;
  border-radius: 7px;
  color: var(--runway-muted);
}

.ra-icon-button:hover,.ra-suggestions button:hover {
  background: var(--runway-soft);
}

.ra-mode {
  padding: 0 18px 12px;
  border-bottom: 1px solid var(--runway-border);
  font-size: 12px;
}

.ra-mode label {
  display: flex;
  align-items: center;
  gap: 9px;
  color: var(--runway-muted);
}

.ra-mode select {
  color: var(--runway-ink);
  padding: 3px 5px;
  border-radius: 5px;
  background: var(--runway-soft);
  border: 1px solid var(--runway-border);
}

.ra-connection {
  padding: 10px 18px;
  border-bottom: 1px solid var(--runway-border);
}

.ra-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  padding: 16px 18px;
}

.ra-intro {
  margin: .7rem 0 1.25rem;
}

.ra-intro h3 {
  font-size: 19px;
  font-weight: 650;
  letter-spacing: -.02em;
}

.ra-intro p {
  margin: 6px 0;
  color: var(--runway-muted);
  font-size: 13px;
}

.ra-suggestions {
  margin-top: 14px;
  display: grid;
  justify-items: start;
  gap: 6px;
}

.ra-suggestions button {
  padding: 6px 10px;
  border-radius: 8px;
  border: 1px solid var(--runway-border);
  font-size: 12px;
  text-align: left;
}

.ra-suggestions span,.ra-link {
  color: var(--runway-accent);
}

.ra-evidence-sources {
  display: grid;
  gap: 4px;
  margin: 8px 0;
}

.ra-evidence-sources small {
  display: block;
  overflow-wrap: anywhere;
  color: var(--runway-muted);
}

.ra-navigation {
  display: grid;
  gap: 5px;
  margin: 10px 0;
}

.ra-thread,.ra-sources {
  list-style: none;
  margin: 0;
  padding: 0;
}

.ra-thread>li+li {
  margin-top: 20px;
}

.ra-question {
  width: fit-content;
  max-width: 93%;
  margin-left: auto;
  padding: 8px 12px;
  border-radius: 12px 12px 3px 12px;
  background: var(--runway-accent-soft);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.ra-answer {
  margin-top: 12px;
}

.ra-answer>strong,.ra-sources small,.ra-working {
  font-size: 11px;
  color: var(--runway-muted);
}

.ra-answer p,.ra-sources p {
  margin: 3px 0 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.ra-sources {
  display: grid;
  gap: 8px;
  margin: 8px 0;
}

.ra-sources li,.ra-case-draft {
  display: grid;
  gap: 3px;
  border: 1px solid var(--runway-border);
  border-radius: 9px;
  padding: 10px 12px;
  background: var(--runway-raised);
}

.ra-sources strong {
  font-size: 13px;
}

.ra-sources p {
  font-size: 12px;
  color: var(--runway-muted);
}

.ra-sources small {
  overflow-wrap: anywhere;
}

.ra-link,.ra-review {
  font-size: 12px;
  justify-self: start;
  font-weight: 600;
  text-align: left;
}

.ra-details {
  font-size: 12px;
  color: var(--runway-muted);
  margin: 5px 0;
}

.ra-details summary {
  cursor: pointer;
}

.ra-details pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 155px;
  overflow: auto;
  background: var(--runway-code);
  padding: 8px;
  border-radius: 5px;
  font-size: 11px;
}

.ra-compose {
  padding: 12px 18px 15px;
  border-top: 1px solid var(--runway-border);
  max-height: 52%;
  overflow: auto;
}

.ra-check {
  display: flex;
  gap: 7px;
  align-items: center;
  font-size: 12px;
  color: var(--runway-muted);
  margin-bottom: 6px;
}

.ra-compose textarea,.ra-case-draft textarea {
  display: block;
  width: 100%;
  min-height: 3.7rem;
  max-height: 150px;
  resize: vertical;
  border: 1px solid var(--runway-control);
  border-radius: 9px;
  background: var(--runway-input);
  color: var(--runway-ink);
  padding: 9px 10px;
  font: inherit;
}

.ra-bottom {
  margin-top: 7px;
  font-size: 11px;
  color: var(--runway-muted);
}

.ra-send,.ra-review {
  padding: 6px 11px;
  border-radius: 7px;
  background: var(--runway-accent);
  color: var(--runway-card);
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-weight: 650;
}

.ra-send:disabled,.ra-review:disabled {
  opacity: .5;
}

.ra-error,.ra-case-draft [role=alert] {
  color: var(--runway-error);
  font-size: 12px;
  margin-bottom: 6px;
}

.ra-case-draft {
  margin-top: 8px;
}

.ra-case-draft label {
  font-size: 12px;
}

.ra-case-draft textarea {
  margin: 5px 0;
}

.ra-sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0,0,0,0);
}

@media(max-width:560px) {
  .ra-dialog {
    inset: 0;
    width: 100%;
    height: 100%;
    border-radius: 0;
  }
}

@media(max-height:600px) {
  .ra-head {
    padding-block: 6px;
  }
  .ra-connection {
    max-height: 26%;
    overflow: auto;
  }
}
</style>
