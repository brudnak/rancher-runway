import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';
import {runInNewContext} from 'node:vm';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {setImmediate,setTimeout as delay} from 'node:timers/promises';
import {parseHTML} from 'linkedom';
import {compileScript,parse} from '@vue/compiler-sfc';
import {assistantMessages,assistantNavigationTargets} from './assistant-chat.mjs';
import {assistantLaunchRequest} from './assistant-launch.mjs';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis,{window,document:window.document,Document:window.Document,Element:window.Element,SVGElement:window.SVGElement,CustomEvent:window.CustomEvent});
Object.defineProperty(window.HTMLElement.prototype,Symbol.toStringTag,{value:'HTMLElement'});
window.HTMLElement.prototype.showModal = function() {this.setAttribute('open','');};
window.HTMLElement.prototype.close = function() {this.removeAttribute('open');};
let focused;
window.HTMLElement.prototype.focus = function() {focused=this;};
const hook = registerHooks({
  load(url,context,next) {
    if (/\/(RunwayAssistant|AssistantConnection|IssuePackageMarkdown|AssistantSavedNotes|AssistantLaunchCard)\.vue$/.test(url)) {
      const {descriptor}=parse(readFileSync(new URL(url),'utf8'));
      return {format:'module',shortCircuit:true,source:compileScript(descriptor,{id:'assistant',inlineTemplate:true}).content};
    }
    if (url.endsWith('/AssistantFixEnvironment.vue')) return {format:'module',shortCircuit:true,source:"import {h} from 'vue'; export default {props:['issue','question'],render:()=>h('div','Preparation review')}"};
    if (url.endsWith('.vue')) return {format:'module',shortCircuit:true,source:'export default {render:()=>null}'};
    if (url.endsWith('/store.js')) return {format:'module',shortCircuit:true,source:`import {ref} from 'vue'; export const activeTab=ref('packages'),state=ref({clusters:{items:[{token:'NEVER SEND'}]},workspace:{runs:[]}});export const openSetupLogs=(linode,runId)=>{globalThis.openedLaunchLog={linode,runId};};export const apiFetch=(...args)=>globalThis.fetch(...args);export const setActivePanelTab=id=>{activeTab.value=id;};`};
    return next(url,context);
  }
});
const {createApp,nextTick} = await import('vue');
const {default:Assistant} = await import('./RunwayAssistant.vue');
const {activeTab} = await import('./store.js');
const {registerAssistantPlanTarget} = await import('./issue-package-assistant-handoff.mjs');
hook.deregister();

