import {wakeDailyReadiness} from './daily-readiness-store.mjs';
import {computed,ref} from 'vue';
import {apiFetch,activeTab} from './store.js';
import {packageSummariesLoad,refreshIssuePackageSummaries} from './issue-packages-store.mjs';
export const myWorkSnapshot=ref(null),myWorkLoading=ref(false),myWorkRefreshing=ref(false);
export const myWorkIssueError=ref('');
export const myWorkError=computed(()=>[myWorkIssueError.value,packageSummariesLoad.value.error].filter(Boolean).join(' '));
let inFlight,lastRefresh=0,generation=0;
async function read(response){if(!response.ok)throw new Error(await response.text());return response.json();}
function accept(data){myWorkSnapshot.value=data.snapshot?.generatedAt&&data.snapshot?.milestone?.number?data.snapshot:null;}
async function refreshIssues(ticket, force) {
  const saved = await read(await apiFetch('/api/my-work'));
  if (ticket !== generation) return;
  accept(saved);
  if (!myWorkSnapshot.value || (!force && Date.now() - lastRefresh <= 60000)) return;
  myWorkRefreshing.value = true;
  const data = await read(await apiFetch('/api/my-work/refresh', {method: 'POST', body: '{}'}));
  if (ticket !== generation) return;
  accept(data);
  lastRefresh = Date.now();
}

export async function refreshMyWork({force = false} = {}) {
  if (myWorkLoading.value || inFlight) return inFlight;
  const ticket = generation;
  // The package store exposes its own load error and preserves the previous list.
  const packages = refreshIssuePackageSummaries().catch(() => {});
  const issues = refreshIssues(ticket, force).then(
    () => { if (ticket === generation) myWorkIssueError.value = ''; },
    err => { if (ticket === generation) myWorkIssueError.value = `Could not refresh My Work issues. ${err.message}`; },
  ).finally(() => { myWorkRefreshing.value = false; });
  inFlight = Promise.all([packages, issues]).finally(() => { inFlight = null; });
  return inFlight;
}

export async function pullMyWork(config) {
  if (myWorkLoading.value) return;
  generation++;
  myWorkLoading.value = true;
  myWorkIssueError.value = '';
  try {
    const data = await read(await apiFetch('/api/my-work', {method: 'POST', body: JSON.stringify(config)}));
    accept(data);
    lastRefresh = Date.now();
    // Intake can create packages after a Home refresh took its snapshot.
    await refreshIssuePackageSummaries({afterPending: true});
    void wakeDailyReadiness();
    return data.snapshot;
  } catch (err) {
    myWorkIssueError.value = err.message;
    throw err;
  } finally {
    myWorkLoading.value = false;
  }
}
function wake(){if(!document.hidden&&['home','my-work'].includes(activeTab.value))void refreshMyWork();}
export function startMyWorkRefresh(){window.addEventListener('focus',wake);document.addEventListener('visibilitychange',wake);}
export function stopMyWorkRefresh(){window.removeEventListener('focus',wake);document.removeEventListener('visibilitychange',wake);}

export async function clearMyWorkState(){generation++;if(inFlight)await inFlight;myWorkSnapshot.value=null;lastRefresh=0;myWorkIssueError.value='';}
