import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {setImmediate,setTimeout} from 'node:timers/promises';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document:window.document, Document:window.Document, Element:window.Element,
  SVGElement:window.SVGElement, CustomEvent:window.CustomEvent, localStorage:{getItem:() => null}});
// Vue template refs should treat Linkedom elements as native DOM objects.
Object.defineProperty(window.HTMLElement.prototype, Symbol.toStringTag, {value:'HTMLElement'});
window.location = new URL('http://runway.test/');
const selectValue = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, 'value');
Object.defineProperty(window.HTMLSelectElement.prototype, 'value', {...selectValue, set(value) {
  for (const option of this.options) option.selected = option.value === value;
}});
Object.defineProperty(window.HTMLElement.prototype,'open',{get(){return this.hasAttribute('open');}, set(value){this.toggleAttribute('open',Boolean(value));}});
let focused;
window.HTMLElement.prototype.focus = function () {focused=this;};
window.HTMLElement.prototype.showModal = function () {this.setAttribute('open', '');};
window.HTMLElement.prototype.close = function () {this.removeAttribute('open');};
window.setInterval = () => 0;
globalThis.fetch = async () => Response.json({});

const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default {render: () => null}';
  if (/\/(IssuePackagesPanel|IssuePackageTitleComposer|IssuePackagePlanStorage|IssuePackageCaseEditor)\.vue$/.test(url)) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id:'test', inlineTemplate:true}).content;
  }
  return {format:'module', source, shortCircuit:true};
}});
const {createApp, nextTick} = await import('vue');
const {default:Panel} = await import('./IssuePackagesPanel.vue');
const {activeTab} = await import('./store.js');
const {issuePackageIntent} = await import('./issue-packages-store.mjs');
const {assistantPlanTarget,sendAssistantCaseTitles}=await import('./issue-package-assistant-handoff.mjs');
hook.deregister();

async function mountPanel(t) {
  activeTab.value = 'packages';
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(Panel);
  app.mount(host);
  const unmount=()=>{if(host.isConnected){app.unmount();host.remove();}};
  t.after(unmount);
  await setImmediate();
  return {host,unmount};
}

function localAPI(savedPackage=null, recovery={revision:''}){
  let pkg=savedPackage, draft=recovery;
  const actions=[];
  globalThis.fetch=async(path, options={})=>{
    if(path==='/api/cluster-workspaces')return Response.json({items:[]});
    assert.equal(path,'/api/issue-packages');
    const request=JSON.parse(options.body||'{}');
    actions.push(request.action||'list');
    switch(request.action){
      case undefined: return Response.json({packages:pkg?[pkg]:[], library:{buckets:[],unfiled:pkg?[pkg.id]:[]}});
      case 'create':
        pkg={...request,id:'offline-package',revision:'1',status:'planning',cases:[],sessions:[],evidence:[]};
        return Response.json({package:pkg});
      case 'draft-read': return Response.json({draft,currentPlanFingerprint:pkg.revision});
      case 'draft-write':
        draft={...request.draft,revision:'saved-draft'};
        return Response.json({draft,currentPlanFingerprint:pkg.revision});
      case 'update':
        pkg={...pkg,cases:request.cases,revision:String(Number(pkg.revision)+1)};
        return Response.json({package:pkg,currentPlanFingerprint:pkg.revision});
      case 'plan-folder': return Response.json({folder:{}});
      case 'plan-git-status': return Response.json({});
      default: throw new Error('Offline fixture cannot perform '+request.action);
    }
  };
  return {actions,get pkg(){return pkg;},get draft(){return draft;}};
}
const emptyPlan={id:'existing-plan',title:'Saved offline investigation',revision:'1',status:'planning',cases:[],sessions:[],evidence:[]};
const caseText=(title,id)=>({title,id,preconditions:'',expected:'',steps:[],automation:'manual',selection:[],automationUrl:''});
const button=(host,label)=>[...host.querySelectorAll('button')].find(el=>el.textContent.trim()===label);
async function enterPlan(t){
  issuePackageIntent.value={packageId:emptyPlan.id};
  const mounted=await mountPanel(t);
  const {host}=mounted;
  [...host.querySelectorAll('.tp-view-nav button')].find(el=>el.textContent.startsWith('Test plan')).click();
  await nextTick();
  return mounted;
}
async function type(field,value){
  field.value=value;
  field.dispatchEvent(new window.Event('input',{bubbles:true}));
  await nextTick();
}
async function enter(field,modifiers={}){
  const event=Object.assign(new window.Event('keydown',{bubbles:true,cancelable:true}),{key:'Enter',...modifiers});
  field.dispatchEvent(event);
  await setImmediate();
}

