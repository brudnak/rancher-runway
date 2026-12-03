<script setup>
import {computed} from 'vue';
import Icon from './HelmLabIcon.vue';
import {changeLaunchTarget, checkLaunchPlan, prepareLaunchPlan, respondToLaunchPlan} from './assistant-launch.mjs';

const props = defineProps({request:{type:Object, required:true}, review:{type:Object, required:true}});
const emit = defineEmits(['runs', 'setup']);
const busy = computed(() => ['starting','discarding','resolving'].includes(props.review.phase));
const target = computed({get:() => props.review.target, set:value => changeLaunchTarget(props.request, props.review, value)});
const finished = computed(() => ['started','discarded'].includes(props.review.phase));
const targetLabel = computed(() => props.review.target === 'linode-docker-cattle' ? 'Linode Docker' : 'AWS HA');
const build = computed(() => {
  const text = props.review.plan || '';
  const tag = text.match(/^Image build tag: (.+)$/m)?.[1];
  return tag && !tag.startsWith('not declared') ? tag : text.match(/^Selected image(?: tag)?: (.+)$/m)?.[1];
});
const preflight = computed(() => props.review.plan?.match(/^System chart preflight: (.+)$/m)?.[1]);
const location = computed(() => {
  const s = props.review.settings;
  if (!s) return '';
  return [s.region, s.servers ? s.servers+' RKE2 '+(s.servers === 1 ? 'server' : 'servers') : s.instance].filter(Boolean).join(' · ');
});
</script>

<template>
  <section class="launch-card" aria-label="Rancher launch">
    <div class="launch-heading">
      <span class="launch-icon"><Icon :name="review.runId ? 'check' : 'server'"/></span>
      <div><strong>Rancher <code>{{request.tag}}</code></strong>
        <div v-if="!finished" class="launch-meta">
          <select v-model="target" aria-label="Deployment target" :disabled="busy || review.phase==='disconnected'">
            <option value="ha-rke2">AWS HA</option><option value="linode-docker-cattle">Linode Docker</option>
          </select><span v-if="location"> · {{location}}</span>
        </div>
        <div v-else class="launch-meta">{{targetLabel}}<span v-if="review.runId"> · Run <code>{{review.runId}}</code></span></div>
      </div>
    </div>
    <p v-if="busy" role="status" class="launch-status"><span class="launch-spinner" aria-hidden="true"/>{{review.phase==='starting' ? 'Starting Rancher…' : review.phase==='discarding' ? 'Closing plan…' : 'Resolving build and checking requirements…'}}</p>
    <template v-if="review.phase==='ready'">
      <p v-if="build" class="launch-build"><span>Build</span> <code>{{build}}</code></p>
      <p v-if="review.settings?.prefix" class="launch-meta">Prefix <code>{{review.settings.prefix}}</code><template v-if="review.settings.key"> · EC2 key <code>{{review.settings.key}}</code></template><template v-if="review.settings.hostname"> · Host <code>{{review.settings.hostname}}</code></template></p>
      <p v-if="preflight" class="launch-preflight">{{preflight}}</p>
      <details><summary>Plan details</summary><pre>{{review.plan}}</pre></details>
    </template>
    <p v-if="review.phase==='custom'">{{review.count>1 ? 'Your Setup draft has '+review.count+' Ranchers.' : 'Your Setup draft has custom settings.'}} Replace it with one <code>{{request.tag}}</code> Rancher?</p>
    <p v-if="review.error" role="alert" class="launch-error">{{review.error}}</p>
    <div v-if="!busy" class="launch-actions">
      <template v-if="review.phase==='ready'">
        <button class="launch-primary" type="button" @click="respondToLaunchPlan(review,'start')"><Icon name="play"/>Start Rancher</button>
        <button type="button" @click="respondToLaunchPlan(review,'discard')">Discard</button>
      </template>
      <template v-else-if="review.runId"><span class="launch-meta" role="status">Provisioning started</span><button type="button" @click="emit('runs',review.runId,review.target)">View setup logs →</button></template>
      <span v-else-if="review.phase==='discarded'" class="launch-meta" role="status">Plan discarded</span>
      <template v-else>
        <button class="launch-primary" type="button" @click="review.phase==='disconnected' ? checkLaunchPlan(review) : prepareLaunchPlan(request,review,review.target,review.revision)">{{review.phase==='custom' ? 'Use one Rancher' : review.phase==='disconnected' ? 'Check plan' : 'Try again'}}</button>
        <button type="button" @click="emit('setup')">Open Setup</button>
      </template>
    </div>
  </section>
</template>

<style scoped>
.launch-card{display:grid;gap:10px;min-width:0;border:1px solid var(--runway-border);border-radius:12px;padding:14px;background:var(--runway-card);color:var(--runway-ink)}
.launch-heading,.launch-actions,.launch-status{display:flex;align-items:center;gap:10px}.launch-heading>div{min-width:0}.launch-heading strong{font-size:15px}.launch-icon{display:grid;place-items:center;align-self:start;width:34px;height:34px;flex:none;border-radius:9px;background:var(--runway-accent-soft);color:var(--runway-accent)}.launch-icon svg{width:18px;height:18px}
.launch-card p{margin:0;overflow-wrap:anywhere}.launch-meta,.launch-status,.launch-card details,.launch-build span{color:var(--runway-muted);font-size:12px}.launch-meta select{max-width:100%;font:inherit;color:var(--runway-ink);background:var(--runway-card);cursor:pointer}.launch-meta code{color:var(--runway-ink)}.launch-build{font-size:13px}.launch-build span{margin-right:4px}.launch-preflight{font-size:12px}
.launch-card summary{cursor:pointer;width:fit-content}.launch-card pre{margin-top:8px;padding:10px;max-height:220px;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;border-radius:6px;background:var(--runway-soft);font-size:11px}
.launch-error{color:var(--runway-error);font-size:13px}.launch-actions{flex-wrap:wrap}.launch-actions button{display:inline-flex;align-items:center;gap:7px;cursor:pointer;color:var(--runway-accent);font-size:13px;font-weight:600;padding:5px}.launch-actions .launch-primary{padding:7px 13px;border-radius:7px;background:var(--runway-accent);color:var(--runway-card)}.launch-primary svg{width:13px;height:13px}
.launch-spinner{width:12px;height:12px;flex:none;border:2px solid var(--runway-border);border-top-color:var(--runway-accent);border-radius:50%;animation:launch-spin 1s linear infinite}@keyframes launch-spin{to{transform:rotate(360deg)}}@media(prefers-reduced-motion:reduce){.launch-spinner{animation:none}}
</style>
