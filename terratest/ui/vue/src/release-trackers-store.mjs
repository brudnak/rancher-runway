import {ref} from 'vue';
import {apiFetch, setActivePanelTab} from './store.js';
import {milestoneKey} from './release-trackers.mjs';
import {refreshIssuePackageSummaries} from './issue-packages-store.mjs';

export const trackerLibrary = ref({revision:'initial', trackers:[]});
export const trackerError = ref('');
export const trackerBusy = ref(false);
export const trackerNotice = ref('');
export const trackerLoading = ref(false);
export const trackerAction = ref('');
export const selectedTracker = ref('');
export const trackerQueueIntent = ref(null);

export function openTrackerQueue(tracker, milestone) {
  selectedTracker.value = tracker.id;
  trackerQueueIntent.value = {
    trackerId:tracker.id,
    milestone:milestone ? milestoneKey(milestone.config) : '',
    archived:!!tracker.archived,
  };
  setActivePanelTab('my-work');
}

let pending;

function accept(data) {
  trackerLibrary.value = {
    ...data,
    trackers:(data.trackers || []).map(t => ({
      ...t, milestones:t.milestones || [], issues:t.issues || [],
      checkpoints:t.checkpoints || [], holidays:t.holidays || [],
    })),
  };
  const selected = trackerLibrary.value.trackers.find(t => t.id === selectedTracker.value);
  const openingArchived = trackerQueueIntent.value?.trackerId === selected?.id && trackerQueueIntent.value?.archived;
  if (!selected || (selected.archived && !openingArchived)) {
    selectedTracker.value = '';
    trackerQueueIntent.value = null;
  }
}

async function read(response) {
  if (!response.ok) throw new Error(await response.text());
  return response.json();
}

export async function loadTrackers() {
  if (trackerBusy.value) return;
  if (pending) return pending;
  trackerLoading.value = true;
  pending = (async () => {
    try {
      accept(await read(await apiFetch('/api/release-trackers')));
      trackerError.value = '';
    } catch (error) {
      trackerError.value = error.message;
    } finally {
      pending = null;
      trackerLoading.value = false;
    }
  })();
  return pending;
}

function successNotice(action, tracker, issue) {
  switch (action) {
    case 'scan': return `${tracker.name}: release issues updated for ${tracker.issueLabel || 'all labels'}.`;
    case 'refresh': return `${tracker.name} refreshed from GitHub at ${new Date().toLocaleTimeString()}.`;
    case 'add-issue': return `Issue #${issue.number} added to ${tracker.name}.`;
    default: return '';
  }
}

export async function changeTracker(action, tracker, issue, expectedRevision) {
  if (trackerBusy.value) return false;
  trackerBusy.value = true;
  trackerAction.value = `${action}:${tracker.id}`;
  trackerError.value = '';
  trackerNotice.value = '';
  try {
    await pending;
    const payload = {
      action,
      tracker:{
        ...tracker,
        issues:(tracker.issues || []).map(({repo, number}) => ({repo, number})),
        milestones:tracker.milestones.map(({config}) => ({config})),
      },
      issue,
      revision:expectedRevision ?? trackerLibrary.value.revision,
    };
    accept(await read(await apiFetch('/api/release-trackers', {
      method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(payload),
    })));
    trackerError.value = '';
    trackerNotice.value = successNotice(action, tracker, issue);
    try {
      await refreshIssuePackageSummaries();
    } catch (error) {
      trackerError.value = `Tracker saved. Package list refresh failed: ${error.message}`;
    }
    return true;
  } catch (error) {
    trackerError.value = error.message;
    return false;
  } finally {
    trackerBusy.value = false;
    trackerAction.value = '';
  }
}
