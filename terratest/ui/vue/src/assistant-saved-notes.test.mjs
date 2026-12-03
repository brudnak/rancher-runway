import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {setImmediate} from 'node:timers/promises';
import {parseHTML} from 'linkedom';
import {compileScript,parse} from '@vue/compiler-sfc';
import {matchingSavedNotes,savedNoteContext} from './assistant-saved-notes.mjs';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window,document:window.document,Document:window.Document,Element:window.Element,SVGElement:window.SVGElement});
Object.defineProperty(window.HTMLElement.prototype,Symbol.toStringTag,{value:'HTMLElement'});
const hook = registerHooks({
  load(url,context,next) {
    if (url.endsWith('/AssistantSavedNotes.vue')) {
      const {descriptor} = parse(readFileSync(new URL(url),'utf8'));
      return {format:'module',shortCircuit:true,source:compileScript(descriptor,{id:'notes',inlineTemplate:true}).content};
    }
    if (url.endsWith('/store.js')) return {format:'module',shortCircuit:true,source:'export const apiFetch=(...args)=>globalThis.fetch(...args);'};
    return next(url,context);
  },
});
const {createApp,nextTick} = await import('vue');
const {default:SavedNotes} = await import('./AssistantSavedNotes.vue');
hook.deregister();

function fixture(seed=[]) {
  const rows=structuredClone(seed), posts=[];
  let sequence=0;
  async function fetch(path,opts) {
    assert.equal(path,'/api/assistant');
    assert.equal(opts.method,'POST');
    const data=JSON.parse(opts.body);
    posts.push(data);
    const row=rows.find(note=>note.id===data.id);
    if (data.id && row?.revision!==data.revision) return new Response('This note changed.',{status:409});
    switch (data.action) {
      case 'notes-list': break;
      case 'notes-save':
        if (row) Object.assign(row,{text:data.text,revision:'r'+(++sequence)});
        else if (!rows.some(note=>note.text===data.text)) rows.unshift({id:'n'+(++sequence),text:data.text,revision:'r'+sequence});
        break;
      case 'notes-delete':
        rows.splice(rows.indexOf(row),1);
        break;
      default: assert.fail('Unexpected request '+data.action);
    }
    return Response.json({notes:rows,total:rows.length,limit:50,maxChars:1000});
  }
  return {rows,posts,fetch};
}
async function settle() {await setImmediate();await nextTick();}
async function mount(t,store) {
  globalThis.fetch=store.fetch;
  const host=document.createElement('div');
  document.body.append(host);
  const snapshots=[];
  const app=createApp(SavedNotes,{onNotes:notes=>snapshots.push(notes)});
  const exposed=app.mount(host);
  await settle();
  function close() {if (host.isConnected) {app.unmount();host.remove();}}
  t.after(close);
  return {host,exposed,snapshots,close};
}
function button(host,text) {
  return [...host.querySelectorAll('button')].find(button=>button.textContent.trim()===text);
}
async function press(button) {
  assert.ok(button && !button.disabled);
  if (button.type==='submit' || button.getAttribute('type')==='submit') {
    button.closest('form').dispatchEvent(new window.Event('submit',{cancelable:true,bubbles:true}));
  } else button.click();
  await settle();
}
async function type(input,value) {
  input.value=value;
  input.dispatchEvent(new window.Event('input',{bubbles:true}));
  await settle();
}

