<script setup>
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue';
import Icon from './HelmLabIcon.vue';
import {writeTextToClipboard} from './clipboard.js';
import {apiFetch} from './store.js';
import {captureAssistantIssue} from './assistant-issue-context.mjs';

defineEmits(['dismiss']);

const clients = {
  codex: 'Codex',
  claude: 'Claude Code',
  vscode: 'VS Code',
  other: 'Other local MCP client',
};
const preferenceKey = 'runway.mcp.client';
function preferredClient() {
  try {
    const saved = window.localStorage.getItem(preferenceKey);
    if (Object.hasOwn(clients, saved)) return saved;
  } catch {}
  return '';
}
const initialClient = preferredClient();
const client = ref(initialClient || 'codex');
const connection = ref(null);
const registrationName = computed(() => connection.value?.registrationName || 'runway');
const loading = ref(false);
const error = ref('');
const feedback = ref('');
const registration = ref('');
const registrationError = ref('');
const manualOpen = ref(false);
const issue = computed(() => captureAssistantIssue());
const example = ref(issue.value ? 'issue' : 'connection');
const examples = computed(() => [
  ...(issue.value ? [{
    id: 'issue',
    label: 'This issue',
    task: 'find an environment with the fix for ' + issue.value.url + '. Show me the build evidence.',
  }] : []),
  {id:'connection', label:'Workspace overview', task:'show which workspace and version this chat uses, any active local operations, and my saved AWS cost estimates. Summarize how to review AWS and Linode cleanup and find issues ready to test.'},
  {id:'work', label:'My assigned work', task:'check what’s assigned to me and which fix I can test next.'},
  {id:'aws', label:'AWS cleanup', task:'list my AWS cleanup candidates and show me where to review them.'},
  {id:'linode', label:'Linode cleanup', task:'show my Linode resources and how to review one for cleanup.'},
  {id:'costs', label:'Saved AWS spend', task:'show my saved AWS cleanup cost estimates for this month and all time.'},
  {id:'head', label:'Latest Rancher head', task:'prepare the latest unversioned Rancher head. Show me the target and pinned images for approval.'},
]);
const activeExample = computed(() => examples.value.find(item => item.id === example.value) || examples.value[0]);
const activePrompt = computed(() => {
  if (!connection.value || conflict.value) {
    return `Use the MCP server connected to this Runway workspace to ${activeExample.value.task}`;
  }
  const server = registrationName.value === 'runway' ? 'Runway' : `the ${registrationName.value} MCP server`;
  return `Use ${server} to ${activeExample.value.task}`;
});
const useCommand = computed(() => client.value === 'codex' || client.value === 'claude');
const installedClient = computed(() => {
  if (!useCommand.value) return '';
  const value = connection.value?.clients?.[client.value];
  return typeof value === 'string' ? value.trim() : '';
});
const registered = computed(() => connection.value?.configuredClients?.[client.value] === true || ['connected', 'already_connected'].includes(registration.value));
const registering = computed(() => registration.value === 'connecting');
const conflict = computed(() => registration.value === 'conflict');
const copyLabel = computed(() => useCommand.value && !conflict.value ? 'command' : 'configuration');
const instructions = computed(() => {
  if (conflict.value) return 'To keep the existing connection, add these server settings under a different name in your client.';
  if (useCommand.value) return 'Run this command once in Terminal, then open a new session in your client.';
  if (client.value === 'vscode') return `Add the ${registrationName.value} entry to the servers object in your VS Code mcp.json, then start the server.`;
  return `Add the ${registrationName.value} entry to mcpServers in your client’s settings, then reload its MCP servers.`;
});
function shellArgument(value) {
  return /^[a-z0-9_./:=+-]+$/i.test(value) ? value : "'" + value.replaceAll("'", "'\\''") + "'";
}
const config = computed(() => {
  if (!connection.value) return '';
  const {command, args} = connection.value;
  if (conflict.value) return JSON.stringify({command, args}, null, 2);
  if (useCommand.value) {
    const binary = installedClient.value || client.value;
    const registration = client.value === 'codex' ? ['mcp', 'add', registrationName.value, '--'] : ['mcp', 'add', '--scope', 'user', '--transport', 'stdio', registrationName.value, '--'];
    return [binary, ...registration, command, ...args].map(shellArgument).join(' ');
  }
  if (client.value === 'vscode') return JSON.stringify({servers:{[registrationName.value]:{type:'stdio',command,args}}}, null, 2);
  return JSON.stringify({mcpServers:{[registrationName.value]:{command,args}}}, null, 2);
});
watch(client, selected => {
  feedback.value = '';
  registration.value = '';
  registrationError.value = '';
  manualOpen.value = false;
  try { window.localStorage.setItem(preferenceKey, selected); } catch {}
});
watch(activeExample, () => { feedback.value = ''; });
watch(issue, current => {
  if (!current && example.value === 'issue') example.value = 'connection';
});

