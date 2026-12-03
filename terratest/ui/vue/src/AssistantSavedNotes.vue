<script setup>
import {computed, nextTick, onBeforeUnmount, onMounted, ref} from 'vue';
import {apiFetch} from './store.js';
import {similarSavedNotes} from './assistant-saved-notes.mjs';

const props = defineProps({busy:Boolean});
const emit = defineEmits(['notes']);
const notes = ref([]), expanded = ref(false), loaded = ref(false), saving = ref(false);
const filter = ref(''), searchField = ref(null), editor = ref(null), field = ref(null), toggleButton = ref(null), draft = ref(''), removing = ref(null);
const notice = ref(''), error = ref(''), limit = ref(50), maxChars = ref(1000);
const controller = new AbortController();
let action = 0;
const count = computed(() => [...draft.value.trim()].length);
const locked = computed(() => props.busy || saving.value);
const visible = computed(() => {
  const terms = filter.value.trim().toLowerCase().split(/\s+/);
  return notes.value.filter(note => terms.every(term => note.text.toLowerCase().includes(term)));
});
const currentVersion = computed(() => notes.value.find(note => note.id === editor.value?.id));
const dirty = computed(() => !!editor.value && draft.value !== (editor.value.text || ''));
const related = computed(() => editor.value && !editor.value.id && loaded.value && count.value <= maxChars.value
  ? similarSavedNotes(notes.value, draft.value) : []);
const conflicted = computed(() => !!editor.value?.id && loaded.value && currentVersion.value?.revision !== editor.value.revision);
const canSave = computed(() => !locked.value && loaded.value && !conflicted.value && count.value && count.value <= maxChars.value
  && (!!editor.value?.id || notes.value.length < limit.value));
const label = note => note.text.split('\n')[0].slice(0,80);