test('notes are collapsed on open and only explicit saves and confirmed deletes change the local account',async t=>{
  const store=fixture();
  const first=await mount(t,store);
  assert.equal(first.host.querySelector('.sn-toggle').getAttribute('aria-expanded'),'false');
  assert.deepEqual(store.posts,[{action:'notes-list'}]);
  await press(first.host.querySelector('.sn-toggle'));
  await press(button(first.host,'Add note'));
  await type(first.host.querySelector('textarea'),'  Reproduce the Linode regression using k3s.  ');
  assert.equal(store.rows.length,0);
  await press(button(first.host,'Save note'));
  assert.deepEqual(store.posts.at(-1),{action:'notes-save',text:'Reproduce the Linode regression using k3s.'});
  assert.equal(first.snapshots.at(-1).length,1);
  first.close();

  const {host}=await mount(t,store);
  await press(host.querySelector('.sn-toggle'));
  assert.match(host.textContent,/Reproduce the Linode regression/);
  await press(button(host,'Edit'));
  const edited='Reproduce the Linode regression with three k3s nodes.';
  await type(host.querySelector('textarea'),edited);
  await press(button(host,'Save note'));
  assert.deepEqual(store.posts.at(-1),{action:'notes-save',text:edited,id:'n1',revision:'r1'});
  await press(button(host,'Add note'));
  await type(host.querySelector('textarea'),edited);
  await press(button(host,'Save note'));
  assert.equal(store.rows.length,1);
  await press(button(host,'Delete'));
  await press(button(host,'Cancel'));
  assert.equal(store.rows.length,1);
  await press(button(host,'Delete'));
  await press(button(host,'Delete note'));
  assert.deepEqual(store.posts.at(-1),{action:'notes-delete',id:'n1',revision:'r2'});
  assert.equal(store.rows.length,0);
});

test('a highlighted reply becomes an editable excerpt without persisting the transcript',async t=>{
  const store=fixture();
  const {host,exposed}=await mount(t,store);
  const previous=window.getSelection;
  window.getSelection=()=> 'selected portion';
  t.after(()=>{window.getSelection=previous;});
  exposed.draftFromReply('Private lead paragraph.\n\nKeep just this selected portion.');
  await settle();
  const field=host.querySelector('textarea');
  assert.equal(field.value,'selected portion');
  assert.equal(store.posts.length,1);
  exposed.draftFromReply('Second clicked reply.');
  await settle();
  assert.equal(field.value,'selected portion');
  await type(field,'🌲'.repeat(1001));
  assert.equal(button(host,'Save note').disabled,true);
  await type(field,'🌲'.repeat(1000));
  assert.equal(button(host,'Save note').disabled,false);
  await type(field,'Use three nodes for an upgrade.');
  await press(button(host,'Save note'));
  assert.equal(store.rows[0].text,'Use three nodes for an upgrade.');
  assert.doesNotMatch(JSON.stringify(store.posts),/Private lead|selected portion|Second clicked/);
  exposed.draftFromReply('First paragraph.\n\nA longer breakdown.');
  await settle();
  assert.equal(host.querySelector('textarea').value,'First paragraph.');
  await press(button(host,'Cancel'));
  assert.equal(store.rows.length,1);
});

test('concurrent changes keep the draft and require review before saving or sharing',async t=>{
  const initial={id:'n1',revision:'before',text:'Use one node.'};
  const store=fixture([initial]);
  const {host,exposed}=await mount(t,store);
  await exposed.openNote('n1');
  await settle();
  await type(host.querySelector('textarea'),'Use three nodes.');
  Object.assign(store.rows[0],{revision:'elsewhere',text:'Use two nodes.'});
  await press(button(host,'Save note'));
  assert.equal(store.rows[0].text,'Use two nodes.');
  assert.equal(host.querySelector('textarea').value,'Use three nodes.');
  assert.equal(host.querySelector('blockquote').textContent,'Use two nodes.');
  assert.equal(button(host,'Save note').disabled,true);
  await assert.rejects(exposed.confirmSelection([initial]),/changed/);
  await press(button(host,'Keep my draft for review'));
  assert.equal(store.rows[0].text,'Use two nodes.');
  await press(button(host,'Save note'));
  assert.deepEqual(store.posts.at(-1),{action:'notes-save',id:'n1',revision:'elsewhere',text:'Use three nodes.'});
  await exposed.confirmSelection(structuredClone(store.rows));
  store.rows.length=0;
  await assert.rejects(exposed.confirmSelection([initial]),/changed/);
  await exposed.openNote('n1');
  await settle();
  assert.match(host.textContent,/has been removed/);
  assert.ok(store.posts.every(post=>post.action.startsWith('notes-')));
});