const controller = new AbortController();
async function load() {
  if (loading.value) return;
  loading.value = true;
  error.value = '';
  try {
    const response = await apiFetch('/api/assistant/connection', {signal:controller.signal, cache:'no-store'});
    const info = await response.json();
    if (!info || typeof info.command !== 'string' || !info.command.trim() || !Array.isArray(info.args) || !info.args.every(arg => typeof arg === 'string')) {
      throw new Error('Missing command');
    }
    connection.value = info;
    if (!initialClient && client.value === 'codex' && !info.clients?.codex && info.clients?.claude) client.value = 'claude';
  } catch {
    if (!controller.signal.aborted) error.value = 'Runway couldn’t read the connection settings for this workspace.';
  } finally {
    loading.value = false;
  }
}
onMounted(load);
onBeforeUnmount(() => controller.abort());

async function registerClient() {
  if (!installedClient.value || registering.value || registered.value || conflict.value) return;
  const selected = client.value;
  registration.value = 'connecting';
  registrationError.value = '';
  feedback.value = '';
  try {
    const response = await apiFetch('/api/assistant/connection', {method:'POST', body:JSON.stringify({client:selected})});
    const {status} = await response.json();
    if (!['connected', 'already_connected'].includes(status)) throw new Error('Runway could not verify the registration.');
    if (client.value === selected) {
      connection.value.configuredClients = {...connection.value.configuredClients, [selected]:true};
      registration.value = status;
    }
  } catch (cause) {
    if (client.value !== selected) return;
    registration.value = cause?.status === 409 ? 'conflict' : 'failed';
    registrationError.value = cause?.message || 'Runway could not add this connection.';
    manualOpen.value = true;
  }
}

async function copy(text, label) {
  feedback.value = '';
  try {
    await writeTextToClipboard(text);
    feedback.value = label + ' copied.';
  } catch {
    feedback.value = 'Clipboard unavailable. Select the text and copy it manually.';
  }
}
</script>

<template>
  <section id="runway-ai-connection" class="ai-connect" role="dialog" aria-labelledby="runway-ai-title" aria-describedby="runway-ai-intro">
    <header>
      <span class="ai-icon"><Icon name="plug"/></span>
      <h2 id="runway-ai-title">AI connections</h2>
      <button type="button" class="ai-close" aria-label="Close AI connections" @click="$emit('dismiss')"><Icon name="close"/></button>
    </header>
    <p id="runway-ai-intro">Your AI can use this workspace even when Runway is closed. Choose a client on this computer that supports local MCP servers.</p>
    <div class="ai-row">
      <label for="runway-ai-client">AI client</label>
      <select id="runway-ai-client" v-model="client" :disabled="registering"><option v-for="(label, id) in clients" :key="id" :value="id">{{label}}</option></select>
    </div>
    <p v-if="error" role="alert">{{error}} <button type="button" class="ai-retry" @click="load">Try again</button></p>
    <p v-else-if="loading" role="status">Reading workspace settings…</p>
    <template v-else-if="config">
      <template v-if="installedClient">
        <p v-if="!registered" id="ai-register-help">Add this workspace as the local MCP server named <code>{{registrationName}}</code> in your {{clients[client]}} user settings.</p>
        <button type="button" class="ai-copy ai-primary" :aria-describedby="registered ? undefined : 'ai-register-help'" :aria-busy="registering"
          :disabled="registering || registered || conflict" @click="registerClient">
          <Icon :name="registered ? 'check' : 'plug'"/>
          {{registering ? 'Connecting…' : registered ? 'Configured in ' + clients[client] : 'Connect to ' + clients[client]}}
        </button>
        <p v-if="registered" role="status">{{registration === 'connected' ? 'Workspace added.' : 'This workspace is already configured.'}} Open a new conversation in {{clients[client]}} and try the prompt below.</p>
        <p v-if="registrationError" role="alert">{{registrationError}}</p>
        <button type="button" class="ai-manual-toggle" :aria-expanded="manualOpen" aria-controls="ai-manual-setup" @click="manualOpen = !manualOpen">
          {{conflict ? 'Server settings' : 'Manual setup'}}<Icon name="chevron"/>
        </button>
      </template>
      <div v-show="!installedClient || manualOpen" id="ai-manual-setup">
        <p>{{instructions}}</p>
        <pre tabindex="0" aria-label="Runway connection configuration"><code>{{config}}</code></pre>
        <button type="button" class="ai-copy" :class="{'ai-primary': !installedClient}" @click="copy(config, copyLabel === 'command' ? 'Command' : 'Configuration')">
          <Icon name="copy"/>Copy {{copyLabel}}
        </button>
      </div>
    </template>
    <div class="ai-starter">
      <div class="ai-row">
        <label for="runway-ai-example">Try in your AI</label>
        <select id="runway-ai-example" v-model="example"><option v-for="item in examples" :key="item.id" :value="item.id">{{item.label}}</option></select>
      </div>
      <p class="ai-prompt">{{activePrompt}}</p>
      <button type="button" class="ai-copy" @click="copy(activePrompt, 'Prompt')"><Icon name="copy"/>Copy prompt</button>
    </div>
    <p v-if="feedback" role="status" class="ai-feedback">{{feedback}}</p>
  </section>
