import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {parseHTML} from 'linkedom';
import {compileScript, parse} from '@vue/compiler-sfc';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document:window.document, Document:window.Document, SVGElement:window.SVGElement, Element:window.Element});
const hook = registerHooks({load(url, context, next) {
  if (url.endsWith('/TestLabGitHubWorkflows.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url),'utf8'));
    return {format:'module',shortCircuit:true,source:compileScript(descriptor,{id:'workflows',inlineTemplate:true}).content};
  }
  if (url.endsWith('.vue')) return {format:'module',shortCircuit:true,source:'export default {render:()=>null}'};
  if (url.endsWith('/store.js')) return {format:'module',shortCircuit:true,source:'export const apiFetch=(...args)=>globalThis.fetch(...args)'};
  return next(url,context);
}});
const {createApp,nextTick}=await import('vue');
const {default:Workflows}=await import('./TestLabGitHubWorkflows.vue');
hook.deregister();

test('existing workflows have distinct permission, manual, event-only, disabled and external-run states',async t=>{
  const requestLog=[];
  let first=true;
  const repository='example/private-tests';
  const workflows=[
    {id:1,name:'Tests',state:'active',path:'.github/workflows/qa runs.yaml'},
    {id:2,name:'Push validation',state:'active',path:'.github/workflows/push.yml'},
    {id:3,name:'Disabled check',state:'disabled_manually',path:'.github/workflows/old.yml'},
  ];
  const app=createApp(Workflows,{repository,request:async(action,fields)=>{
    requestLog.push(action);
    assert.equal(fields.repository,repository);
    if(action==='github-workflows'){
      if(first){first=false;throw new Error('GitHub denied this action');}
      return {total_count:3,workflows};
    }
    assert.equal(action,'github-workflow-review');
    return fields.id==='1'?{manual:true,branch:'trunk',state:'active',inputs:[{name:'suite',required:true}]}:{manual:false,branch:'trunk',state:'active'};
  }});
  const host=document.createElement('div');
  app.mount(host); t.after(()=>app.unmount());
  const buttons=()=>[...host.querySelectorAll('button')];
  const press=async(button)=>{assert.ok(button&&!button.disabled);button.click();await new Promise(resolve=>setImmediate(resolve));await nextTick();};
  await press(buttons()[0]);
  assert.match(host.textContent,/GitHub denied this action/);
  assert.doesNotMatch(host.textContent,/No workflows found/);
  await press(buttons()[0]);
  assert.equal(new URL(host.querySelector('li a').getAttribute('href')).href,'https://github.com/example/private-tests/actions/workflows/qa%20runs.yaml');
  assert.equal(buttons().filter(b=>b.textContent.trim()==='Check manual trigger').length,2);
  await press(host.querySelectorAll('li button')[0]);assert.match(host.textContent,/Manual trigger on trunk/);assert.match(host.textContent,/suite \(required\)/);
  await press(host.querySelectorAll('li button')[1]);assert.match(host.textContent,/No manual trigger on trunk/);
  assert.deepEqual(requestLog,['github-workflows','github-workflows','github-workflow-review','github-workflow-review']);
});
