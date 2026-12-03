<script setup>
import {computed, onBeforeUnmount, onMounted, ref} from 'vue';
import {apiFetch} from './store.js';

const props = defineProps({provider:{type:String,required:true}, label:{type:String,required:true}, model:{type:String,default:''}, busy:Boolean});
const emit = defineEmits(['available','model','credentialsChanged','identity']);
const chatgpt = computed(() => props.provider === 'chatgpt');
const status = ref(null), waiting = ref(false), error = ref(''), editing = ref(false);
const key = ref(''), remember = ref(false), account = ref('new'), savedAccount = ref('');
const usageURL = 'https://chatgpt.com/settings/usage';
const keyConsoles = {
  openai:'https://platform.openai.com/api-keys',
  anthropic:'https://platform.claude.com/settings/keys',
  gemini:'https://aistudio.google.com/apikey',
};
let alive = true, timer;
const controller = new AbortController();

async function post(payload) {
  const response = await apiFetch('/api/assistant', {method:'POST', signal:controller.signal, body:JSON.stringify(payload)});
  return response.json();
}
function apply(result) {
  if (!alive) return;
  if (chatgpt.value) {
    status.value = {configured:result.state === 'connected', source:'chatgpt', ...result};
    if (result.state === 'connected' && result.accountId) emit('identity',result.accountId);
    stopPolling();
    if (result.state === 'pending') timer = setTimeout(refresh, 2500);
    if (result.state === 'error') error.value = result.detail || 'Sign-in could not finish. Try again.';
  } else {
    const item = result.providers?.find(item => item.id === props.provider);
    if (!item) throw new Error('This provider is unavailable in this version of Runway.');
    status.value = {...item, warning:item.warning || result.warning};
  }
  emit('available', status.value.configured);
}
function stopPolling() { clearTimeout(timer); }
async function run(operation) {
  if (waiting.value || !alive) return;
  waiting.value = true;
  error.value = '';
  try { await operation(); }
  catch (cause) { if (alive) error.value = cause.message || 'Could not update the connection.'; }
  finally { if (alive) waiting.value = false; }
}
function refresh() {
  return run(async () => apply(await post({action:chatgpt.value ? 'chatgpt-status' : 'status'})));
}
async function openBrowser(url) {
  await apiFetch('/api/open-url', {method:'POST', signal:controller.signal, body:JSON.stringify({url})});
}
function signIn(accountId) {
  return run(async () => {
    emit('available',false);
    const result = await post({action:'chatgpt-start', ...(accountId ? {account:accountId} : {})});
    if (!alive) return;
    emit('credentialsChanged');
    const url = new URL(result.url);
    if (url.origin !== 'https://auth.openai.com' || url.username || url.password) throw new Error('Runway received an unexpected sign-in address.');
    await openBrowser(url.href);
    apply({state:'pending'});
  });
}
function connect() {
  return run(async () => {
    const result = await post({action:'connect',provider:props.provider,apiKey:key.value.trim(),remember:remember.value});
    if (!alive) return;
    key.value = '';
    editing.value = false;
    emit('credentialsChanged');
    apply(result);
  });
}
function forget() {
  stopPolling();
  return run(async () => {
    const result = await post(chatgpt.value ? {action:'chatgpt-forget'} : {action:'forget',provider:props.provider});
    if (!alive) return;
    key.value = '';
    emit('credentialsChanged');
    apply(chatgpt.value ? {state:'idle',...result} : result);
  });
}
onMounted(refresh);
onBeforeUnmount(() => { alive = false; stopPolling(); controller.abort(); key.value = ''; });
</script>