</template>

<style scoped>
.ai-connect {
  position: absolute;
  right: clamp(8px, 2vw, 32px);
  top: calc(100% + 6px);
  box-sizing: border-box;
  width: min(430px, calc(100vw - 16px));
  max-height: calc(100dvh - 115px);
  overflow-y: auto;
  overscroll-behavior: contain;
  border: 1px solid var(--runway-border);
  border-radius: 14px;
  background: var(--runway-card);
  color: var(--runway-ink);
  box-shadow: 0 18px 55px #0004;
  padding: 18px;
  font-size: 13px;
}
header, .ai-row, .ai-icon, .ai-copy, .ai-close { display: flex; align-items: center; gap: 8px; }
header h2 { margin: 0; font-size: 17px; font-weight: 650; }
.ai-icon { padding: 7px; border-radius: 9px; background: var(--runway-accent-soft); color: var(--runway-accent); }
.ai-close { margin-left: auto; padding: 6px; border-radius: 6px; color: var(--runway-muted); }
.ai-close:hover { background: var(--runway-raised); }
p { margin: 10px 0; line-height: 1.55; color: var(--runway-muted); }
.ai-row { justify-content: space-between; flex-wrap: wrap; }
.ai-row label { font-weight: 650; }
select { max-width: 100%; padding: 5px 7px; border: 1px solid var(--runway-border); border-radius: 6px; background: var(--runway-card); color: inherit; font: inherit; }
pre { max-height: 10rem; overflow: auto; margin: 0 0 8px; padding: 11px; border: 1px solid var(--runway-border); border-radius: 8px; background: var(--runway-soft); font-size: 11.5px; line-height: 1.52; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
code { font-family: ui-monospace, SFMono-Regular, monospace; }
.ai-copy { border: 1px solid var(--runway-border); border-radius: 7px; padding: 6px 10px; font-weight: 600; }
.ai-copy:disabled { cursor: default; }
.ai-manual-toggle { display: inline-flex; align-items: center; gap: 4px; margin-top: 10px; color: var(--runway-muted); }
.ai-manual-toggle[aria-expanded=true] :deep(svg) { transform: rotate(180deg); }
.ai-copy:not(:disabled):hover { background: var(--runway-raised); }
.ai-primary { background: var(--runway-accent-soft); color: var(--runway-accent); }
.ai-connect .ai-copy :deep(svg) { width: 14px; height: 14px; }
.ai-starter { margin-top: 16px; border-top: 1px solid var(--runway-border); padding-top: 14px; }
.ai-prompt { color: var(--runway-ink); overflow-wrap: anywhere; user-select: text; }
.ai-retry { text-decoration: underline; color: var(--runway-accent); }
.ai-feedback { margin-bottom: 0; }
select:focus-visible, pre:focus-visible { outline: 2px solid var(--runway-accent); outline-offset: 2px; }
@media(max-width:760px) { .ai-connect { max-height: calc(100dvh - 175px); } }
</style>