async function flush() {await setImmediate(); await nextTick();}
function button(host, name) {return [...host.querySelectorAll('button')].find(b=>b.textContent.trim()===name);}
async function press(b) {assert.ok(b && !b.disabled); if (b.getAttribute('type') === 'submit') b.closest('form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
  else b.click();
  await flush();}
async function input(field,value) {field.value=value;field.dispatchEvent(new window.Event('input',{bubbles:true}));await flush();}
async function mode(dialog,value) {
  const select=dialog.querySelector('.ra-mode select');
  for (const option of select.options) option.selected=false;
  [...select.options].find(o=>o.value===value).selected=true;
  select.dispatchEvent(new window.Event('change',{bubbles:true}));await flush();
}
async function mount(t,request,localNotes=()=>({notes:[]})) {
  activeTab.value='packages';
  globalThis.fetch=async (path,opts)=>{
    const payload=JSON.parse(opts.body);
    const result=path==='/api/assistant' && payload.action==='notes-list' ? await localNotes() : await request(path,payload,opts);
    return Response.json(result);
  };
  const host=document.createElement('div'); document.body.append(host);
  const app=createApp(Assistant);app.mount(host);
  t.after(()=>{app.unmount();host.remove();});
  const trigger=host.querySelector('button');
  await press(trigger);
  const dialog=document.querySelector('#runway-assistant-dialog');
  return {dialog,trigger,field:()=>dialog.querySelector('#runway-assistant-question')};
}
const providers=[
  {id:'openai',source:'session',configured:true,model:'model-a'},
  {id:'gemini',source:'environment',configured:true,model:'model-b'},
  {id:'anthropic',source:'none',configured:false,model:'model-c',rememberAvailable:true},
];

test('head launch intent keeps version qualifiers and leaves questions and unrelated actions in chat', () => {
  assert.deepEqual(assistantLaunchRequest('Can you spin up a head Rancher?'), {tag:'head', target:''});
  assert.deepEqual(assistantLaunchRequest('Deploy Rancher 2.16-head on Linode Docker'), {tag:'2.16-head', target:'linode-docker-cattle'});
  for (const text of ['How do I spin up a head Rancher?', 'Do not launch a head Rancher', 'Launch head if the PR is merged',
    'Spin up a head Rancher with this fix', 'Latest head just head', 'Launch Rancher head and destroy the old one']) {
    assert.equal(assistantLaunchRequest(text), null, text);
  }
});

for (const scenario of ['AWS HA', 'Linode Docker', 'multiple rows', 'change target', 'change target in chat', 'expired approval', 'missing key', 'resolver error']) {
  test('inline head launch · '+scenario, async t => {
    const deployment = scenario === 'Linode Docker' ? 'linode-docker-cattle' : 'ha-rke2';
    const prompt = scenario === 'Linode Docker' ? 'Launch Rancher head on Linode Docker' : 'can you spin up a head rancher';
    const setupHTML = readFileSync(new URL('../../templates/interactive_setup.html', import.meta.url), 'utf8');
    const root = parseHTML(setupHTML).document.getElementById('interactiveSetupRoot');
    root.querySelector('#setupForm').action = '/setup-editor/submit';
    const workspace = document.createElement('section');
    workspace.id = 'setupTabPanel'; workspace.append(root); document.body.append(workspace);
    t.after(() => workspace.remove());
    const tfVars = Object.fromEntries([...root.querySelectorAll('[data-tf-var]')].map(el => [el.dataset.tfVar, 'fixture']));
    root.querySelector('#setup-data').textContent = JSON.stringify({embedded:true, deploymentType:deployment, versions:scenario === 'multiple rows' ? ['v2.16.0','v2.15.0'] : ['v2.16.0'], linodeRegion:'us-west',linodeType:'g6-standard-6',
      config:{bootstrapPassword:'fixture-only', tfVars:{...tfVars,aws_region:'us-east-2',aws_pem_key_name:scenario === 'missing key' ? '' : 'qa-key',aws_prefix:'qa'}, userFirstName:'Test', userLastName:'User', linodeSSHRootPassword:'TestFixture-2026!!'}});
    window.HTMLElement.prototype.getClientRects = () => [];
    window.HTMLElement.prototype.scrollIntoView = () => {};
    window.matchMedia = () => ({matches:false});
    const traffic = [];
    let sequence = 0, snapshot = {phase:'editor'}, approved=0;
    const staticDir = new URL('../../static/', import.meta.url), features = new URL('setup/', staticDir);
    const script = [...readdirSync(features).sort().map(name => readFileSync(new URL(name, features), 'utf8')),
      readFileSync(new URL('interactive_setup.js', staticDir), 'utf8')].join('\n');
    class FixtureFormData extends URLSearchParams {
      constructor(form) {
        super();
        for (const el of form.querySelectorAll('[name]')) {
          if (!el.disabled && (el.type !== 'checkbox' || el.checked)) this.append(el.name, el.value || '');
        }
      }
    }
    runInNewContext('(() => {'+script+'\n})()', {document, window, URLSearchParams, FormData:FixtureFormData, AbortController, queueMicrotask,
      setTimeout, clearTimeout, CustomEvent:window.CustomEvent, HTMLElement:window.HTMLElement, EventSource:class {close(){}},
      fetch:async (url, options) => {
        if (url.includes('/api/readiness')) return Response.json({ready:true, items:[]});
        if (url.includes('/state?')) return Response.json(snapshot);
        const form = new URLSearchParams(options.body); traffic.push(form);
        if (!form.has('action')) {
          const reviewId = 'resolved-'+(++sequence);
          snapshot = scenario === 'resolver error' ? {phase:'editor', reviewId, error:'Registry has no image for head.'} :
            {phase:'review', plan:'HA 1\nRequested Rancher: head\nSelected image: rancher/rancher:head\nImage build tag: master-abcd123', reviewId, logs:[]};
          return Response.json({status:'resolving',reviewId});
        }
        if (snapshot.reviewId !== form.get('reviewId')) return new Response('Plan changed in Setup.', {status:409,headers:{'X-Runway-Review-Expired':'true'}});
        snapshot = {phase:'editor'};
        if (form.get('action') === 'cancel') return Response.json({status:'cancel'});
        approved++;
        return Response.json({runId:'fixture-run',deploymentType:deployment});
      }});
    root.dispatchEvent(new window.CustomEvent('rancher-control-panel-booting', {detail:{booting:false}}));
    const confirmation = document.getElementById('confirmModal');
    assert.equal(confirmation.parentElement, document.body);
    t.after(() => confirmation.remove());
    const providerCalls = [];
    const {dialog, field} = await mount(t, (_path, payload) => {
      providerCalls.push(payload);
      return payload.action === 'status' ? {providers} : {reply:'Ready.'};
    });
    await mode(dialog,'openai');
    for (const text of [prompt, 'Latest head just head', 'you cant launch it?']) {
      await input(field(),text);
      await press(button(dialog,'Send'));
    }
    assert.equal(dialog.querySelectorAll('.launch-card').length, 1);
    const card = () => dialog.querySelector('.launch-card');
    assert.equal(root.parentElement, workspace);
    assert.equal(confirmation.parentElement, document.body);
    assert.equal(document.querySelectorAll('dialog[open]').length,1);
    assert.equal(approved,0);
    if (scenario === 'missing key' || scenario === 'resolver error') {
      assert.match(card().querySelector('[role=alert]').textContent,scenario === 'missing key' ? /key pair/i : /no image/);
      assert.ok(!button(card(),'Start Rancher'));
      assert.equal(traffic.length, scenario === 'missing key' ? 0 : 1);
      assert.ok(confirmation.classList.contains('hidden'));
      await press(button(card(),'Open Setup'));
      assert.equal(activeTab.value,'setup');
      return;
    }
    if (scenario === 'multiple rows') {
      assert.equal(traffic.length,0);
      assert.match(card().textContent,/draft has 2 Ranchers/);
      assert.deepEqual([...root.querySelectorAll('input[name=versions]')].map(el=>el.value),['v2.16.0','v2.15.0']);
      await press(button(card(),'Use one Rancher'));
    }
    assert.deepEqual(traffic.map(form=>form.getAll('versions')), [['head']]);
    assert.equal(traffic[0].get('deploymentType'),deployment);
    assert.match(card().textContent,/master-abcd123/);
    assert.ok(!card().querySelector('details').open);
    assert.match(card().textContent, deployment === 'ha-rke2' ? /us-east-2.*3 RKE2 servers/s : /us-west.*g6-standard-6/s);
    await press(dialog.querySelector('[aria-label="Close assistant"]'));
    await press(document.querySelector('.ra-launch'));
    assert.equal(traffic.length,1);
    if (scenario === 'expired approval') {
      snapshot = {phase:'review',reviewId:'someone-elses-plan'};
      await press(button(card(),'Start Rancher'));
      assert.equal(approved,0);
      assert.match(card().querySelector('[role=alert]').textContent,/replaced/);
      assert.ok(!button(card(),'Start Rancher'));
      return;
    }
    if (scenario.startsWith('change target')) {
      if (scenario === 'change target in chat') {
        await input(field(),'Use Linode instead'); await press(button(dialog,'Send'));
      } else {
        const selector=card().querySelector('select');
        for (const option of selector.options) option.selected=option.value==='linode-docker-cattle';
        selector.dispatchEvent(new window.Event('change',{bubbles:true})); await flush();
      }
      assert.equal(traffic[1].get('action'),'cancel');
      assert.equal(traffic[1].get('reviewId'),'resolved-1');
      assert.equal(traffic[2].get('deploymentType'),'linode-docker-cattle');
      assert.equal(approved,0);
    }
    await press(button(card(),'Start Rancher'));
    assert.equal(approved,1);
    assert.equal(traffic.at(-1).get('reviewId'),'resolved-'+sequence);
    assert.match(card().textContent,/fixture-run/);
    assert.ok(button(card(),'View setup logs →'));
    assert.equal(root.parentElement,workspace);
    assert.deepEqual(providerCalls.map(request=>request.action),['status','status']);
    await input(field(),'Explain what Terraform does'); await press(button(dialog,'Send'));
    assert.doesNotMatch(JSON.stringify(providerCalls.at(-1)), /fixture-run|fixture-only|resolved-\d|master-abcd123|qa-key/);
    await press(button(card(),'View setup logs →'));
    assert.equal(activeTab.value,'runs');
    assert.deepEqual(globalThis.openedLaunchLog,{runId:'fixture-run',linode:deployment==='linode-docker-cattle' || scenario.startsWith('change target')});
  });
}

test('the local guide opens over the current workspace, restores focus and retains an unsent question',async t=>{
  const {dialog,trigger,field}=await mount(t,()=>assert.fail('offline guide made a network request'));
  assert.equal(activeTab.value,'packages');
  assert.equal(focused,field());
  await input(field(),'Which workspace am I in?');
  await press(button(dialog,'Send'));
  assert.match(dialog.textContent,/Current workspace: Issue Packages/i);
  await input(field(),'Half-written question');
  await press(dialog.querySelector('[aria-label="Close assistant"]'));
  assert.equal(focused,trigger);
  await press(trigger);
  assert.equal(field().value,'Half-written question');
  const go=dialog.querySelector('.ra-sources button');
  if(go) {await press(go);assert.equal(dialog.hasAttribute('open'),false);}
});

test('remote chat isolates providers, sends previewed context only with the selected turn, and exposes explicit editable case handoff',async t=>{
  const posts=[],received=[];
  const unregister=registerAssistantPlanTarget({id:'test-plan',title:'Regression plan'},text=>{received.push(text);return {ok:true};}); t.after(unregister);
  const {dialog,field}=await mount(t,(path,payload)=>{
    assert.equal(path,'/api/assistant');posts.push(payload);
    return payload.action==='status' ? {providers} : {reply:'Suggested cases\n- Confirm admission\n- Verify the downgrade'};
  });
  await mode(dialog,'openai');
  await input(field(),'Suggest two regression cases');
  await press(button(dialog,'Send'));
  const first=posts.at(-1);
  assert.deepEqual(first,{action:'chat',provider:'openai',messages:[{role:'user',content:'Suggest two regression cases'}]});
  assert.equal(dialog.querySelector('[aria-label="Assistant reply"] li').textContent,'Confirm admission');
  const addCase=button(dialog,'Draft test cases');
  await press(addCase);
  assert.deepEqual(received,[]);
  assert.equal(dialog.querySelector('.ra-case-draft textarea').value,'Confirm admission\nVerify the downgrade');
  await input(dialog.querySelector('.ra-case-draft textarea'),'Check the upgrade');
  await press(button(dialog,'Review 1 case in plan →'));
  assert.deepEqual(received,['Check the upgrade']);
  assert.equal(dialog.hasAttribute('open'),false);
  await press(document.querySelector('.ra-launch'));
  await input(field(),'Which package is open?');
  const check=dialog.querySelector('.ra-check input');
  check.checked=true;check.dispatchEvent(new window.Event('change',{bubbles:true}));await flush();
  const preview=dialog.querySelector('.ra-compose pre').textContent;
  assert.match(preview,/Current Runway workspace: Issue Packages/i);
  await press(button(dialog,'Send'));
  assert.equal(posts.at(-1).context,preview);
  assert.doesNotMatch(JSON.stringify(posts.at(-1)),/NEVER SEND|Regression plan/);
  await mode(dialog,'gemini');
  await input(field(),'Only this provider sees this');
  await press(button(dialog,'Send'));
  assert.deepEqual(posts.at(-1).messages,[{role:'user',content:'Only this provider sees this'}]);
  assert.equal(posts.at(-1).context,undefined);
});

test('preparing a fixed environment is a local action and stays out of subsequent cloud chat history',async t=>{
  const posts=[];
  const {dialog,field}=await mount(t,(path,payload)=>{posts.push(payload);return payload.action==='status' ? {providers} : {reply:'Ready'};});
  await mode(dialog,'openai');
  await input(field(),'Spin up an env with the fix for #123');
  await press(button(dialog,'Send'));
  assert.match(dialog.textContent,/Preparation review/);
  assert.deepEqual(posts.map(item=>item.action),['status']);
  await input(field(),'Tell me about Runway');
  await press(button(dialog,'Send'));
  assert.deepEqual(posts.at(-1).messages,[{role:'user',content:'Tell me about Runway'}]);
});

test('API keys use their own connection operation and a failed or cancelled send preserves the editable prompt',async t=>{
  const posts=[];let connected=false;
  const {dialog,field}=await mount(t,(path,payload,opts)=>{
    posts.push(payload);
    const list=()=>({providers:providers.map(p=>p.id==='anthropic' && connected ? {...p,configured:true,source:'session'} : p)});
    if(payload.action==='status')return list();
    if(payload.action==='connect'){connected=true;return list();}
    return new Promise((_,reject)=>opts.signal.addEventListener('abort',()=>reject(new Error('cancelled')),{once:true}));
  });
  await mode(dialog,'anthropic');
  await input(field(),'Drafted before connecting');
  const keyField=dialog.querySelector('input[type=password]');
  await input(keyField,'test-credential');
  keyField.closest('form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true})); await flush();
  assert.deepEqual(posts.at(-1),{action:'connect',provider:'anthropic',apiKey:'test-credential',remember:false});
  assert.equal(dialog.querySelector('input[type=password]'),null);
  assert.equal(field().value,'Drafted before connecting');
  await input(field(),'Keep my draft when stopped');
  dialog.querySelector('.ra-compose').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await flush();
  await press(button(dialog,'Stop'));
  assert.equal(field().value,'Keep my draft when stopped');
  assert.doesNotMatch(JSON.stringify(posts.at(-1)),/test-credential/);
});

test('a ChatGPT connection opens only the intended provider sign-in URL through Runway',async t=>{
  const requests=[];
  const {dialog}=await mount(t,(path,payload)=>{
    requests.push([path,payload]);
    if(payload.action==='chatgpt-status')return {state:'idle'};
    if(payload.action==='chatgpt-start')return {url:'https://auth.openai.com/oauth/authorize?state=fixture'};
    assert.equal(path,'/api/open-url');return {};
  });
  await mode(dialog,'chatgpt');
  assert.match(dialog.textContent,/Eligible requests in Runway use your ChatGPT plan/);
  await press(button(dialog,'Continue with ChatGPT ↗'));
  assert.equal(requests.at(-1)[0],'/api/open-url');
  assert.match(dialog.textContent,/Finish signing in/);
});

test('explicit navigation runs offline across the whole registry and asks which Builds workspace the tester wants',async t=>{
  const {workspaceTools}=await import('./home-workspace.mjs');
  for(const tool of workspaceTools) assert.deepEqual(assistantNavigationTargets('Open the '+tool.label+' page.',workspaceTools).map(x=>x.id),[tool.id]);
  for(const prompt of ['How do I open Runs?', 'Do not open Runs', 'Show me clusters that failed', 'Open Setup and start a run']) {
    assert.deepEqual(assistantNavigationTargets(prompt,workspaceTools),[]);
  }
  const posts=[];
  const {dialog,field,trigger}=await mount(t,(path,payload)=>{posts.push(payload);return {providers};});
  await mode(dialog,'anthropic');
  await input(field(),'Please go to builds');
  await press(button(dialog,'Send'));
  assert.equal(activeTab.value,'packages');
  await press(button(dialog,'Open PR Image Check →'));
  assert.equal(activeTab.value,'pr-builds');
  await press(trigger);
  await input(field(),'Show me the Image Lookup workspace');
  await press(button(dialog,'Send'));
  assert.equal(activeTab.value,'images');
  assert.equal(dialog.hasAttribute('open'),false);
  assert.deepEqual(posts.map(item=>item.action),['status','status']);
});

test('chat history respects provider byte and message budgets without orphaned turns',()=>{
  const turns=Array.from({length:40},(_,i)=>({question:'Q'+i,answer:'A'+i}));
  const messages=assistantMessages(turns,'Next');
  assert.equal(messages.length,23);
  assert.equal(messages[0].role,'user');
  assert.equal(messages.at(-1).content,'Next');
  assert.deepEqual(assistantMessages([{question:'old',answer:'🌱'.repeat(4200)}],'new'),[{role:'user',content:'new'}]);
  assert.throws(()=>assistantMessages([],'🌱'.repeat(4200)),/16 KB/);
});

test('only the explicitly attached preview sends the currently open issue',async t=>{
  const {effectScope,ref} = await import('vue');
  const {useAssistantIssue} = await import('./assistant-issue-context.mjs');
  const issue=ref({url:'https://github.com/acme/rancher/issues/14',title:'First issue',fixUrl:'https://github.com/acme/fixes/pull/7',notes:'private text'});
  const posts=[];
  const {dialog,field}=await mount(t,(path,payload)=>{posts.push(payload);return payload.action==='status' ? {providers} : {reply:payload.context?.includes('First issue') ? 'Echo: First issue https://github.com/acme/rancher/issues/14' : 'Seen.'};});
  const scope=effectScope();
  scope.run(()=>useAssistantIssue('packages',()=>issue.value));
  t.after(()=>scope.stop());
  await input(field(),'Which issue is open?');
  await press(button(dialog,'Send'));
  assert.match(dialog.textContent,/First issue/);
  assert.equal(posts.length,0);
  await mode(dialog,'openai');
  await input(field(),'Summarize the issue I’m looking at');
  await press(button(dialog,'Send'));
  assert.doesNotMatch(JSON.stringify(posts.at(-1)),/First issue|acme\/|private text/);
  await input(field(),'Summarize the issue I’m looking at');
  const attach=dialog.querySelector('.ra-check input');
  attach.checked=true;attach.dispatchEvent(new window.Event('change',{bubbles:true}));await flush();
  const preview=()=>dialog.querySelector('.ra-compose pre').textContent;
  assert.match(preview(),/First issue[\s\S]*https:\/\/github.com\/acme\/fixes\/pull\/7/);
  await press(button(dialog,'Send'));
  assert.match(dialog.querySelector('.ra-thread').textContent,/Echo: First issue/);
  await input(field(),'What changed?');
  await selectCheckbox(attach);
  activeTab.value='runs';await flush();
  assert.equal(dialog.querySelector('.ra-compose pre'),null);
  assert.equal(Boolean(attach.checked),false);
  assert.doesNotMatch(dialog.querySelector('.ra-thread').textContent,/Echo: First issue/);
  activeTab.value='packages';
  issue.value={url:'https://github.com/acme/rancher/issues/15',title:'Second issue',fixUrl:'https://example.invalid/private'};
  await flush();
  assert.equal(Boolean(attach.checked),false);
  await selectCheckbox(attach);
  const shared=preview();
  assert.match(shared,/issues\/15[\s\S]*Second issue/);
  assert.doesNotMatch(shared,/First issue|private|fixes\/pull\/7/);
  await press(button(dialog,'Send'));
  assert.equal(posts.at(-1).context,shared);
  assert.doesNotMatch(JSON.stringify(posts.at(-1).messages),/First issue|issues\/14/);
  issue.value=null;
  await input(field(),'What changed?');
  attach.checked=true;attach.dispatchEvent(new window.Event('change',{bubbles:true}));await flush();
  assert.doesNotMatch(preview(),/Selected GitHub issue|Second issue/);
});

async function evidenceConsent(dialog) {
  for(let i=0;i<80;i++) {
    const control=dialog.querySelector('.ra-evidence-consent input');
    if(control) return control;
    await delay(10);
  }
  assert.fail('Saved evidence consent did not appear');
}

async function selectCheckbox(element) {
  assert.ok(element);
  element.checked=true;
  element.dispatchEvent(new window.Event('change',{bubbles:true}));
  await flush();
}

test('case and session citations stay local until reviewed and never leak into a different issue or later provider history',async t=>{
  const {effectScope,ref}=await import('vue');
  const {useAssistantEvidencePackage}=await import('./assistant-investigation-evidence.mjs');
  const {issuePackageIntent}=await import('./issue-packages-store.mjs');
  const makePackage=(id,marker)=>({
    id,revision:'v1',issueUrl:'https://github.com/qa/test/issues/'+(id==='A'?1:2),
    title:'Investigation '+id,cases:[{id:'a',title:'Edited plan after the run',expected:'CURRENT-PLAN'}],
    notes:'NEVER-SHARE',sessions:[
      {id:'finished',status:'completed',finishedAt:'2026-12-01T12:05:00Z',
        cases:[{id:'a',title:'Check upgrade',expected:marker},{id:'b',title:'Check reboot',expected:'Other assertion'}],
        results:[{caseId:'a',outcome:'failed'},{caseId:'b',outcome:'passed'}]},
      {id:'running',status:'active',cases:[{id:'a',title:'ACTIVE-SESSION'}],results:[]},
    ],
  });
  const item=ref(makePackage('A','FROZEN-ONE'));
  const scope=effectScope();scope.run(()=>useAssistantEvidencePackage(()=>item.value));t.after(()=>scope.stop());
  const posts=[];
  const {dialog,field,trigger}=await mount(t,(path,payload)=>{
    posts.push(payload);
    return payload.action==='status' ? {providers} : {reply:payload.context?.includes('FROZEN-ONE')?'FROZEN-ONE returned by provider':'OK'};
  });
  const q='What did we test last time for this issue?';
  await input(field(),q);
  await press(button(dialog,'Send'));
  assert.match(dialog.querySelector('.ra-answer').textContent,/Check upgrade[\s\S]*failed[\s\S]*FROZEN-ONE/);
  assert.doesNotMatch(dialog.textContent,/ACTIVE-SESSION|CURRENT-PLAN|NEVER-SHARE/);
  assert.equal(posts.length,0);
  await press(dialog.querySelector('.ra-evidence-sources button'));
  assert.deepEqual(issuePackageIntent.value,{packageId:'A',sessionId:'finished',caseId:'a'});
  await press(trigger);
  await mode(dialog,'openai');
  await input(field(),q);
  await selectCheckbox(dialog.querySelector('.ra-check input'));
  await press(button(dialog,'Send'));
  assert.doesNotMatch(JSON.stringify(posts.at(-1)),/FROZEN-ONE|Check upgrade|NEVER-SHARE/);
  await input(field(),q);
  await selectCheckbox(await evidenceConsent(dialog));
  let preview=dialog.querySelector('.ra-compose pre').textContent;
  assert.match(preview,/completed session finished[\s\S]*FROZEN-ONE/);
  const second=dialog.querySelectorAll('.ra-compose details label input')[1];
  assert.ok(second);
  second.checked=false;second.dispatchEvent(new window.Event('change',{bubbles:true}));await flush();
  preview=dialog.querySelector('.ra-compose pre').textContent;
  assert.doesNotMatch(preview,/Check reboot/);
  await press(button(dialog,'Send'));
  assert.equal(posts.at(-1).context,preview);
  await input(field(),q);
  await selectCheckbox(await evidenceConsent(dialog));
  await input(field(),q+' ');
  assert.equal(Boolean((await evidenceConsent(dialog)).checked),false);
  await selectCheckbox(await evidenceConsent(dialog));
  item.value=makePackage('B','FROZEN-TWO');
  await flush();
  assert.equal(Boolean((await evidenceConsent(dialog)).checked),false);
  assert.doesNotMatch(dialog.textContent,/FROZEN-ONE/);
  await press(button(dialog,'Send'));
  assert.doesNotMatch(JSON.stringify(posts.at(-1)),/FROZEN-ONE|FROZEN-TWO|Check upgrade/);
  await mode(dialog,'gemini');
  await input(field(),q);await press(button(dialog,'Send'));
  assert.doesNotMatch(JSON.stringify(posts.at(-1)),/FROZEN-ONE|FROZEN-TWO/);
});

test('a saved note is searchable offline and shared only in the selected message after its revision is rechecked',async t=>{
  let list=[{id:'n1',text:'Zephyr NOTE-MARKER needs a second validation',revision:'v1'}];
  const posts=[];
  const {dialog,field}=await mount(t,(path,payload)=>{
    posts.push(payload);
    return payload.action==='status' ? {providers} : {reply:payload.context?.includes('NOTE-MARKER')?'NOTE-MARKER echoed':'OK'};
  },()=>({notes:list}));
  await input(field(),'Zephyr');await press(button(dialog,'Send'));
  assert.match(dialog.querySelector('.ra-answer').textContent,/NOTE-MARKER/);
  assert.equal(posts.length,0);
  await mode(dialog,'openai');
  await input(field(),'Zephyr');await selectCheckbox(dialog.querySelector('.ra-check input'));
  await press(button(dialog,'Send'));assert.doesNotMatch(JSON.stringify(posts.at(-1)),/NOTE-MARKER/);
  await input(field(),'Zephyr');await selectCheckbox(dialog.querySelector('.ra-note-consent input'));
  const preview=dialog.querySelector('.ra-compose pre').textContent;
  assert.match(preview,/Saved note \[n1\][\s\S]*NOTE-MARKER/);
  await press(button(dialog,'Send'));assert.equal(posts.at(-1).context,preview);
  await input(field(),'Follow up');await press(button(dialog,'Send'));
  assert.doesNotMatch(JSON.stringify(posts.at(-1)),/NOTE-MARKER/);
  await input(field(),'Zephyr');await selectCheckbox(dialog.querySelector('.ra-note-consent input'));
  list=[{...list[0],revision:'v2',text:'Zephyr CHANGED-MARKER'}];
  const count=posts.length;await press(button(dialog,'Send'));
  assert.equal(posts.length,count);
  assert.equal(field().value,'Zephyr');
  assert.match(dialog.querySelector('.ra-compose [role=alert]').textContent,/changed|review/i);
  assert.equal(dialog.querySelector('.ra-note-consent input').checked,false);
});

test('a late private reply is discarded after the selected package revision changes',async t=>{
  const {effectScope,ref}=await import('vue');
  const {useAssistantEvidencePackage}=await import('./assistant-investigation-evidence.mjs');
  const pkg=ref({id:'plan',title:'First revision',revision:'v1',cases:[{id:'verify',title:'Smoke case',expected:'Private checkpoint'}]});
  const scope=effectScope();scope.run(()=>useAssistantEvidencePackage(()=>pkg.value));t.after(()=>scope.stop());
  let finish, signal;
  const {dialog,field}=await mount(t,(_path,payload,options)=>{
    if(payload.action==='status') return {providers};
    signal=options.signal;
    return new Promise(resolve=>{finish=resolve;});
  });
  await mode(dialog,'openai');
  await input(field(),'Which cases are in the current plan?');
  await selectCheckbox(await evidenceConsent(dialog));
  await press(button(dialog,'Send'));
  assert.equal(signal.aborted,false);
  pkg.value={...pkg.value,revision:'v2'};
  await flush();
  assert.equal(signal.aborted,true);
  finish({reply:'OLD-ANSWER'});
  await flush();
  assert.doesNotMatch(dialog.textContent,/OLD-ANSWER/);
  assert.equal(field().value,'Which cases are in the current plan?');
});

test('a runtime identity question distinguishes unknown runtime evidence from passing written expectations',async t=>{
  const posts=[];
  const {dialog,field}=await mount(t,(path,payload)=>{posts.push(payload);return payload.action==='status' ? {providers} : {reply:'Unknown.'};});
  const query='Did the chart test run on the new head image?';
  await input(field(),query);await press(button(dialog,'Send'));
  assert.match(dialog.textContent,/runtime image identity is unknown/i);
  assert.match(dialog.textContent,/Frozen environment/);
  assert.equal(posts.length,0);
  await mode(dialog,'openai');await input(field(),query);
  const attach=dialog.querySelector('.ra-check input');
  attach.checked=true;attach.dispatchEvent(new window.Event('change',{bubbles:true}));await flush();
  const preview=dialog.querySelector('.ra-compose pre').textContent;
  assert.match(preview,/unknown from saved case text/i);
  await press(button(dialog,'Send'));
  assert.equal(posts.at(-1).context,preview);
});

test('explicit save and remember commands open a local editable draft in any chat mode',async t=>{
  const posts=[];
  const {dialog,field}=await mount(t,(_path,payload)=>{
    posts.push(payload);
    if (payload.action==='status') return {providers};
    if (payload.action==='notes-save') return {notes:[{id:'n1',revision:'r1',text:payload.text}]};
    return {reply:'A regular chat response.'};
  });
  const panel=dialog.querySelector('.sn');
  await input(field(),'Save a note: Use a three-node downstream for upgrade smoke tests.');
  await press(button(dialog,'Send'));
  assert.equal(panel.querySelector('textarea').value,'Use a three-node downstream for upgrade smoke tests.');
  assert.equal(dialog.querySelectorAll('.ra-thread li').length,0);
  assert.deepEqual(posts,[]);
  await press(button(panel,'Cancel'));

  await mode(dialog,'openai');
  await input(field(),'Remember that I prefer k3s for smoke tests');
  await press(button(dialog,'Send'));
  assert.equal(field().value,'');
  assert.equal(panel.querySelector('textarea').value,'I prefer k3s for smoke tests');
  assert.deepEqual(posts.map(post=>post.action),['status']);
  await input(panel.querySelector('textarea'),'Use k3s for smoke tests and RKE2 for upgrades.');
  await input(field(),'Save a note: Keep a second example.');
  await press(button(dialog,'Send'));
  assert.equal(field().value,'Save a note: Keep a second example.');
  assert.match(panel.querySelector('[role=status]').textContent,/open note/);
  await press(button(panel,'Save note'));
  assert.deepEqual(posts.at(-1),{action:'notes-save',text:'Use k3s for smoke tests and RKE2 for upgrades.'});
  await input(field(),'Do you remember that configuration?');
  await press(button(dialog,'Send'));
  assert.deepEqual(posts.at(-1).messages,[{role:'user',content:'Do you remember that configuration?'}]);
  assert.equal(panel.querySelector('textarea'),null);
  await mode(dialog,'anthropic');
  await input(field(),'Save note: Edited offline before connecting.');
  await press(button(dialog,'Send'));
  assert.equal(panel.querySelector('textarea').value,'Edited offline before connecting.');
  assert.equal(posts.filter(post=>post.action==='chat').length,1);
});

test('explicit memory lookup opens the full local list or a filtered list in a disconnected provider', async t => {
  const posts = [];
  const notes = ['Use k3s on Linode.', 'Check Fleet on upgrades.', 'Pin RKE2.', 'Check the agent image.']
    .map((text, i) => ({id:'n' + i, revision:'r1', text}));
  const {dialog, field} = await mount(t, (_path, payload) => {
    posts.push(payload);
    return payload.action === 'status' ? {providers} : {reply:'Provider reply'};
  }, () => ({notes}));
  await mode(dialog, 'anthropic');
  const rows = () => [...dialog.querySelectorAll('.sn-content')].map(row => row.textContent);
  await input(field(), 'What do you remember about me?');
  await press(button(dialog, 'Send'));
  assert.deepEqual(rows(), notes.map(note => note.text));
  await input(field(), 'Show my saved notes about Linode k3s');
  await press(button(dialog, 'Send'));
  assert.deepEqual(rows(), [notes[0].text]);
  await input(field(), 'Search my notes for AKS');
  await press(button(dialog, 'Send'));
  assert.match(dialog.querySelector('.sn').textContent, /No notes match/);
  await input(field(), 'Remember that we use k3s.');
  await press(button(dialog, 'Send'));
  await input(field(), 'What do I have saved?');
  await press(button(dialog, 'Send'));
  assert.match(dialog.querySelector('.sn textarea').value, /we use k3s/);
  assert.equal(field().value, 'What do I have saved?');
  assert.deepEqual(posts.map(post => post.action), ['status']);
  await press(button(dialog.querySelector('.sn'), 'Cancel'));
  await mode(dialog, 'openai');
  await input(field(), 'What do you remember about the last issue we discussed?');
  await press(button(dialog, 'Send'));
  assert.deepEqual(posts.at(-1).messages, [{role:'user', content:'What do you remember about the last issue we discussed?'}]);
  assert.equal(posts.at(-1).context, undefined);
});
