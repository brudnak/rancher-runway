import {computed, onScopeDispose, shallowRef, watch} from 'vue';
import {activeTab, setActivePanelTab} from './store.js';
import {issuePackageIntent, issuePackageSummaries, issuePackageReturn} from './issue-packages-store.mjs';
import {captureAssistantIssue} from './assistant-issue-context.mjs';
import {searchSavedInvestigation} from './assistant-investigation-search.mjs';

export {formatInvestigationEvidence, isInvestigationEvidenceQuestion, runtimeImageEvidenceLimit} from './assistant-investigation-search.mjs';

const selected = shallowRef(null);
export function useAssistantEvidencePackage(getPackage) {
  const owner = Symbol();
  watch(getPackage, pkg=>{
    if (pkg) selected.value={owner,pkg};
    else if (selected.value?.owner===owner) selected.value=null;
  }, {immediate:true,flush:'sync'});
  onScopeDispose(()=>{if(selected.value?.owner===owner)selected.value=null;});
}

function issueKey(value) {
  if (typeof value!=='string') return '';
  const match=/^https:\/\/github\.com\/([a-z\d-]{1,39})\/([\w.-]{1,100})\/issues\/([1-9]\d{0,14})\/?$/i.exec(value);
  return match && !['.','..'].includes(match[2]) ? (match[1]+'/'+match[2]+'#'+match[3]).toLowerCase() : '';
}

const scope = computed(()=>{
  if (activeTab.value==='packages') return {pkg:selected.value?.pkg};
  if (activeTab.value!=='my-work') return {};
  const key=issueKey(captureAssistantIssue()?.url);
  if (!key) return {};
  const packages=issuePackageSummaries.value.filter(pkg=>issueKey(pkg?.issueUrl)===key);
  if (packages.length===1) return {pkg:packages[0]};
  return {notice:packages.length ? 'This issue has multiple saved packages. Open the package you want to search in Issue Packages.'
    : 'No saved Issue Package is linked to this issue in the loaded library.'};
});
export const investigationEvidenceNotice=computed(()=>scope.value.notice || '');
export const investigationEvidenceTarget=computed(()=>{
  const pkg=scope.value.pkg;
  return pkg ? {id:pkg.id,title:pkg.title || 'Issue Package',revision:pkg.revision || ''} : null;
});

export function searchInvestigationEvidence(target,query) {
  if (!target || target!==investigationEvidenceTarget.value) return [];
  return searchSavedInvestigation(scope.value.pkg,query);
}

export function openInvestigationEvidence(item) {
  const pkg=scope.value.pkg;
  if (!item || !pkg || item.packageId!==pkg.id || item.revision!==(pkg.revision || '')) return false;
  const source=item.kind==='session' && item.sessionId
    ? pkg.sessions?.find(session=>session.id===item.sessionId && session.status==='completed')
    : item.kind==='plan' && !item.sessionId ? pkg : null;
  if (!source?.cases?.some(record=>record.id===item.caseId)) return false;
  issuePackageReturn.value=null;
  issuePackageIntent.value={packageId:pkg.id,sessionId:item.sessionId || '',caseId:item.caseId};
  setActivePanelTab('packages');
  return true;
}