test('write a complete first case offline and checkpoint it once with the keyboard', async t=>{
  const api=localAPI();
  const {host}=await mountPanel(t);
  host.querySelector('.tp-new').click();
  await nextTick();
  const form=host.querySelector('form.tp-create');
  assert.ok(form,'New issue package opens the local form immediately');
  await type(form.querySelector('input[required]'),'Offline investigation');
  form.dispatchEvent(new window.Event('submit',{cancelable:true}));
  await setImmediate();

  const title=host.querySelector('.pce-title textarea');
  assert.ok(title,'The first case opens inline without a dialog');
  assert.equal(focused,title);
  assert.equal(document.querySelector('dialog[open]'),null);
  assert.equal(button(host,'Save plan').disabled,true);
  await type(title,'Verify');
  assert.equal(host.querySelector('.pce-title textarea'),title);
  await type(title,'Verify restored plan');
  await enter(title);
  const steps=host.querySelector('.pce-steps textarea');
  assert.equal(focused,steps);
  await type(steps,'Open the restored plan\nInspect the case list');
  const expected=host.querySelector('.pce-expected textarea');
  await type(expected,'All expected cases appear');
  assert.equal(host.querySelector('details.pce-setup').hasAttribute('open'),false);
  assert.equal(api.actions.includes('update'),false);
  await enter(expected,{ctrlKey:true});
  assert.equal(api.pkg.cases.length,1);
  assert.equal(api.pkg.cases[0].title,'Verify restored plan');
  assert.deepEqual(api.pkg.cases[0].steps.map(step=>step.instruction),['Open the restored plan','Inspect the case list']);
  assert.equal(api.pkg.cases[0].expected,'All expected cases appear');
  assert.equal(api.actions.filter(action=>action==='update').length,1);
  assert.deepEqual(api.actions.filter(action=>action.startsWith('plan-git')),[]);

  const files=host.querySelector('details.plan-storage');
  assert.match(files.querySelector('summary').textContent,/Files & repository/);
  files.open=true;files.dispatchEvent(new window.Event('toggle'));
  await setImmediate();
  assert.ok(api.actions.includes('plan-git-status'));
  assert.ok(button(files,'Link repository'));
});

test('visiting an existing empty plan creates no draft or placeholder case',async t=>{
  const api=localAPI(emptyPlan);
  const {host}=await enterPlan(t);
  assert.ok(host.querySelector('.pce-title textarea'));
  assert.equal(button(host,'Save plan').disabled,true);
  assert.deepEqual(api.actions,['list','draft-read']);
});

test('paste multiple titles, return to an unfinished list, then add and save them together',async t=>{
  const api=localAPI({...emptyPlan,cases:[caseText('Existing case','original')]});
  const {host}=await enterPlan(t);
  button(host,'Add case').click();await nextTick();
  assert.equal(host.querySelector('.pce-title textarea').value,'');
  button(host,'Cancel new case').click();await nextTick();
  assert.equal(host.querySelector('.pce-title textarea').value,'Existing case');
  assert.equal(button(host,'Save plan').disabled,true);

  button(host,'Paste case titles').click();await nextTick();
  let composer=document.querySelector('dialog.title-composer[open]');
  await type(composer.querySelector('textarea'),'1. Owner can edit\n- Viewer can read');
  composer.dispatchEvent(new window.Event('cancel',{cancelable:true}));await nextTick();
  assert.equal(document.querySelector('dialog[open]'),null);
  assert.equal(focused,button(host,'Resume title list'));
  button(host,'Resume title list').click();await nextTick();
  composer=document.querySelector('dialog.title-composer[open]');
  assert.match(composer.querySelector('textarea').value,/Viewer can read/);
  await enter(composer.querySelector('textarea'),{metaKey:true});
  assert.equal(document.querySelector('dialog[open]'),null);
  assert.equal(focused,host.querySelector('.pce-steps textarea'));
  assert.equal(api.pkg.cases.length,1,'Adding a batch leaves the previous checkpoint intact');
  assert.equal(host.querySelectorAll('.tp-case-item').length,3);
  button(host,'Save plan').click();await setImmediate();
  assert.deepEqual(api.pkg.cases.map(item=>item.title),['Existing case','Owner can edit','Viewer can read']);
});