test('search filters the local list and can be cleared after deleting a match',async t=>{
  const store=fixture([{id:'first',text:'Webhook smoke check',revision:'a'},{id:'second',text:'Upgrade regression',revision:'b'}]);
  const {host}=await mount(t,store);
  await press(host.querySelector('.sn-toggle'));
  const before=store.posts.length;
  await type(host.querySelector('input'),'webhook');
  assert.equal(store.posts.length,before);
  assert.equal(host.querySelectorAll('li').length,1);
  await press(button(host,'Delete'));
  await press(button(host,'Delete note'));
  assert.match(host.textContent,/No notes match/);
  await type(host.querySelector('input'),'');
  assert.equal(host.querySelector('.sn-content').textContent,'Upgrade regression');
});

test('a revised preference can replace a related note after review, even at capacity', async t => {
  const oldText = 'Use k3s on Linode for downstream smoke tests.';
  const newText = 'Use RKE2 on Linode for downstream smoke tests.';
  const existing = {id:'existing', revision:'first', text:oldText};
  const others = Array.from({length:49}, (_, i) => ({id:'extra' + i, revision:'original', text:'Test result ' + i}));
  const store = fixture([existing, ...others]);
  const {host, exposed} = await mount(t, store);
  exposed.draftFromText(newText);
  await settle();
  assert.equal(host.querySelector('blockquote').textContent, oldText);
  assert.equal(host.querySelectorAll('blockquote').length, 1);
  assert.equal(button(host, 'Save note').disabled, true);
  await press(button(host, 'Update this note'));
  assert.equal(host.querySelector('textarea').value, newText);
  assert.equal(host.querySelector('details blockquote').textContent, oldText);
  assert.equal(store.posts.some(post => post.action === 'notes-save'), false);
  await press(button(host, 'Save note'));
  assert.deepEqual(store.posts.at(-1), {action:'notes-save', text:newText, id:'existing', revision:'first'});
  assert.equal(store.rows[0].text, newText);
  assert.equal(store.rows.length, 50);
});

test('related wording can be kept as a separate note without editing the original', async t => {
  const existing = {id:'existing', revision:'first', text:'Use k3s on Linode for downstream smoke tests.'};
  const newText = 'Use RKE2 on Linode for downstream upgrade tests.';
  const store = fixture([existing]);
  const {host, exposed} = await mount(t, store);
  exposed.draftFromText(newText);
  await settle();
  await press(button(host, 'Update this note'));
  await press(button(host, 'Keep as a separate note'));
  await press(button(host, 'Save note'));
  assert.deepEqual(store.posts.at(-1), {action:'notes-save', text:newText});
  assert.deepEqual(store.rows[1], existing);
});

test('note relevance returns at most three local source records and an exact printable preview',()=>{
  const notes=['Use Linode for three k3s nodes.','Use Linode for staging.','Object-store backup.', 'Rollback verification.']
    .map((text,i)=>({text,id:'n'+i,revision:'r'+i}));
  assert.deepEqual(matchingSavedNotes(notes,'Which Linode k3s nodes?'),[notes[0],notes[1]]);
  assert.deepEqual(matchingSavedNotes(notes,'What are my notes about turtles?'),[]);
  assert.deepEqual(matchingSavedNotes(notes,'What did I save?'),notes.slice(0,3));
  assert.deepEqual(matchingSavedNotes(notes,'How are you?'),[]);
  assert.equal(savedNoteContext(notes[0]),'Saved note [n0]\nUse Linode for three k3s nodes.');
});

test('only an affirmative, explicit note command hands text to the editor',async()=>{
  const {requestedNoteDraft}=await import('./assistant-saved-notes.mjs');
  for (const prompt of ['Do you remember my preference?','Remember this','Remember that?','Remember that discussion?',
    'Do not remember that we use a three-node cluster','What did I save?','Do not save a note: testing','Save a note:',
    'Tell me how to save a note: for tests','Remember that for later.']) {
    assert.equal(requestedNoteDraft(prompt),'',prompt);
  }
  assert.equal(requestedNoteDraft('Please remember that we use k3s'),'we use k3s');
  assert.equal(requestedNoteDraft('Save a note: Which upgrades include a helm rollback?'),'Which upgrades include a helm rollback?');
});
