import {wakeDailyReadiness} from './daily-readiness-store.mjs';
import {computed,ref} from 'vue';
import {apiFetch,activeTab} from './store.js';
import {refreshIssuePackageSummaries} from './issue-packages-store.mjs';
export const myWorkSnapshot=ref(null),myWorkLoading=ref(false),myWorkRefreshing=ref(false);
const issueError=ref(''),packageError=ref('');
export const myWorkError=computed(()=>[issueError.value,packageError.value].filter(Boolean).join(' '));
let inFlight,packageRead,lastRefresh=0,generation=0;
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
  packageRead = refreshIssuePackageSummaries().then(
    () => { if (ticket === generation) packageError.value = ''; },
    err => { if (ticket === generation) packageError.value = `Could not load local issue packages. ${err.message}`; },
  );
  const issues = refreshIssues(ticket, force).then(
    () => { if (ticket === generation) issueError.value = ''; },
    err => { if (ticket === generation) issueError.value = `Could not refresh My Work issues. ${err.message}`; },
  ).finally(() => { myWorkRefreshing.value = false; });
  inFlight = Promise.all([packageRead, issues]).finally(() => { inFlight = null; packageRead = null; });
  return inFlight;
}

export async function pullMyWork(config) {
  if (myWorkLoading.value) return;
  generation++;
  myWorkLoading.value = true;
  issueError.value = packageError.value = '';
  try {
    const data = await read(await apiFetch('/api/my-work', {method: 'POST', body: JSON.stringify(config)}));
    accept(data);
    lastRefresh = Date.now();
    // Intake can create packages after a Home refresh took its snapshot.
    await packageRead;
    await refreshIssuePackageSummaries();
    void wakeDailyReadiness();
    return data.snapshot;
  } catch (err) {
    issueError.value = err.message;
    throw err;
  } finally {
    myWorkLoading.value = false;
  }
}
function wake(){if(!document.hidden&&['home','my-work'].includes(activeTab.value))void refreshMyWork();}
export function startMyWorkRefresh(){window.addEventListener('focus',wake);document.addEventListener('visibilitychange',wake);}
export function stopMyWorkRefresh(){window.removeEventListener('focus',wake);document.removeEventListener('visibilitychange',wake);}

export async function clearMyWorkState(){generation++;if(inFlight)await inFlight;myWorkSnapshot.value=null;lastRefresh=0;issueError.value=packageError.value='';}