test('an incomplete recovered case keeps its ID, steps and visible setup notes when finished',async t=>{
  const item=caseText('','unfinished');
  item.steps=[{id:'first-step',instruction:'Open the dashboard',expected:''}];
  item.preconditions='Sign in as an owner';
  const api=localAPI(emptyPlan,{revision:'recovered',basePlanFingerprint:emptyPlan.revision,plan:{...emptyPlan,cases:[item]}});
  const {host}=await enterPlan(t);
  assert.equal(host.querySelector('.pce-steps textarea').value.includes('Open the dashboard'),true);
  assert.ok(host.querySelector('details.pce-setup').hasAttribute('open'));
  button(host,'Add case').click();await nextTick();
  assert.equal(host.querySelectorAll('.package-case-editor').length,1);
  await type(host.querySelector('.pce-title textarea'),'Open dashboard');
  button(host,'Save plan').click();await setImmediate();
  assert.deepEqual(api.pkg.cases.map(({id,steps})=>[id,steps[0].id]),[['unfinished','first-step']]);
});


test('Assistant handoff is a bound, transient review and preserves previous title lines on Back',async t=>{
  const previous='1. Previously drafted title\n';
  const api=localAPI(emptyPlan,{revision:'prior',titleLines:previous});
  const {host}=await enterPlan(t);
  document.querySelector('dialog[open]').dispatchEvent(new window.Event('cancel',{cancelable:true}));
  await nextTick();
  assert.equal(assistantPlanTarget.value.id,emptyPlan.id);
  assert.equal(sendAssistantCaseTitles('other-plan','Never insert').ok,false);
  assert.equal(sendAssistantCaseTitles(emptyPlan.id,'x'.repeat(241)).ok,false);
  assert.equal(sendAssistantCaseTitles(emptyPlan.id,Array(250).fill('Another title').join('\n')).ok,false);
  assert.equal(sendAssistantCaseTitles(emptyPlan.id,'1. Suggested title').ok,true);
  await nextTick();
  let dialog=document.querySelector('dialog[open]');
  assert.equal(dialog.querySelector('textarea').value,previous+'Suggested title');
  await type(dialog.querySelector('textarea'),previous+'Edit during review');
  await setTimeout(450);
  assert.deepEqual(api.actions,['list','draft-read']);
  dialog.dispatchEvent(new window.Event('cancel',{cancelable:true}));
  await nextTick();
  button(host,'Resume title list').click();await nextTick();
  dialog=document.querySelector('dialog[open]');
  assert.equal(dialog.querySelector('textarea').value,previous);
  dialog.dispatchEvent(new window.Event('cancel',{cancelable:true}));await nextTick();
  assert.equal(sendAssistantCaseTitles(emptyPlan.id,'- Suggested title').ok,true);
  await nextTick();
  await enter(document.querySelector('dialog[open] textarea'),{ctrlKey:true});
  assert.equal(api.pkg.cases.length,0);
  button(host,'Save plan').click();await setImmediate();
  assert.deepEqual(api.pkg.cases.map(item=>item.title),['Previously drafted title','Suggested title']);

  [...host.querySelectorAll('.tp-view-nav button')].find(el=>el.textContent.startsWith('Sessions')).click();
  await nextTick();
  assert.equal(assistantPlanTarget.value,null);
  assert.equal(sendAssistantCaseTitles(emptyPlan.id,'Cannot edit a session').ok,false);
});

test('steps-first typing is privately recovered across reopening without checkpointing an untitled case',async t=>{
  const api=localAPI(emptyPlan);
  let {host,unmount}=await enterPlan(t);
  await type(host.querySelector('.pce-steps textarea'),'Inspect the cluster');
  await setTimeout(450);
  const recovered=api.draft.plan.cases[0];
  assert.equal(recovered.title,'');
  assert.equal(recovered.steps[0].instruction,'Inspect the cluster');
  assert.equal(api.pkg.cases.length,0);
  await enter(host.querySelector('.pce-steps textarea'),{metaKey:true});
  assert.match(host.querySelector('[role=alert]').textContent,/Give case 1 a name/);

  assert.equal(focused,host.querySelector('.pce-title textarea'));

  unmount();
  ({host}=await enterPlan(t));
  assert.equal(api.actions.filter(action=>action==='draft-read').length,2);
  assert.match(host.querySelector('.pce-steps textarea').value,/Inspect the cluster/);
  await type(host.querySelector('.pce-title textarea'),'Inspect deployment');
  button(host,'Save plan').click();await setImmediate();
  assert.equal(api.pkg.cases[0].id,recovered.id);
  assert.equal(api.pkg.cases[0].steps[0].id,recovered.steps[0].id);
});
