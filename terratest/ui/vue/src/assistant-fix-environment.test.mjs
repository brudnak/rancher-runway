import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {runInNewContext} from 'node:vm';
import {setImmediate} from 'node:timers/promises';
import test from 'node:test';
import {parseHTML} from 'linkedom';
import {isFixEnvironmentRequest, requestMatchesIssue, verifiedIssueBuilds} from './assistant-fix-environment.mjs';

const {window, document} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document, CustomEvent:window.CustomEvent, SVGElement:window.SVGElement, Element:window.Element});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const loader = registerHooks({load(url, context, next) {
  let source;
  if (url.endsWith('/AssistantFixEnvironment.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id:'issue-build', inlineTemplate:true}).content;
  } else if (url.endsWith('/store.js')) {
    source = `import {ref} from 'vue'; export const activeTab = ref('my-work');
      export const apiFetch = (...args) => globalThis.fetch(...args);
      export const setActivePanelTab = tab => {activeTab.value = tab;};`;
  } else return next(url, context);
  return {format:'module', source, shortCircuit:true};
}});
const {activeTab} = await import('./store.js');
const {useAssistantIssue, captureAssistantIssue} = await import('./assistant-issue-context.mjs');
const {default:Card} = await import('./AssistantFixEnvironment.vue');
const {createApp, effectScope, h, ref, nextTick} = await import('vue');
loader.deregister();

const issue = {url:'https://github.com/rancher/rancher/issues/42', title:'Cluster upgrade stalls', fixUrl:'https://github.com/rancher/rancher/pull/43'};
const tag = 'v2.16-head', registry = 'docker.io';
const image = (name, letter) => ({found:true, platform:'linux/amd64', reference:registry+'/rancher/'+name+':'+tag, platformDigest:'sha256:'+letter.repeat(64)});
function ready() {
  return {issue:{html_url:issue.url}, checkedAt:'2026-12-02T12:00:00Z', targetLine:'2.16', verdict:'ready', platform:'linux/amd64', linksComplete:true, prsComplete:true,
    prs:[{relationship:'fix', pull:{url:issue.fixUrl, merged:true, repository:'rancher/rancher'}}],
    builds:[{registry, tag, ready:true, requiredFixes:1, includedFixes:1, provenFixPRs:[issue.fixUrl], line:'2.16', server:image('rancher','a'), agent:image('rancher-agent','b'),
      matches:[{pr:issue.fixUrl, applicable:true, server:{verdict:'included'}, agent:{verdict:'included'}}]}]};
}

test('recognizes a local fix request and verifies the issue, both pins and all applicable fixes', () => {
  assert.equal(isFixEnvironmentRequest('Spin up an env with this fix'), true);
  assert.equal(isFixEnvironmentRequest('How do I write a test case?'), false);
  assert.equal(requestMatchesIssue('spin up an env with issue #44', issue.url), false);
  assert.equal(requestMatchesIssue('spin up an env for https://github.com/example/other/issues/42', issue.url), false);
  const report = ready();
  assert.equal(verifiedIssueBuilds(report, issue).length, 1);
  for (const change of [
    r => { r.issue.html_url += '1'; }, r => {r.builds[0].agent.platformDigest = '';},
    r => {r.builds[0].server.platform = 'linux/arm64';}, r => {r.targetLine='2.17';},
    r => {r.builds[0].includedFixes=0;}, r => {r.builds[0].matches[0].agent.verdict='unknown';},
    r => {r.linksComplete=false;}, r => {r.prs[0].pull.merged=false;},
    r => {Object.assign(r.builds[0], {requiredFixes:2, includedFixes:2, provenFixPRs:[issue.fixUrl,issue.fixUrl]});},
    r => {Object.assign(r.builds[0], {requiredFixes:2, includedFixes:2, provenFixPRs:[issue.fixUrl,issue.fixUrl+'1']});},
  ]) {
    const partial = structuredClone(report);
    change(partial);
    assert.deepEqual(verifiedIssueBuilds(partial, issue), []);
  }
  assert.deepEqual(verifiedIssueBuilds(report, {...issue, fixUrl:issue.fixUrl+'1'}), []);
  const another=structuredClone(report.builds[0]); another.agent=image('rancher-agent', 'c');
  report.builds.push(another);
  assert.equal(verifiedIssueBuilds(report, issue).length, 2);
});

const staticRoot = new URL('../../static/', import.meta.url), features = new URL('setup/', staticRoot);
const setupJS = [...readdirSync(features).sort().map(file => readFileSync(new URL(file, features),'utf8')), readFileSync(new URL('interactive_setup.js',staticRoot),'utf8')].join('\n');
function bootSetup(deploymentType) {
  const setupHTML = readFileSync(new URL('../../templates/interactive_setup.html', import.meta.url), 'utf8');
  const template = parseHTML(setupHTML).document;
  const root = template.getElementById('interactiveSetupRoot');
  document.body.append(root);
  document.getElementById('setup-data').textContent = JSON.stringify({embedded:true, deploymentType, versions:['v2.16.0','v2.15.0']});
  runInNewContext('(() => {\n'+setupJS+'\n})()', {document, window, AbortController, URLSearchParams, queueMicrotask, setTimeout, clearTimeout,
    fetch:async () => ({ok:true,json:async()=>({ready:true,items:[]})}), EventSource:class {close(){}}});
  root.dispatchEvent(new window.CustomEvent('rancher-control-panel-booting',{detail:{booting:false}}));
  return root;
}
function mount(t, fetcher, deployment='ha-rke2') {
  activeTab.value='my-work';
  const current = ref(issue);
  const scope = effectScope();
  scope.run(() => useAssistantIssue('my-work', () => current.value));
  const root = bootSetup(deployment);
  const host=document.createElement('div');
  globalThis.fetch=fetcher;
  const open = ref(true), review = ref(null), selectedIssue = captureAssistantIssue();
  const app=createApp({render:() => open.value ? h(Card, {
    issue:selectedIssue, question:'Spin up an env with this fix', review:review.value,
    'onUpdate:review':value => { review.value=value; },
  }) : null});
  app.mount(host);
  t.after(()=>{app.unmount();scope.stop();root.remove();});
  return {host, root, current, open};
}
const findButton = (host,label) => [...host.querySelectorAll('button')].find(el => el.textContent===label);

test('normal chat proposal populates reviewed AWS HA form values and leaves other rows untouched', async t => {
  const calls=[];
  const {host,root}=mount(t,async(path,opts)=>{
    calls.push([path, JSON.parse(opts.body)]);
    return Response.json(ready());
  });
  await setImmediate();
  assert.match(host.textContent,/Cluster upgrade stalls/);
  const button=findButton(host,'Review in AWS HA Setup');
  assert.ok(button);
  assert.equal(root.querySelector('[name=versions]').value,'v2.16.0');
  const picker = root.querySelector('#setupBuildPicker');
  picker.open = true;
  picker.close = () => { picker.open = false; };
  root.querySelector('#setupBuildPickerError').textContent = 'Prior lookup failed';
  button.click(); await nextTick();
  assert.equal(activeTab.value,'setup');
  const [server,other] = root.querySelectorAll('input[name=versions]');
  assert.equal(server.value, image('rancher','a').reference+'@'+image('rancher','a').platformDigest);
  assert.equal(root.querySelector('input[name=agentImages]').value,image('rancher-agent','b').reference+'@'+image('rancher-agent','b').platformDigest);
  assert.equal(other.value,'v2.15.0');
  assert.equal(root.dataset.phase,'editor');
  assert.equal(picker.open,false);
  assert.equal(root.querySelector('#setupBuildPickerError').textContent,'');
  assert.deepEqual(calls,[['/api/issue-readiness',{issueUrl:issue.url,expanded:false}]]);
});

test('an issue change cancels the pending scan and blocks its delayed response even after returning to the original', async t => {
  let release, signal;
  const {host,current}=mount(t,async(_path,opts)=>{signal=opts.signal;return new Promise(resolve=>{release=resolve;});});
  current.value={...issue,url:issue.url+'1'}; await nextTick();
  current.value=issue; await nextTick();
  assert.equal(signal.aborted,true);
  release(Response.json(ready())); await setImmediate();
  assert.match(host.textContent,/selected issue changed/);
  assert.equal(findButton(host,'Review in AWS HA Setup'),undefined);
});

test('a concurrent Setup edit invalidates the proposal before either field is replaced', async t=>{
  const {host,root}=mount(t,async()=>Response.json(ready()));
  await setImmediate();
  const field=root.querySelector('[name=versions]');
  field.value='v2.17.0'; field.dispatchEvent(new window.Event('input'));
  findButton(host,'Review in AWS HA Setup').click(); await nextTick();
  assert.equal(field.value,'v2.17.0');
  assert.match(host.textContent,/Setup changed/);
  assert.equal(activeTab.value,'my-work');
});

test('a Docker setup can explicitly switch to AWS HA without rewriting the original Docker plan', async t => {
  const {host,root}=mount(t,async()=>Response.json(ready()),'linode-docker-cattle');
  await setImmediate();
  const pick=findButton(host,'Review in AWS HA Setup');
  assert.ok(pick);
  const deployment=root.querySelector('#deploymentTypeInput');
  assert.equal(deployment.value,'linode-docker-cattle');
  pick.click(); await nextTick();
  assert.equal(deployment.value,'ha-rke2');
  assert.match(root.querySelector('input[name=versions]').value,/@sha256:/);
  const dockerButton = root.querySelector('#linodeDockerDeploymentBtn');
  assert.ok(dockerButton);
  dockerButton.click();
  assert.equal(deployment.value,'linode-docker-cattle');
  assert.deepEqual([...root.querySelectorAll('input[name=versions]')].map(el=>el.value),['v2.16.0','v2.15.0']);
});


test('reopening a completed review preserves its result until the tester checks again', async t => {
  let calls=0;
  const {host,open} = mount(t, async () => { calls++; return Response.json(ready()); });
  await setImmediate();
  assert.equal(calls,1);
  open.value=false; await nextTick();
  open.value=true; await setImmediate();
  assert.equal(calls,1);
  assert.ok(findButton(host,'Review in AWS HA Setup'));
  findButton(host,'Check again').click(); await setImmediate();
  assert.equal(calls,2);
});

test('closing Ask during a scan cancels it and reopening offers a deliberate retry', async t => {
  let calls=0, release, signal;
  const {host,open} = mount(t, async (_url,options) => {
    calls++; signal=options.signal;
    if(calls===1) return new Promise(resolve => { release=resolve; });
    return Response.json(ready());
  });
  open.value=false; await nextTick();
  assert.equal(signal.aborted,true);
  release(Response.json(ready())); await setImmediate();
  open.value=true; await setImmediate();
  assert.equal(calls,1);
  assert.ok(findButton(host,'Retry'));
  findButton(host,'Retry').click(); await setImmediate();
  assert.equal(calls,2);
  assert.ok(findButton(host,'Review in AWS HA Setup'));
});