async function post(payload) {
  const response = await apiFetch('/api/assistant', {method:'POST', signal:controller.signal, body:JSON.stringify(payload)});
  if (!response.ok) throw new Error(await response.text() || 'Saved notes are unavailable.');
  const result = await response.json();
  if (!Array.isArray(result?.notes)) throw new Error('Saved notes are unavailable.');
  return result;
}
function apply(result) {
  notes.value = result.notes;
  limit.value = result.limit ?? 50;
  maxChars.value = result.maxChars ?? 1000;
  loaded.value = true;
  emit('notes',result.notes);
}
async function refresh() {
  if (saving.value || controller.signal.aborted) return;
  const version = ++action;
  try {
    const result = await post({action:'notes-list'});
    if (version === action && !controller.signal.aborted) { apply(result); error.value = ''; }
  } catch (cause) {
    if (version === action && !controller.signal.aborted) {
      error.value = cause.message;
      loaded.value = false;
      emit('notes',[]);
    }
  }
}
async function confirmSelection(chosen) {
  if (saving.value || controller.signal.aborted) throw new Error('Review the selected notes again before sending.');
  const version = ++action;
  const result = await post({action:'notes-list'});
  if (controller.signal.aborted || version !== action || saving.value) throw new Error('Saved notes changed. Review the selected notes again.');
  apply(result);
  if (!chosen.every(note => notes.value.some(current => current.id === note.id && current.revision === note.revision && current.text === note.text))) {
    throw new Error('A selected note changed. Review the current text before sending.');
  }
}
function toggle() {
  expanded.value = !expanded.value;
  if (expanded.value) refresh();
}
function openSearch(topic) {
  if (locked.value) return false;
  expanded.value = true;
  if (dirty.value) {
    notice.value = 'Save or cancel the open note before searching.';
    nextTick(() => field.value?.focus());
    return false;
  }
  editor.value = null;
  removing.value = null;
  notice.value = '';
  filter.value = topic;
  refresh();
  nextTick(() => searchField.value?.focus());
  return true;
}
function edit(note, text = '') {
  if (locked.value) return;
  expanded.value = true;
  filter.value = ''; removing.value = null; notice.value = '';
  if (loaded.value) error.value = '';
  editor.value = note ? {...note} : {};
  draft.value = note ? note.text : text;
  nextTick(() => field.value?.focus());
}
function draftFromText(text) {
  if (locked.value) return false;
  if (dirty.value) {
    expanded.value = true;
    notice.value = 'Save or cancel the open note before starting another.';
    nextTick(() => field.value?.focus());
    return false;
  }
  edit(null, text);
  return true;
}
function draftFromReply(reply) {
  const text = String(reply || '').trim();
  const selection = String(window.getSelection?.() || '').trim();
  const excerpt = selection && text.includes(selection) ? selection : text.split(/\n\s*\n/)[0];
  if (draftFromText(excerpt) && excerpt !== text) notice.value = 'Review this excerpt before saving.';
}
async function openNote(id) {
  if (locked.value) return;
  expanded.value = true; filter.value = '';
  await refresh();
  const note = notes.value.find(candidate => candidate.id === id);
  if (!loaded.value) return;
  if (!note) { notice.value = 'This saved note has been removed.'; return; }
  if (dirty.value) {
    notice.value = 'Save or cancel the open note before opening another.';
    return;
  }
  edit(note);
}
function reset() {
  editor.value = null;
  draft.value = '';
  removing.value = null;
  nextTick(() => toggleButton.value?.focus());
}
async function mutate(payload, message) {
  if (locked.value) return;
  saving.value = true; error.value = ''; notice.value = '';
  ++action;
  try {
    const result = await post(payload);
    if (controller.signal.aborted) return;
    apply(result); reset(); notice.value = message;
  } catch (cause) {
    if (!controller.signal.aborted) {
      removing.value = null;
      try {
        const result = await post({action:'notes-list'});
        if (!controller.signal.aborted) apply(result);
      } catch {
        if (controller.signal.aborted) return;
        loaded.value = false;
        emit('notes',[]);
      }
      error.value = cause.message;
    }
  } finally { saving.value = false; }
}
function save() {
  if (!canSave.value) return;
  const item = editor.value;
  return mutate({action:'notes-save', text:draft.value.trim(), ...(item.id ? {id:item.id, revision:item.revision} : {})}, 'Note saved.');
}
function remove(note) {
  return mutate({action:'notes-delete',id:note.id,revision:note.revision}, 'Note deleted.');
}
function confirmCurrent() {
  editor.value = currentVersion.value ? {...currentVersion.value} : {};
  error.value = '';
}
function focusWindow() { if (!document.hidden && !saving.value) refresh(); }
onMounted(() => { refresh(); window.addEventListener('focus',focusWindow); });
onBeforeUnmount(() => { controller.abort(); window.removeEventListener('focus',focusWindow); emit('notes',[]); });
defineExpose({draftFromText, draftFromReply, openNote, openSearch, confirmSelection});
</script>