<template>
  <div class="ac">
    <p v-if="!status && waiting" role="status">Checking {{ label }} connection…</p>
    <template v-if="chatgpt && status">
      <div v-if="status.configured" class="ac-settings">
        <div class="ac-connected"><span>Using ChatGPT plan<span v-if="status.account"> · {{status.account}}</span></span>
          <button type="button" :aria-expanded="editing" :disabled="busy || waiting" @click="editing=!editing">Account settings</button>
        </div>
        <div class="ac-connected"><a :href="usageURL" target="_blank" rel="noreferrer" @click.prevent="run(() => openBrowser(usageURL))">Manage usage ↗</a></div>
        <template v-if="editing">
          <label>Switch ChatGPT account<select v-model="account">
            <option v-for="item in status.accounts" :key="item.id" :value="item.id" :disabled="item.id===status.accountId">{{item.label}}</option>
            <option value="new">Add another account</option>
          </select></label>
          <div class="ac-connected"><button type="button" :disabled="busy || waiting" @click="signIn(account)">Continue with selected account</button><button type="button" :disabled="busy || waiting" @click="forget">Disconnect</button></div>
        </template>
      </div>
      <div v-else-if="status.state === 'pending'">
        <p role="status">Finish signing in to ChatGPT in your browser.</p>
        <button type="button" class="ac-link" :disabled="waiting" @click="forget">Cancel sign-in</button>
      </div>
      <div v-else>
        <p>Eligible requests in Runway use your ChatGPT plan. Your conversation starts here.</p>
        <label v-if="status.accounts?.length">ChatGPT account<select v-model="savedAccount">
          <option value="">Last used account</option><option v-for="item in status.accounts" :key="item.id" :value="item.id">{{item.label}}</option><option value="new">Add another account</option>
        </select></label>
        <button type="button" class="ac-button" :disabled="waiting" @click="signIn(savedAccount)">{{status.planDisabled ? 'Enable ChatGPT plan usage ↗' : 'Continue with ChatGPT ↗'}}</button>
        <button v-if="status.planDisabled" type="button" class="ac-link" :disabled="busy || waiting" @click="forget">Disconnect</button>
      </div>
    </template>
    <template v-if="!chatgpt && status">
      <div class="ac-connected" v-if="status.configured">
        <span>{{ status.source === 'environment' ? 'Using environment API key' : status.source === 'keychain' ? 'API key in Keychain' : 'API key for this session' }}</span>
        <button type="button" :disabled="waiting || busy" :aria-expanded="editing" @click="editing=!editing">Connection settings</button>
      </div>
      <div v-if="!status.configured || editing" class="ac-settings">
        <p v-if="!status.configured">Connect a developer API key. Requests use your API account’s quota and billing settings.
          <a :href="keyConsoles[provider]" target="_blank" rel="noreferrer" @click.prevent="run(() => openBrowser(keyConsoles[provider]))">Get an API key ↗</a></p>
        <form v-if="!status.configured" @submit.prevent="connect">
          <label>API key<input type="password" v-model="key" autocomplete="off" autocapitalize="off" spellcheck="false" :disabled="waiting" required></label>
          <label v-if="status.rememberAvailable" class="ac-check"><input type="checkbox" v-model="remember" :disabled="waiting">Remember in macOS Keychain</label>
          <button type="submit" class="ac-button" :disabled="waiting || !key.trim()">Use API key</button>
        </form>
        <template v-else>
          <label>Model<input type="text" :value="model" :placeholder="status.model" :disabled="busy" maxlength="128" autocomplete="off" @input="emit('model',$event.target.value)"></label>
          <p v-if="status.source==='environment'">Change the environment key before starting Runway to use a different account.</p>
          <button v-else type="button" class="ac-link" :disabled="waiting || busy" @click="forget">Forget key</button>
        </template>
      </div>
    </template>
    <p v-if="chatgpt && status?.state==='idle' && status.detail" role="status">{{status.detail}}</p>
    <p v-if="status?.warning" role="status">{{status.warning}}</p>
    <p v-if="error" class="ac-error" role="alert">{{ error }} <button v-if="!waiting" type="button" @click="refresh">Check connection</button></p>
  </div>
</template>

<style scoped>
.ac {
  font-size: 12px;
  color: var(--runway-muted);
  line-height: 1.55;
}

.ac p {
  margin: 0 0 .45rem;
}

.ac form,.ac-settings {
  display: grid;
  gap: .45rem;
}

.ac-connected {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
}

.ac label {
  display: grid;
  gap: 3px;
  color: var(--runway-ink);
}

.ac label.ac-check {
  display: flex;
  align-items: center;
  gap: 7px;
}

.ac input:not([type=checkbox]) {
  border: 1px solid var(--runway-border);
  border-radius: 6px;
  background: var(--runway-input);
  padding: 6px 9px;
}

.ac a {
  color: var(--runway-accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.ac button {
  color: var(--runway-accent);
  font-weight: 600;
}

.ac .ac-button {
  padding: 5px 10px;
  border: 1px solid var(--runway-border);
  border-radius: 7px;
  justify-self: start;
  background: var(--runway-card);
}

.ac .ac-link {
  text-align: left;
  justify-self: start;
}

.ac .ac-error {
  margin-top: 6px;
  color: var(--runway-error);
}

.ac button:disabled {
  opacity: .55;
}
</style>
