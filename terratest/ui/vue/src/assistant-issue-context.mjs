import {onScopeDispose, shallowRef, watch} from 'vue';
import {activeTab} from './store.js';

const selection = shallowRef(null);
const issueURL = /^https:\/\/github\.com\/[\w.-]+\/[\w.-]+\/issues\/[1-9]\d*\/?$/i;

// Register only the open issue. A package's notes, evidence, and case content
// are never needed to find its build. Multiple tracker queues may be mounted.
export function useAssistantIssue(workspace, getIssue) {
  const owner = Symbol();
  let revision = 0;
  watch(() => {
    const issue = getIssue();
    if (activeTab.value !== workspace || !issueURL.test(issue?.url || '')) return '';
    return JSON.stringify([issue.url.replace(/\/$/, ''), issue.title || '', issue.fixUrl || '']);
  }, value => {
    if (!value) {
      if (selection.value?.owner === owner) selection.value = null;
      return;
    }
    const [url, title, fixUrl] = JSON.parse(value);
    selection.value = {owner, revision: ++revision, url, title, fixUrl, workspace};
  }, {immediate:true, flush:'sync'});
  onScopeDispose(() => { if (selection.value?.owner === owner) selection.value = null; });
}

export function captureAssistantIssue() {
  const issue = selection.value;
  return issue?.workspace === activeTab.value ? issue : null;
}
export function sameAssistantIssue(original) {
  const current = captureAssistantIssue();
  return !!current && !!original && current.owner === original.owner && current.revision === original.revision;
}