<template>
  <section class="sn" aria-label="Saved notes">
    <button ref="toggleButton" type="button" class="sn-toggle" :aria-expanded="expanded" aria-controls="assistant-saved-notes" @click="toggle">
      Saved notes<span v-if="loaded"> · {{notes.length}}</span><span aria-hidden="true">{{expanded?'▴':'▾'}}</span>
    </button>
    <div v-if="expanded" id="assistant-saved-notes" class="sn-panel">
      <p>Short notes you choose to keep in your user account on this device.</p>
      <p v-if="error" role="alert">{{error}} <button v-if="!loaded" type="button" @click="refresh">Retry</button></p>
      <p v-if="notice" role="status">{{notice}}</p>
      <form v-if="editor" class="sn-editor" @submit.prevent="save">
        <label>Note<textarea ref="field" v-model="draft" rows="3" :disabled="locked" placeholder="What should Runway remember?"/></label>
        <small :class="{invalid:count>maxChars}">{{count}} / {{maxChars}} characters</small>
        <template v-if="related.length">
          <p>Related saved notes</p>
          <ul class="sn-list">
            <li v-for="note in related" :key="note.id">
              <blockquote>{{note.text}}</blockquote>
              <button type="button" :disabled="locked" @click="editor={...note, fromSuggestion:true}">Update this note</button>
            </li>
          </ul>
        </template>
        <p v-if="loaded && !editor.id && notes.length>=limit">All {{limit}} notes are in use. Edit or delete a note to make room.</p>
        <details v-if="editor.id && !conflicted && dirty" :open="editor.fromSuggestion"><summary>Previously saved wording</summary><blockquote>{{editor.text}}</blockquote></details>
        <button v-if="editor.fromSuggestion && notes.length<limit" type="button" :disabled="locked" @click="editor={}">Keep as a separate note</button>
        <div v-if="conflicted" class="sn-conflict">
          <p>{{currentVersion ? 'This note was edited in another window.' : 'This note was deleted in another window.'}}</p>
          <blockquote v-if="currentVersion">{{currentVersion.text}}</blockquote>
          <button type="button" :disabled="locked" @click="confirmCurrent">{{currentVersion?'Keep my draft for review':'Keep as a new note'}}</button>
          <button v-if="currentVersion" type="button" :disabled="locked" @click="edit(currentVersion)">Use saved text</button>
        </div>
        <div class="sn-actions"><button type="submit" class="sn-primary" :disabled="!canSave">Save note</button><button type="button" :disabled="locked" @click="reset">Cancel</button></div>
      </form>
      <template v-else-if="loaded">
        <div class="sn-actions"><button type="button" :disabled="locked || notes.length>=limit" @click="edit(null)">Add note</button><small>{{notes.length}} of {{limit}}</small></div>
        <p v-if="notes.length>=limit">Delete a note to make room for another.</p>
        <label v-if="notes.length || filter" class="sn-search">Find a note<input ref="searchField" v-model="filter" type="search" autocomplete="off" /></label>
        <ul v-if="visible.length" class="sn-list">
          <li v-for="note in visible" :key="note.id">
            <div class="sn-content">{{note.text}}</div>
            <div class="sn-actions" v-if="removing?.id===note.id">
              <span>Delete this note?</span><button type="button" :disabled="locked" @click="remove(removing)">Delete note</button><button type="button" :disabled="locked" @click="removing=null">Cancel</button>
            </div>
            <div class="sn-actions" v-else>
              <button type="button" :disabled="locked" :aria-label="'Edit '+label(note)" @click="edit(note)">Edit</button>
              <button type="button" :disabled="locked" :aria-label="'Delete '+label(note)" @click="removing={...note}">Delete</button>
            </div>
          </li>
        </ul>
        <p v-else-if="filter">No notes match this search.</p>
        <p v-else>No saved notes yet.</p>
      </template>
    </div>
  </section>
</template>

<style scoped>
.sn{font-size:12px;color:var(--runway-muted);padding:0 18px;flex:none}
.sn button{color:var(--runway-accent);font:inherit;cursor:pointer}
.sn button:disabled{opacity:.5;cursor:default}
.sn-toggle{display:flex;align-items:center;gap:4px;padding:6px 0}.sn-toggle>span:last-child{margin-left:3px}
.sn-panel{max-height:min(38vh,360px);overflow-y:auto;border-top:1px solid var(--runway-border);padding:9px 0 10px;display:grid;gap:8px;line-height:1.45}
.sn-panel p{margin:0}.sn [role="alert"],.sn .invalid{color:var(--runway-error)}
.sn-editor,.sn label{display:grid;gap:4px}.sn textarea,.sn input{width:100%;border:1px solid var(--runway-control);border-radius:6px;background:var(--runway-input);color:var(--runway-ink);font:inherit;padding:6px 8px}
.sn textarea{resize:vertical}.sn-actions{display:flex;gap:12px;align-items:center}.sn .sn-primary{font-weight:650}
.sn-list{list-style:none;padding:0;margin:0}.sn-list li{border-top:1px solid var(--runway-border);padding:7px 0}.sn-content,.sn blockquote{white-space:pre-wrap;overflow-wrap:anywhere;color:var(--runway-ink)}
.sn-content{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:3;overflow:hidden}
.sn-conflict{padding:7px;border:1px solid var(--runway-border)}.sn-conflict button{margin-right:9px}.sn blockquote{margin:5px 0}
</style>
