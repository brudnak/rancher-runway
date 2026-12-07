<script setup>
import {computed,nextTick,onBeforeUnmount,onMounted,reactive,ref,watch} from 'vue';
import Icon from './HelmLabIcon.vue';
import Confirm from './LocalLabConfirm.vue';
import CaseEditor from './IssuePackageCaseEditor.vue';
import TitleComposer from './IssuePackageTitleComposer.vue';
import PlanEnvironment from './IssuePackagePlanEnvironment.vue';
import PlanStorage from './IssuePackagePlanStorage.vue';
import {writeTextToClipboard} from './clipboard.js';
import PackageLibrary from './IssuePackageLibrary.vue';
import PlanSearch from './IssuePackageSearch.vue';
import BaselineView from './IssuePackageBaselineView.vue';
import IssueReadiness from './IssueReadiness.vue';
import Sharing from './IssuePackageSharing.vue';
import Environment from './IssuePackageEnvironment.vue';
import LogCapture from './IssuePackageLogCapture.vue';
import Execution from './IssuePackageExecution.vue';
import Comparison from './IssuePackageComparison.vue';
import {registerAssistantPlanTarget} from './issue-package-assistant-handoff.mjs';
import {caseTitlesError, parseCaseTitles} from './issue-package-titles.mjs';
import {comparableCase} from './issue-package-comparison.mjs';
import {createPackageDraftController,packageDraftHasWriting} from './issue-package-drafts.mjs';
import {apiFetch,activeTab,setActivePanelTab} from './store.js';
import {useAssistantIssue} from './assistant-issue-context.mjs';
import {useAssistantEvidencePackage} from './assistant-investigation-evidence.mjs';
import {issuePackageIntent,issuePackageSummaries,issuePackageReturn} from './issue-packages-store.mjs';
import {useClusterWorkspaces,clusterWorkspaces,clusterWorkspaceError,refreshClusterWorkspaces,clusterDisplayName,openClusterWorkspace,openClusterTestRun,openClusterCache,testWorkspaceIntent} from './cluster-workspace-store.mjs';
import {PACKAGE_STATUSES,CASE_OUTCOMES,packageCopy,packageStatus,filterPackages,packageDate,packageBytes,changedPlan,sessionProgress,safePackageURL,packagePlanProblem,newPackageRecordID,packageJourney,JOURNEY_STATE_LABELS,pullRequestReference,fixLookupState} from './issue-packages.mjs';
const props=defineProps({active:{type:Boolean,default:true}});
useClusterWorkspaces();
const sessionCaseOrigins=reactive({}),removedCase=ref(null);
const titleDrafts=reactive({}),planClusters=reactive({}),composerOpen=ref(false),focusWriting=ref(false),copiedPlan=ref(''),copySessionId=ref('');
const titleLines=computed({get:()=>titleDrafts[selectedId.value]||'',set:value=>{titleDrafts[selectedId.value]=value;}});
const suggestedTitles=ref(null);
const composerLines=computed({
  get:()=>suggestedTitles.value?.text??titleLines.value,
  set:text=>{if(suggestedTitles.value)suggestedTitles.value.text=text;else titleLines.value=text;}
});
const planClusterId=computed({get:()=>planClusters[selectedId.value]||'',set:value=>{planClusters[selectedId.value]=value;}});
const logCaptureOpen=ref(false),logCaseId=ref(''),logStepId=ref(''),environmentPreview=ref(null),environmentLoading=ref(false),environmentError=ref('');
let environmentSequence=0,environmentPreviewTimer;
const librarySharing=ref(''),suggestedClusterId=ref(''),staleDrafts=reactive({}),evidencePreview=ref(null),observationDrafts=reactive({});
const packageLibrary=ref({version:1,revision:'',buckets:[],unfiled:[]}),bulkExport=ref(null);
const searchRevision=ref(0);
const searchBaselineMatch=ref(null);
const packages=ref([]),selectedId=ref(''),view=ref('overview'),query=ref(''),statusFilter=ref(''),pending=ref(''),loading=ref(true),error=ref(''),notice=ref(''),drafts=reactive({}),selectedCaseId=ref(''),selectedSessionId=ref(''),sessionCaseId=ref(''),newOpen=ref(false),startOpen=ref(false),finishOpen=ref(false),evidenceOpen=ref(false),confirmation=ref(null),clusterFilter=ref(''),newTitle=ref(null);
const createDraft=reactive({title:'',issueUrl:'',issueTitle:'',fixUrl:'',fixTitle:'',summary:''});
const startDraft=reactive({baselineSessionId:'',name:'',purpose:'reproduction',clusterId:'',url:'',rancherVersion:'',kubernetesVersion:'',images:'',configuration:'',fixUrl:'',fixTitle:'',fixCommit:''});
const fixLookup=reactive({overview:null,start:null}),fixLookupError=reactive({overview:'',start:''});
const finishDraft=reactive({finding:'inconclusive',conclusion:''});
const evidenceDraft=reactive({kind:'test-run',sourceId:'',workspaceId:'',includeDatabase:false,description:'',name:'',caseId:'',stepId:''});
const observationKey=()=>`${selectedId.value}/${selectedSessionId.value}/${sessionCaseId.value}`;
const observationBases=reactive({});
const observation=computed({get:()=>observationDrafts[observationKey()]??caseResult.value?.notes??'',set:value=>{
  if(observationBlocked.value)return;
  const key=observationKey();
  if(value===(caseResult.value?.notes||'')){delete observationDrafts[key];delete observationBases[key];return;}
  if(!Object.hasOwn(observationBases,key))observationBases[key]=caseResult.value?.notes||'';
  observationDrafts[key]=value;
}});
const controllers=new Set();let disposed=false;
const packageWorkspaceActive=computed(()=>props.active&&activeTab.value==='packages');
const current=computed(()=>packages.value.find(item=>item.id===selectedId.value));
useAssistantEvidencePackage(() => packageWorkspaceActive.value && !newOpen.value && !librarySharing.value ? current.value : null);
useAssistantIssue('packages', () => packageWorkspaceActive.value && !newOpen.value && !librarySharing.value && current.value && ({url:current.value.issueUrl, title:current.value.issueTitle, fixUrl:current.value.fixUrl}));
const editable=pkg=>({title:pkg.title||'',issueUrl:pkg.issueUrl||'',issueTitle:pkg.issueTitle||'',fixUrl:pkg.fixUrl||'',fixTitle:pkg.fixTitle||'',summary:pkg.summary||'',status:pkg.status||'planning',notes:pkg.notes||'',cases:packageCopy(pkg.cases||[])});
const draft=computed(()=>current.value?drafts[current.value.id]:null);
const composingTitles=computed(()=>packageWorkspaceActive.value&&view.value==='plan'&&composerOpen.value&&!!draft.value&&!!writingLoaded[selectedId.value]);
const dirty=computed(()=>!!current.value&&!!draft.value&&changedPlan(editable(current.value),draft.value));
const filtered=computed(()=>filterPackages(packages.value,query.value,statusFilter.value).filter(pkg=>!clusterFilter.value||pkg.sessions?.some(session=>session.environment?.clusterId===clusterFilter.value)));
const blankCase=ref(null), planCaseEditor=ref(null);
const selectedCase=computed(()=>draft.value?.cases.find(item=>item.id===selectedCaseId.value));
const editingCase=computed(()=>blankCase.value||selectedCase.value);
const showCaseList=computed(()=>draft.value?.cases.length>1||(draft.value?.cases.length===1&&!!blankCase.value));
const sessions=computed(()=>[...(current.value?.sessions||[])].sort((a,b)=>new Date(b.startedAt)-new Date(a.startedAt)));
const session=computed(()=>sessions.value.find(item=>item.id===selectedSessionId.value));
const startBaseline=computed(()=>sessions.value.find(item=>item.id===startDraft.baselineSessionId));
const sessionCase=computed(()=>session.value?.cases?.find(item=>item.id===sessionCaseId.value));
const sessionCaseDraft=computed(()=>draft.value?.cases.find(item=>item.id===sessionCaseId.value));
const canEditSessionCase=computed(()=>session.value?.status==='active'&&!!sessionCaseDraft.value&&!!writingLoaded[selectedId.value]&&!staleDrafts[selectedId.value]&&(!sessionCaseOrigins[selectedId.value]?.[sessionCaseId.value]||sessionCaseOrigins[selectedId.value][sessionCaseId.value]===session.value.id)&&JSON.stringify(comparableCase(current.value?.cases.find(item=>item.id===sessionCaseId.value)))===JSON.stringify(comparableCase(sessionCase.value)));
const caseResult=computed(()=>session.value?.results?.find(item=>item.caseId===sessionCaseId.value));
const observationBlocked=computed(()=>heldObservations[selectedId.value]?.some(item=>item.sessionId===selectedSessionId.value&&item.caseId===sessionCaseId.value)||false);
const progress=computed(()=>sessionProgress(session.value?.results));
const journey=computed(()=>current.value?packageJourney(current.value):null);
const journeyLabel=computed(()=>({plan:current.value?.cases?.length?'Review the test plan':'Write the first case','start-reproduction':'Start a reproduction session','finish-reproduction':'Open the active session','finish-validation':'Open the active session','link-fix':'Link the fix','start-validation':'Validate against the baseline',share:'Open report & share'})[journey.value?.action]||'Open the test plan');
async function lookupFix(scope){
  const fixUrl=(scope==='start'?startDraft.fixUrl:draft.value?.fixUrl||'').trim();
  const packageId=selectedId.value;
  if(!pullRequestReference(fixUrl))return;
  fixLookupError[scope]='';fixLookup[scope]=null;
  await perform('fix-lookup',async()=>{
    try{
      const result=await request('fix-lookup',{fixUrl});
      if(selectedId.value!==packageId||(scope==='start'?startDraft.fixUrl:draft.value?.fixUrl||'').trim()!==fixUrl)return;
      fixLookup[scope]=result.fix;
      if(scope==='start'){startDraft.fixCommit=result.fix.headSha;if(!startDraft.fixTitle.trim())startDraft.fixTitle=result.fix.label;}
      else if(draft.value&&!draft.value.fixTitle.trim())draft.value.fixTitle=result.fix.label;
    }catch(err){fixLookupError[scope]=err.message;}
  });
}
watch([selectedId,()=>draft.value?.fixUrl],()=>{fixLookup.overview=null;fixLookupError.overview='';},{flush:'sync'});
const fixLookupNeedsConnection=message=>/connect GitHub|reconnect|authorization/i.test(String(message||''));
function connectGitHub(){testWorkspaceIntent.value={view:'github'};setActivePanelTab('tests');}
function useLookupIssue(url){if(!draft.value||!safePackageURL(url))return;draft.value.issueUrl=url;draft.value.issueTitle='';}
function followJourney(){
  const action=journey.value?.action;
  if(action==='plan'){view.value='plan';return;}
  if(action==='share'){view.value='share';return;}
  if(action==='link-fix'){view.value='overview';nextTick(()=>document.getElementById('issuePackageFix')?.focus());return;}
  if(action==='finish-reproduction'||action==='finish-validation'){const stage=journey.value.stages.find(item=>item.id===(action==='finish-reproduction'?'reproduction':'validation'));if(stage?.sessionId)chooseSession(stage.sessionId);view.value='sessions';return;}
  if(action==='start-validation'){const baseline=sessions.value.find(item=>item.purpose==='reproduction'&&item.status==='completed'&&item.finding==='reproduced')||sessions.value.find(item=>item.purpose==='reproduction'&&item.status==='completed');if(baseline){prepareValidation(baseline);return;}if(prepareSession())Object.assign(startDraft,{purpose:'validation',name:`Validation ${sessions.value.length+1}`.slice(0,200)});return;}
  if(prepareSession())Object.assign(startDraft,{purpose:'reproduction',name:`Reproduction ${sessions.value.length+1}`.slice(0,200)});
}
const activeSessionCount=computed(()=>packages.value.reduce((sum,pkg)=>sum+(pkg.sessions||[]).filter(item=>item.status==='active').length,0));
const evidenceSources=computed(()=>{const rows=[];for(const cluster of clusterWorkspaces.value){if(session.value?.environment?.clusterId&&cluster.id!==session.value.environment.clusterId)continue;if(evidenceDraft.kind==='test-run'){for(const run of cluster.testRuns||[])if(run.status!=='running'&&packageDate(run.finishedAt)!=='Not recorded')rows.push({key:run.id,sourceId:run.id,clusterId:cluster.id,name:run.name||'Test Lab result',hint:`${clusterDisplayName(cluster.id)} · ${run.status} · ${packageDate(run.startedAt)}`});}else if(evidenceDraft.kind==='cache-snapshot'){for(const snapshot of cluster.snapshots||[])rows.push({key:`${snapshot.workspace}:${snapshot.id}`,sourceId:snapshot.id,workspaceId:snapshot.workspace,clusterId:cluster.id,name:snapshot.name||'Cache snapshot',hint:`${clusterDisplayName(cluster.id)} · ${packageDate(snapshot.createdAt)} · ${packageBytes(snapshot.bytes)}`});}}return rows;});
const sourceKey=ref('');
const sessionEvidence=computed(()=>session.value?.evidence||[]);

const findingOptions=computed(()=>session.value?.purpose==='reproduction'?[{id:'inconclusive',label:'Inconclusive'},{id:'reproduced',label:'Issue reproduced'},{id:'not-reproduced',label:'Issue not reproduced'}]:session.value?.purpose==='validation'?[{id:'inconclusive',label:'Inconclusive'},{id:'validated',label:'Fix validated'},{id:'not-validated',label:'Fix not validated'}]:[{id:'inconclusive',label:'Exploration recorded'},{id:'reproduced',label:'Issue reproduced'},{id:'not-reproduced',label:'Issue not reproduced'},{id:'validated',label:'Fix validated'},{id:'not-validated',label:'Fix not validated'}]);
const formatFinding=value=>({'reproduced':'Issue reproduced','not-reproduced':'Not reproduced','validated':'Fix validated','not-validated':'Not validated','inconclusive':'Inconclusive'}[value]||'Inconclusive');
const resultFor=(active,caseId)=>(active.results||[]).find(item=>item.caseId===caseId);
const stepMarker=stepId=>caseResult.value?.steps?.find(item=>item.stepId===stepId);
const nicePurpose=value=>({reproduction:'Reproduction',validation:'Validation',exploration:'Exploration'}[value]||value);
async function readEvidence(item){await perform('read-evidence',async()=>{const result=await request('read-evidence',{id:current.value.id,sessionId:session.value.id,sourceId:item.id});evidencePreview.value={id:item.id,...result,truncated:result.text.length>400000,text:result.text.slice(0,400000)};});}
const fixShort=pkg=>pullRequestReference(pkg?.fixUrl)?.short||'';
const displayEnvironment=environment=>environment?.clusterId?clusterDisplayName(environment.clusterId,environment.clusterName||'Recorded environment'):(environment?.clusterName||'Manually described environment');
function syncSummary(){issuePackageSummaries.value=packages.value.map(pkg=>({id:pkg.id,revision:pkg.revision,title:pkg.title,status:pkg.status,issueUrl:pkg.issueUrl,fixUrl:pkg.fixUrl,fixTitle:pkg.fixTitle,updatedAt:pkg.updatedAt,sessions:pkg.sessions||[],cases:pkg.cases||[]}));}
function install(pkg,{resetDraft=false}={}){const index=packages.value.findIndex(item=>item.id===pkg.id);if(index<0)packages.value.unshift(pkg);else packages.value.splice(index,1,pkg);if(resetDraft||!drafts[pkg.id])drafts[pkg.id]=editable(pkg);syncSummary();}
async function request(action,fields={}){const controller=new AbortController();controllers.add(controller);const timer=setTimeout(()=>controller.abort(),90000);try{const response=await apiFetch('/api/issue-packages',action?{method:'POST',body:JSON.stringify({action,...fields}),signal:controller.signal}:{signal:controller.signal});if(!response.ok){const failure=new Error(await response.text());failure.status=response.status;throw failure;}return await response.json();}catch(err){if(err.name==='AbortError')throw new Error('This request took too long. Your saved package is still available. Refresh before retrying a change.');throw err;}finally{clearTimeout(timer);controllers.delete(controller);}}
const writingStates=reactive({}),writingLoaded=reactive({}),writingBases=reactive({}),writingRecovered=reactive({}),heldObservations=reactive({});
const writingConflict=ref(null);
const queuedWriting=new Map();
const writingController=createPackageDraftController({request,
  onState:(id,state)=>{if(!disposed)writingStates[id]=state;},
  onSaved:(id,response)=>{
    if(disposed)return;
    if(!response.draft.plan)writingBases[id]=response.currentPlanFingerprint;
    staleDrafts[id]=!!response.planChanged;
    for(const conflict of response.observationConflicts||[]){
      const key=`${id}/${conflict.sessionId}/${conflict.caseId}`;
      if(!Object.hasOwn(observationDrafts,key))continue;
      heldObservations[id]||=[];
      heldObservations[id]=heldObservations[id].filter(item=>item.sessionId!==conflict.sessionId||item.caseId!==conflict.caseId);
      heldObservations[id].push({sessionId:conflict.sessionId,caseId:conflict.caseId,baseNotes:observationBases[key]||'',notes:observationDrafts[key],reason:conflict.reason});
      delete observationDrafts[key];delete observationBases[key];
    }
  }
});
const writingState=computed(()=>writingStates[selectedId.value]||{});
const writingLabel=computed(()=>{
  if(writingState.value.status==='error'||writingState.value.status==='conflict')return 'Draft recovery needs attention';
  if(writingState.value.hasPending)return 'Saving writing draft…';
  if(dirty.value||titleLines.value.trim()||Object.keys(observationDrafts).some(key=>key.startsWith(`${selectedId.value}/`)))return 'Draft secured locally';
  return 'Saved locally';
});
function writingPayload(id){
  const pkg=packages.value.find(item=>item.id===id);
  const observations=(heldObservations[id]||[]).map(({sessionId,caseId,baseNotes,notes})=>({sessionId,caseId,baseNotes,notes}));
  for(const [key,notes] of Object.entries(observationDrafts)){
    if(!key.startsWith(`${id}/`))continue;
    const [,sessionId,caseId]=key.split('/');
    observations.push({sessionId,caseId,baseNotes:observationBases[key]||'',notes});
  }
  return {sessionCaseEdits:Object.entries(sessionCaseOrigins[id]||{}).map(([caseId,sessionId])=>({sessionId,caseId})),titleLines:titleDrafts[id]||'',planClusterId:planClusters[id]||'',basePlanFingerprint:writingBases[id],plan:pkg&&drafts[id]&&changedPlan(editable(pkg),drafts[id])?packageCopy(drafts[id]):null,observations};
}
function applyWritingRecovery(id,response){
  const pkg=packages.value.find(item=>item.id===id);if(!pkg)return;
  for(const key of Object.keys(observationDrafts))if(key.startsWith(`${id}/`)){delete observationDrafts[key];delete observationBases[key];}
  drafts[id]=response.draft.plan?editable(response.draft.plan):editable(pkg);
  titleDrafts[id]=response.draft.titleLines||'';
  sessionCaseOrigins[id]=Object.fromEntries((response.draft.sessionCaseEdits||[]).map(item=>[item.caseId,item.sessionId]));
  planClusters[id]=response.draft.revision?(response.draft.planClusterId||''):(suggestedClusterId.value||pkg.sessions?.at(-1)?.environment?.clusterId||'');
  if(selectedId.value===id)composerOpen.value=!!titleDrafts[id].trim();
  writingBases[id]=response.draft.plan?response.draft.basePlanFingerprint:response.currentPlanFingerprint;
  staleDrafts[id]=!!response.planChanged;
  heldObservations[id]=[];
  for(const item of response.draft.observations||[]){
    const saved=pkg.sessions?.find(session=>session.id===item.sessionId)?.results?.find(result=>result.caseId===item.caseId);
    const conflict=response.observationConflicts?.find(row=>row.sessionId===item.sessionId&&row.caseId===item.caseId);
    if(!conflict&&saved&&(saved.notes||'')===item.notes)continue;
    if(conflict){heldObservations[id].push({...item,reason:conflict.reason});continue;}
    const key=`${id}/${item.sessionId}/${item.caseId}`;
    observationDrafts[key]=item.notes;observationBases[key]=item.baseNotes;
  }
  writingRecovered[id]=packageDraftHasWriting(response.draft);
  writingLoaded[id]=true;
  queuedWriting.set(id,JSON.stringify(writingPayload(id)));
  if(selectedId.value===id)selectedCaseId.value=drafts[id].cases[0]?.id||'';
}
async function loadWriting(id,force=false){
  if(writingLoaded[id]&&!force)return;
  try{const response=await writingController.load(id,{force});if(!disposed)applyWritingRecovery(id,response);}
  catch(err){if(!disposed)error.value=`Writing recovery could not open: ${err.message}`;}
}
async function persistWriting(id){
  if(!writingLoaded[id])throw new Error('Wait for writing recovery before saving.');
  const payload=writingPayload(id);queuedWriting.set(id,JSON.stringify(payload));
  await writingController.write(id,payload);
}
async function reviewWriting(){
  const id=selectedId.value;
  await perform('review-draft',async()=>{
    const response=await request('draft-read',{id});
    writingConflict.value={id,local:packageCopy(writingPayload(id)),remote:response};
  });
}
async function resolveWriting(useLocal){
  const review=writingConflict.value;if(!review)return;
  if(JSON.stringify(writingPayload(review.id))!==JSON.stringify(review.local)){review.local=packageCopy(writingPayload(review.id));error.value='Your writing changed while the review was open. Review the updated copy before choosing.';return;}
  await perform('recover-draft',async()=>{
    const latest=await writingController.load(review.id,{force:true});
    if(latest.draft.revision!==review.remote.draft.revision){review.remote=latest;throw new Error('The recovered draft changed again. Review the latest saved writing before choosing.');}
    const fresh=await request();const pkg=fresh.packages?.find(item=>item.id===review.id);
    if(!pkg)throw new Error('This package was removed in another view. Copy your writing before leaving.');
    install(pkg);
    if(useLocal){
      const local=review.local;
      const conflicts=(local.observations||[]).filter(item=>{
        const active=pkg.sessions?.find(session=>session.id===item.sessionId);
        const result=active?.results?.find(result=>result.caseId===item.caseId);
        return !active||active.status!=='active'||!result||(result.notes||'')!==item.baseNotes;
      }).map(item=>({sessionId:item.sessionId,caseId:item.caseId,reason:'The saved session or observation changed. This recovered text is kept separately.'}));
      applyWritingRecovery(review.id,{...latest,draft:{...latest.draft,...local},planChanged:!!local.plan&&local.basePlanFingerprint!==latest.currentPlanFingerprint,observationConflicts:conflicts});
    }else applyWritingRecovery(review.id,latest);
    await persistWriting(review.id);writingConflict.value=null;notice.value='Writing recovery updated. Save plan or save observations when ready.';
  });
}
async function keepPlanDraft(){
  const id=selectedId.value;
  await perform('keep-draft',async()=>{
    const records=await request();const pkg=records.packages?.find(item=>item.id===id);
    if(!pkg)throw new Error('This package was removed. Copy your writing before leaving.');
    const response=await request('draft-read',{id});
    install(pkg);writingBases[id]=response.currentPlanFingerprint;staleDrafts[id]=false;
    await persistWriting(id);
  });
}
watch(()=>JSON.stringify(Object.keys(drafts).filter(id=>writingLoaded[id]&&packages.value.some(pkg=>pkg.id===id)).map(id=>[id,writingPayload(id)])),()=>{
  for(const id of Object.keys(drafts)){
    if(!writingLoaded[id]||!packages.value.some(pkg=>pkg.id===id))continue;
    const payload=writingPayload(id),text=JSON.stringify(payload);
    if(queuedWriting.get(id)===text)continue;
    queuedWriting.set(id,text);writingController.queue(id,payload);
  }
});
function recoverableObservation(item){return sessions.value.some(session=>session.id===item.sessionId&&session.status==='active'&&session.cases.some(c=>c.id===item.caseId));}
async function useRecoveredObservation(item){
  const id=current.value.id;
  await perform('recover-observation',async()=>{
    const records=await request(),pkg=records.packages?.find(pkg=>pkg.id===id);
    const session=pkg?.sessions?.find(session=>session.id===item.sessionId);
    const result=session?.results?.find(result=>result.caseId===item.caseId);
    if(!pkg||session?.status!=='active'||!result)throw new Error('This session is no longer editable. Your recovered text remains available to copy.');
    install(pkg);heldObservations[id]=heldObservations[id].filter(row=>row!==item);
    const key=`${id}/${item.sessionId}/${item.caseId}`;
    observationDrafts[key]=item.notes;observationBases[key]=result.notes||'';
    await persistWriting(id);selectedSessionId.value=item.sessionId;sessionCaseId.value=item.caseId;startOpen.value=false;finishOpen.value=false;evidenceOpen.value=false;logCaptureOpen.value=false;view.value='sessions';
    notice.value='Recovered text is ready to review. Save the observation when you are ready.';
  });
}
function flushWritingOnHide(){if(document.visibilityState==='hidden')for(const id of Object.keys(writingStates))if(writingStates[id].hasPending)writingController.flush(id).catch(()=>{});}
async function perform(label,fn){if(pending.value)return false;pending.value=label;error.value='';notice.value='';try{await fn();return true;}catch(err){if(!disposed)error.value=err.message;return false;}finally{pending.value='';}}

async function saveOrganization(library){await perform('organize',async()=>{const result=await request('library-save',{library});packageLibrary.value=result.library;notice.value='Library organization saved.';});}
function prepareBulkExport(bucketId){bulkExport.value={bucketId,includeNotes:false,includeEvidence:false,library:packageCopy(packageLibrary.value)};}
async function exportOrganization(){const options={...bulkExport.value};await perform('bulk-export',async()=>{const result=await request('library-export',{...options,revision:options.library.revision});notice.value=`Exported ${result.packages} packages to Downloads: ${result.filename}`;bulkExport.value=null;});}
async function runCaseAutomation(caseId){await perform('prepare-automation',async()=>{const result=await request('automation-prepare',{id:current.value.id,sessionId:session.value.id,caseId});testWorkspaceIntent.value={packageAutomation:result};setActivePanelTab('tests');});}

async function refresh(){
  await perform('refresh',async()=>{
    const result=await request(),previous=packages.value;
    packages.value=result.packages||[];packageLibrary.value=result.library;
    for(const pkg of packages.value){
      const old=previous.find(item=>item.id===pkg.id);
      const hadChanges=old&&drafts[pkg.id]&&changedPlan(editable(old),drafts[pkg.id]);
      if(hadChanges){
        if(changedPlan(editable(old),editable(pkg))){staleDrafts[pkg.id]=true;notice.value='A newer saved plan was found. Your writing is preserved; review it before saving.';}
      }else if(drafts[pkg.id]){
        drafts[pkg.id]=editable(pkg);
        if(result.planFingerprints?.[pkg.id])writingBases[pkg.id]=result.planFingerprints[pkg.id];
      }
    }
    syncSummary();searchRevision.value++;
    
  });
  loading.value=false;consumeIntent();
}
function choosePackage(id,force=false){if(pending.value&&!force)return;blankCase.value=null;searchBaselineMatch.value=null;logCaptureOpen.value=false;composerOpen.value=false;focusWriting.value=false;copiedPlan.value='';copySessionId.value='';librarySharing.value='';selectedId.value=id;if(current.value&&!drafts[id])drafts[id]=editable(current.value);selectedCaseId.value=draft.value?.cases[0]?.id||'';selectedSessionId.value=sessions.value[0]?.id||'';sessionCaseId.value=session.value?.cases[0]?.id||'';view.value='overview';newOpen.value=false;startOpen.value=false;finishOpen.value=false;evidenceOpen.value=false;confirmation.value=null;error.value='';notice.value='';return loadWriting(id);}
async function openSearchPlan({packageId,caseId,sessionId,sourceId}){
  if(pending.value)return;
  if(!packages.value.some(pkg=>pkg.id===packageId)){error.value='This plan is no longer in the library. Refresh saved packages and search again.';return;}
  await choosePackage(packageId);
  if(disposed||selectedId.value!==packageId||!current.value)return;
  composerOpen.value=false;
  if(sessionId){
    if(!current.value.sessions?.some(item=>item.id===sessionId)){notice.value='That saved session is no longer available. Search again to refresh the results.';return;}
    chooseSession(sessionId);if(caseId&&session.value?.cases?.some(item=>item.id===caseId))sessionCaseId.value=caseId;view.value='sessions';
    if(sourceId&&session.value?.baseline?.sessionId===sourceId)searchBaselineMatch.value={sourceId,caseId:caseId||''};
  }
  else if(caseId){
    if(!draft.value?.cases.some(item=>item.id===caseId)){notice.value='This match is in the saved plan. Your recovered writing has different cases; review it before saving.';return;}
    selectedCaseId.value=caseId;view.value='plan';
  }
  else view.value='overview';
}
async function openSearchHistory({packageId,sourceId}){
  await perform('open-saved-markdown',()=>request('plan-folder-history-open',{id:packageId,sourceId}));
}
async function importSearchRepo({packageId,gitPath,repository,gitBranch}){
  let result;
  const ok=await perform('import-repository-plan',async()=>{result=await request('plan-git-import',{id:packageId||'',gitPath,repository,gitBranch});});
  if(!ok||disposed)return;
  if(!result.package?.id){error.value='The imported plan response was incomplete. Refresh saved packages before trying again.';return;}
  planFilesChanged(result);importedPlan(result.package);
}
function openNew(issue={}){
  if(pending.value||!packageWorkspaceActive.value)return;
  const initial={title:issue.title||'',issueUrl:issue.url||'',issueTitle:issue.title||'',fixUrl:'',fixTitle:'',summary:issue.body||''};
  Object.assign(createDraft,initial);librarySharing.value='';newOpen.value=true;
  nextTick(()=>newTitle.value?.focus({preventScroll:true}));
}
async function createPackage(){await perform('create',async()=>{const result=await request('create',createDraft);install(result.package);packageLibrary.value.unfiled.push(result.package.id);query.value='';statusFilter.value='';clusterFilter.value='';choosePackage(result.package.id,true);notice.value='Package created. Start shaping the test plan.';view.value='plan';});}
async function savePlan(){
  const problem=packagePlanProblem(draft.value);
  if(problem){
    error.value=problem.message;
    if(problem.caseId){
      view.value='plan';composerOpen.value=false;blankCase.value=null;selectedCaseId.value=problem.caseId;
      nextTick(()=>{
        if(selectedCase.value?.title.trim())planCaseEditor.value?.focusSteps();
        else planCaseEditor.value?.focusTitle();
      });
    }
    return;
  }
  const id=current.value.id;
  if(staleDrafts[id]){
    error.value='Review the newer saved version before replacing it with this draft.';
    return;
  }
  await perform('save',async()=>{
    await persistWriting(id);
    if(staleDrafts[id])throw new Error('The saved plan changed while recovering your writing. Review it before saving.');
    await applyPendingSessionCases(id);
    const result=await request('update',{id,revision:current.value.revision,...packageCopy(draft.value)});
    install(result.package,{resetDraft:true});
    writingBases[id]=result.currentPlanFingerprint;staleDrafts[id]=false;
    await persistWriting(id);
    writingRecovered[id]=false;notice.value='Plan saved.';
    try{
      const files=await request('plan-folder',{id,revision:result.package.revision,environment:{clusterId:planClusters[id]||''}});
      if(files.folder?.warning)notice.value=`Plan saved. ${files.folder.warning}`;
    }catch(err){notice.value=`Plan saved. Markdown files need attention: ${err.message}`;}
  });
}
function openComposer(){
  if(pending.value||!draft.value||!writingLoaded[selectedId.value]||!packageWorkspaceActive.value||view.value!=='plan')return;
  composerOpen.value=true;copiedPlan.value='';
}
function closeComposer(){
  suggestedTitles.value=null;composerOpen.value=false;
  nextTick(()=>batchTitlesButton.value?.focus());
}
const batchTitlesButton=ref(null);
const assistantTarget=computed(()=>{
  const pkg=current.value;
  if(!pkg||!draft.value||!packageWorkspaceActive.value||newOpen.value||librarySharing.value)return null;
  if(!['overview','plan'].includes(view.value)||pending.value||!writingLoaded[pkg.id])return null;
  if(writingConflict.value||staleDrafts[pkg.id]||writingState.value.status==='conflict'||draft.value.cases.length>=250)return null;
  return {id:pkg.id,title:pkg.title};
});
watch(assistantTarget,(target,_,onCleanup)=>{
  if(target)onCleanup(registerAssistantPlanTarget(target,reviewAssistantTitles));
},{immediate:true,flush:'sync'});
watch([selectedId,view,packageWorkspaceActive],()=>{
  if(view.value!=='plan'||!packageWorkspaceActive.value||suggestedTitles.value?.id!==selectedId.value)suggestedTitles.value=null;
},{flush:'sync'});
function reviewAssistantTitles(text){
  const target=assistantTarget.value;
  if(!target)return {ok:false,error:'Open an editable issue package to review these titles.'};
  const lines=typeof text==='string'?parseCaseTitles(text):[];
  if(!lines.length)return {ok:false,error:'Enter one or more case titles to review.'};
  const existing=suggestedTitles.value?.text??titleLines.value;
  const joined=existing+(existing&&!existing.endsWith('\n')?'\n':'')+lines.join('\n');
  const problem=caseTitlesError(parseCaseTitles(joined),draft.value.cases.length);
  if(problem)return {ok:false,error:problem};
  if(new TextEncoder().encode(joined).length>128000)return {ok:false,error:'Shorten the title list before adding more cases.'};
  view.value='plan';
  suggestedTitles.value={id:target.id,text:joined};
  composerOpen.value=true;
  return {ok:true};
}
const canWriteCase=computed(()=>packageWorkspaceActive.value&&view.value==='plan'&&!!writingLoaded[selectedId.value]&&!pending.value);
function newCase(title=''){
  return {id:newPackageRecordID(),title,preconditions:'',expected:'',automation:'manual',automationUrl:'',selection:[],steps:[]};
}
function startCase(){
  if(!canWriteCase.value||draft.value.cases.length>=250)return;
  const untitled=draft.value.cases.find(item=>!item.title.trim());
  if(untitled){blankCase.value=null;selectedCaseId.value=untitled.id;}
  else if(!blankCase.value)blankCase.value=newCase();
  nextTick(()=>planCaseEditor.value?.focusTitle());
}
watch([canWriteCase,()=>draft.value?.cases.length,composerOpen],()=>{
  if(canWriteCase.value&&!draft.value.cases.length&&!composerOpen.value&&!blankCase.value)startCase();
});
function cancelBlankCase(){
  blankCase.value=null;
  nextTick(()=>planCaseEditor.value?.focusTitle());
}
function editPlanCase(item){
  if(item.id===blankCase.value?.id){
    draft.value.cases.push(item);
    selectedCaseId.value=item.id;
    blankCase.value=null;
  }else updateCase(item);
}
function saveCaseShortcut(event){
  if(event.key!=='Enter'||event.isComposing||(!event.metaKey&&!event.ctrlKey)||event.altKey||event.shiftKey)return;
  event.preventDefault();
  if(canWriteCase.value&&dirty.value)savePlan();
}
function createCases(titles){
  if(!canWriteCase.value||!titles.length||draft.value.cases.length+titles.length>250)return;
  const cases=titles.map(title=>newCase(title));
  draft.value.cases.push(...cases);
  selectedCaseId.value=cases[0].id;blankCase.value=null;suggestedTitles.value=null;titleLines.value='';composerOpen.value=false;copiedPlan.value='';
  notice.value=(cases.length===1?'Added 1 case.':`Added ${cases.length} cases.`)+' Save plan when ready.';
  nextTick(()=>planCaseEditor.value?.focusSteps());
}
async function preparePlanFiles(){
  if(pending.value||!writingLoaded[selectedId.value])return false;
  if(titleLines.value.trim()){composerOpen.value=true;error.value='Add your unfinished titles to the plan before saving its files.';return false;}
  if(dirty.value){await savePlan();if(dirty.value)return false;}
  await persistWriting(selectedId.value);
  await planStorageRequest('plan-folder',{id:selectedId.value,revision:current.value.revision});
  return true;
}
function planStorageRequest(action,fields){return request(action,action==='plan-folder'||action==='plan-folder-open'?{...fields,environment:{clusterId:planClusterId.value}}:fields);}
let planImportWarning='';
function planFilesChanged(result){if(result.library)packageLibrary.value=result.library;if(result.package)planImportWarning=result.warning||'';}
function importedPlan(pkg){const warning=planImportWarning;planImportWarning='';imported(pkg);if(warning)notice.value=`Plan imported. ${warning}`;}
async function copyPlanMarkdown(){
  if(pending.value)return;
  if(titleLines.value.trim()){composerOpen.value=true;error.value='Add the titles to your plan before copying Markdown.';return;}
  if(dirty.value){await savePlan();if(dirty.value)return;}
  await perform('copy-plan',async()=>{
    const id=current.value.id;await persistWriting(id);
    const result=await request('plan-markdown',{id,revision:current.value.revision,environment:{clusterId:copySessionId.value?'':planClusterId.value},sessionId:copySessionId.value});
    copiedPlan.value=result.markdown;
    try{await writeTextToClipboard(result.markdown);notice.value='Markdown copied. Ready to paste into GitHub.';}
    catch{throw new Error('Clipboard access was unavailable. Your Markdown is ready below; select it and copy.');}
  });
}
function exitFocusOnEscape(event){if(event.key==='Escape')focusWriting.value=false;}
watch([selectedId,view,activeTab],()=>{if(view.value!=='plan'||activeTab.value!=='packages'||!selectedId.value)focusWriting.value=false;copiedPlan.value='';});
watch([()=>JSON.stringify(draft.value),planClusterId,copySessionId],()=>{copiedPlan.value='';});
function updateSessionCaseDraft(value){sessionCaseOrigins[selectedId.value]||={};const fields=item=>JSON.stringify({title:item?.title||'',preconditions:item?.preconditions||'',expected:item?.expected||'',steps:item?.steps||[]});if(fields(value)===fields(sessionCase.value))delete sessionCaseOrigins[selectedId.value][value.id];else sessionCaseOrigins[selectedId.value][value.id]=session.value.id;updateCase(value);}
function updateCase(value){const index=draft.value.cases.findIndex(item=>item.id===value.id);if(index>=0)draft.value.cases.splice(index,1,value);}
function removeCase(caseId){
  if(pending.value||!draft.value)return;
  const index=draft.value.cases.findIndex(item=>item.id===caseId);if(index<0)return;
  removedCase.value={packageId:selectedId.value,index,item:packageCopy(draft.value.cases[index]),sessionId:sessionCaseOrigins[selectedId.value]?.[caseId]||''};
  copiedPlan.value='';if(sessionCaseOrigins[selectedId.value])delete sessionCaseOrigins[selectedId.value][caseId];
  draft.value.cases.splice(index,1);selectedCaseId.value=draft.value.cases[Math.min(index,draft.value.cases.length-1)]?.id||'';
}
function undoRemoveCase(){
  const removed=removedCase.value;if(!removed||removed.packageId!==selectedId.value||pending.value||draft.value.cases.length>=250)return;
  if(!draft.value.cases.some(item=>item.id===removed.item.id)){
    draft.value.cases.splice(Math.min(removed.index,draft.value.cases.length),0,packageCopy(removed.item));
    if(removed.sessionId){sessionCaseOrigins[selectedId.value]||={};sessionCaseOrigins[selectedId.value][removed.item.id]=removed.sessionId;}
  }
  selectedCaseId.value=removed.item.id;blankCase.value=null;composerOpen.value=false;removedCase.value=null;
}
function prepareSession(){logCaptureOpen.value=false;if(dirty.value){error.value='Save the plan before starting a session. The session preserves that saved revision.';return false;}Object.assign(startDraft,{baselineSessionId:'',name:`${sessions.value.length?'Validation':'Reproduction'} ${sessions.value.length+1}`,purpose:sessions.value.length?'validation':'reproduction',clusterId:planClusterId.value||suggestedClusterId.value||clusterFilter.value||sessions.value[0]?.environment?.clusterId||'',url:'',rancherVersion:'',kubernetesVersion:'',images:'',configuration:'',fixUrl:current.value.fixUrl||'',fixTitle:current.value.fixTitle||'',fixCommit:''});fixLookup.start=null;fixLookupError.start='';startOpen.value=true;view.value='sessions';return true;}
function prepareValidation(baseline){
  if(pending.value||baseline?.status!=='completed')return;
  logCaptureOpen.value=false;finishOpen.value=false;evidenceOpen.value=false;
  Object.assign(startDraft,{baselineSessionId:baseline.id,name:`Validate · ${baseline.name}`.slice(0,200),purpose:'validation',clusterId:'',url:'',rancherVersion:'',kubernetesVersion:'',images:'',configuration:baseline.environment?.configuration||'',fixUrl:current.value.fixUrl||'',fixTitle:current.value.fixTitle||'',fixCommit:''});fixLookup.start=null;fixLookupError.start='';
  startOpen.value=true;view.value='sessions';
  nextTick(()=>document.getElementById('package-session-start')?.scrollIntoView({block:'start',behavior:window.matchMedia?.('(prefers-reduced-motion: reduce)').matches?'auto':'smooth'}));
}
function loadCaseReport(caseId){
  return request('case-report',{id:current.value.id,sessionId:session.value.id,caseId});
}
function selectExecutionCase(id){sessionCaseId.value=id;nextTick(()=>document.getElementById('package-execution')?.focus({preventScroll:true}));}
function evidenceForCase({caseId}){sessionCaseId.value=caseId;prepareEvidence();nextTick(()=>document.getElementById('package-evidence-form')?.scrollIntoView({block:'center',behavior:window.matchMedia?.('(prefers-reduced-motion: reduce)').matches?'auto':'smooth'}));}
function environmentInput(){return {clusterId:startDraft.clusterId,url:startDraft.url,rancherVersion:startDraft.rancherVersion,kubernetesVersion:startDraft.kubernetesVersion,images:startDraft.images.split('\n').map(value=>value.trim()).filter(Boolean),configuration:startDraft.configuration};}
async function previewEnvironment(fresh=false){
  const sequence=++environmentSequence;
  if(!startOpen.value||!startDraft.clusterId){environmentPreview.value=null;environmentLoading.value=false;environmentError.value='';return;}
  if(!fresh&&environmentPreview.value?.clusterId!==startDraft.clusterId)environmentPreview.value=null;
  environmentLoading.value=true;environmentError.value='';
  const load=async()=>{try{const result=await request(fresh?'refresh-environment':'preview-environment',{environment:environmentInput()});if(sequence===environmentSequence&&!disposed)environmentPreview.value=result.environment;}catch(err){if(sequence===environmentSequence&&!disposed)environmentError.value=err.message;}finally{if(sequence===environmentSequence)environmentLoading.value=false;}};
  if(fresh)await perform('refresh-environment',load);else await load();
}
async function prepareLogCapture(caseId=sessionCaseId.value,stepId=''){
  if(pending.value)return;
  evidenceOpen.value=false;finishOpen.value=false;logCaseId.value=caseId;logStepId.value=stepId;logCaptureOpen.value=true;
  await nextTick();const form=document.getElementById('package-log-capture');form?.focus({preventScroll:true});form?.scrollIntoView({behavior:window.matchMedia?.('(prefers-reduced-motion: reduce)').matches?'auto':'smooth',block:'center'});
}
async function captureLogs(fields){await perform('capture-logs',async()=>{await sessionMutation('capture-logs',fields);logCaptureOpen.value=false;notice.value='Log snapshot preserved with this session. Its pod identity, capture time, and requested window are recorded.';});}
async function startSession(){await perform('start',async()=>{const before=new Set((current.value.sessions||[]).map(item=>item.id));const environment={clusterId:startDraft.clusterId,url:startDraft.url,rancherVersion:startDraft.rancherVersion,kubernetesVersion:startDraft.kubernetesVersion,images:startDraft.images.split('\n').map(value=>value.trim()).filter(Boolean),configuration:startDraft.configuration};const fixUrl=startDraft.purpose==='validation'||startDraft.baselineSessionId?startDraft.fixUrl.trim():'';const result=await request('start-session',{id:current.value.id,revision:current.value.revision,name:startDraft.name,purpose:startDraft.purpose,baselineSessionId:startDraft.baselineSessionId,fixUrl,fixTitle:fixUrl?startDraft.fixTitle:'',fixCommit:fixUrl?startDraft.fixCommit.trim().toLowerCase():'',environment});install(result.package);selectedSessionId.value=result.package.sessions.find(item=>!before.has(item.id))?.id||result.package.sessions.at(-1)?.id;sessionCaseId.value=session.value?.cases?.[0]?.id||'';startOpen.value=false;notice.value='Session started. Steps are manual timestamps; no background collection has started.';});}
function chooseSession(id){if(pending.value)return;searchBaselineMatch.value=null;logCaptureOpen.value=false;selectedSessionId.value=id;sessionCaseId.value=session.value?.cases?.[0]?.id||'';startOpen.value=false;finishOpen.value=false;evidenceOpen.value=false;}
async function sessionMutation(action,fields={}){if(['case-result','finish-session'].includes(action))await persistWriting(current.value.id);if(action==='finish-session'&&heldObservations[current.value.id]?.some(item=>item.sessionId===session.value.id))throw new Error('Review the recovered observations for this session before preserving it.');if(action==='case-result'&&heldObservations[current.value.id]?.some(item=>item.sessionId===session.value.id&&item.caseId===fields.caseId))throw new Error('This case has a recovered observation conflict. Review or discard that separate recovery copy before replacing its saved result.');const result=await request(action,{id:current.value.id,revision:current.value.revision,sessionId:session.value.id,...fields});install(result.package);}
async function applyPendingSessionCases(id,onlyCaseId='',onlySessionId=''){
  let changed=0;
  for(const [caseId,sessionId] of Object.entries(sessionCaseOrigins[id]||{})){
    if((onlyCaseId&&onlyCaseId!==caseId)||(onlySessionId&&onlySessionId!==sessionId))continue;
    const item=drafts[id]?.cases.find(item=>item.id===caseId);
    if(!item)throw new Error('This case has unfinished session details. Restore it in the plan or discard the draft before removing it.');
    const previous=current.value.sessions.find(session=>session.id===sessionId)?.cases.find(c=>c.id===caseId);
    const detailFields=({title='',preconditions='',expected='',steps=[]}={})=>JSON.stringify({title,preconditions,expected,steps});
    const detailsChanged=detailFields(previous)!==detailFields(item);
    const result=await request('update-session-case',{id,revision:current.value.revision,sessionId,caseId,cases:[packageCopy(item)]});
    if(detailsChanged)changed++;
    install(result.package);writingBases[id]=result.currentPlanFingerprint;staleDrafts[id]=false;
    delete sessionCaseOrigins[id][caseId];
    await persistWriting(id);
  }
  return changed;
}
async function saveSessionCaseDetails(){
  if(!canEditSessionCase.value)return;
  const problem=packagePlanProblem({title:'Case details',cases:[sessionCaseDraft.value]});
  if(problem){error.value=problem.message;return;}
  await perform('session-case',async()=>{
    const id=current.value.id;await persistWriting(id);
    if(staleDrafts[id])throw new Error('The saved plan changed. Review your draft before applying case details.');
    sessionCaseOrigins[id]||={};sessionCaseOrigins[id][sessionCaseId.value]=session.value.id;
    await applyPendingSessionCases(id,sessionCaseId.value);
    notice.value='Case details updated in this session and the plan. Review the new steps and choose the outcome again.';
  });
}
async function markStep(step,done){await perform('step',()=>sessionMutation('mark-step',{caseId:sessionCaseId.value,stepId:step.id,done}));}
async function outcome(value){await perform('outcome',async()=>{await sessionMutation('case-result',{caseId:sessionCaseId.value,outcome:value,notes:observation.value});delete observationDrafts[observationKey()];delete observationBases[observationKey()];await persistWriting(current.value.id);});}
async function saveObservation(){await perform('observation',async()=>{await sessionMutation('case-result',{caseId:sessionCaseId.value,outcome:caseResult.value?.outcome||'not-run',notes:observation.value});delete observationDrafts[observationKey()];delete observationBases[observationKey()];await persistWriting(current.value.id);notice.value='Observation saved with this case.';});}
function prepareFinish(){logCaptureOpen.value=false;finishDraft.finding='inconclusive';finishDraft.conclusion='';finishOpen.value=true;evidenceOpen.value=false;}
async function finishSession(){await perform('finish',async()=>{
  await persistWriting(current.value.id);
  if(staleDrafts[current.value.id])throw new Error('Review the newer saved plan before finishing this session with edited case details.');
  if(await applyPendingSessionCases(current.value.id,'',session.value.id)){notice.value='Case details saved. Review the updated steps and outcomes before preserving this session.';return;}
  if(heldObservations[current.value.id]?.some(item=>item.sessionId===session.value.id))throw new Error('Review the recovered observations for this session before preserving it.');
  for(const item of session.value.results||[]){
    const key=`${selectedId.value}/${selectedSessionId.value}/${item.caseId}`;
    if(Object.hasOwn(observationDrafts,key)&&observationDrafts[key]!==item.notes)await sessionMutation('case-result',{caseId:item.caseId,outcome:item.outcome,notes:observationDrafts[key]});
    delete observationDrafts[key];delete observationBases[key];
  }
  await sessionMutation('finish-session',{finding:finishDraft.finding,conclusion:finishDraft.conclusion});
  await persistWriting(current.value.id);finishOpen.value=false;notice.value='Session preserved. Its cases, results, and evidence are now read-only.';
});}
function prepareEvidence(){logCaptureOpen.value=false;Object.assign(evidenceDraft,{kind:'test-run',sourceId:'',workspaceId:'',includeDatabase:false,description:'',name:'',caseId:sessionCaseId.value,stepId:''});sourceKey.value='';evidenceOpen.value=true;finishOpen.value=false;}
async function refreshEvidence(){await perform('refresh-evidence',async()=>{await refreshClusterWorkspaces({fresh:true});if(clusterWorkspaceError.value)throw new Error(clusterWorkspaceError.value);notice.value='Saved lab evidence refreshed.';});}
async function attachEvidence(){await perform('evidence',async()=>{const source=evidenceSources.value.find(item=>item.key===sourceKey.value);await sessionMutation('attach-evidence',{...evidenceDraft,sourceId:source?.sourceId||'',workspaceId:source?.workspaceId||''});evidenceOpen.value=false;notice.value='Evidence attached. Copied files stay with this package if the lab source is cleaned up.';});}
async function confirmAction(){const action=confirmation.value;if(!action)return;await perform('delete',async()=>{if(action.action==='discard-recovery'){heldObservations[current.value.id]=[];await persistWriting(current.value.id);confirmation.value=null;return;}if(action.action==='discard'){await writingController.flush(current.value.id);const records=await request();const saved=(records.packages||[]).find(item=>item.id===current.value.id);if(!saved)throw new Error('The saved package no longer exists. Export your draft text before leaving.');install(saved,{resetDraft:true});sessionCaseOrigins[saved.id]={};const response=await request('draft-read',{id:saved.id});writingBases[saved.id]=response.currentPlanFingerprint;staleDrafts[saved.id]=false;await persistWriting(saved.id);writingRecovered[saved.id]=false;confirmation.value=null;return;}const result=await request(action.action,{id:current.value.id,revision:current.value.revision,sessionId:action.sessionId,sourceId:action.sourceId,confirm:'confirm'});confirmation.value=null;if(action.action==='delete'){const removed=selectedId.value;writingController.forget(removed);delete writingStates[removed];delete writingLoaded[removed];delete writingBases[removed];delete writingRecovered[removed];delete heldObservations[removed];queuedWriting.delete(removed);packages.value=packages.value.filter(item=>item.id!==removed);packageLibrary.value.unfiled=packageLibrary.value.unfiled.filter(id=>id!==removed);for(const b of packageLibrary.value.buckets)b.packageIds=b.packageIds.filter(id=>id!==removed);delete drafts[removed];delete titleDrafts[removed];delete planClusters[removed];delete sessionCaseOrigins[removed];for(const key of Object.keys(observationDrafts))if(key.startsWith(`${removed}/`)){delete observationDrafts[key];delete observationBases[key];}selectedId.value='';syncSummary();if(packages.value[0])choosePackage(packages.value[0].id,true);}else{install(result.package);if(action.action==='delete-session'){for(const [caseId,sessionId] of Object.entries(sessionCaseOrigins[current.value.id]||{}))if(sessionId===action.sessionId)delete sessionCaseOrigins[current.value.id][caseId];if(copySessionId.value===action.sessionId)copySessionId.value='';for(const key of Object.keys(observationDrafts))if(key.startsWith(`${current.value.id}/${action.sessionId}/`)){delete observationDrafts[key];delete observationBases[key];}await persistWriting(current.value.id);selectedSessionId.value=sessions.value[0]?.id||'';sessionCaseId.value=session.value?.cases?.[0]?.id||'';}}notice.value='Removed from your local package library.';});}
function ask(action,fields={}){confirmation.value={action,id:current.value.id,caseId:selectedCaseId.value,...fields};}
async function openURL(url){if(!safePackageURL(url))return;await perform('open',async()=>{const response=await apiFetch('/api/open-url',{method:'POST',body:JSON.stringify({url})});if(!response.ok)throw new Error(await response.text());});}
function imported(pkg){install(pkg);if(!packageLibrary.value.unfiled.includes(pkg.id))packageLibrary.value.unfiled.push(pkg.id);query.value='';statusFilter.value='';clusterFilter.value='';librarySharing.value='';choosePackage(pkg.id);notice.value='Package imported as a new local copy. Nothing was run.';}
function consumeIntent(){if(loading.value||pending.value||activeTab.value!=='packages'||!issuePackageIntent.value)return;const intent=issuePackageIntent.value;issuePackageIntent.value=null;clusterFilter.value=intent.create?'':intent.clusterId||'';suggestedClusterId.value=intent.clusterId||'';query.value='';statusFilter.value='';if(intent.create){openNew(intent.issue||{});return;}if(intent.caseId){openSearchPlan(intent);return;}if(intent.packageId&&packages.value.some(item=>item.id===intent.packageId)){choosePackage(intent.packageId);if(intent.sessionId){selectedSessionId.value=intent.sessionId;sessionCaseId.value=session.value?.cases?.[0]?.id||'';view.value='sessions';}}}
watch([activeTab,issuePackageIntent,pending],consumeIntent);
watch(activeTab,(tab)=>{if(tab==='packages'&&!loading.value&&!pending.value)refresh();});

watch([()=>JSON.stringify(environmentInput()),startOpen],()=>{
  ++environmentSequence;clearTimeout(environmentPreviewTimer);
  if(!startOpen.value||!startDraft.clusterId){previewEnvironment();return;}
  environmentLoading.value=true;environmentPreviewTimer=setTimeout(()=>previewEnvironment(),200);
});
watch(()=>evidenceDraft.kind,()=>{sourceKey.value='';evidenceDraft.includeDatabase=false;});
watch(()=>evidenceDraft.caseId,()=>{evidenceDraft.stepId='';});
function beforeUnload(event){if(Object.values(writingStates).some(state=>state.hasPending||state.status==='error'||state.status==='conflict')){event.preventDefault();event.returnValue='';}}
onMounted(()=>{window.addEventListener('keydown',exitFocusOnEscape);window.addEventListener('beforeunload',beforeUnload);document.addEventListener('visibilitychange',flushWritingOnHide);refresh();});
onBeforeUnmount(()=>{window.removeEventListener('keydown',exitFocusOnEscape);disposed=true;writingController.dispose();document.removeEventListener('visibilitychange',flushWritingOnHide);clearTimeout(environmentPreviewTimer);for(const controller of controllers)controller.abort();window.removeEventListener('beforeunload',beforeUnload);});
</script>
<template>
<section class="issue-packages" :class="{'tp-focused':focusWriting}" aria-label="Issue Packages">
  <button v-if="issuePackageReturn" type="button" class="tp-link" @click="setActivePanelTab('my-work')"><Icon name="arrow-left"/>Back to {{issuePackageReturn.name}} · release issues</button>
  <header class="tp-hero"><div><span class="tp-eyebrow"><Icon name="boxes"/>ISSUE LIBRARY</span><h2>Issue Packages<span>.</span></h2><p>Test plans, sessions, and evidence.</p></div><div class="tp-hero-counts"><span><strong>{{packages.length}}</strong> packages</span><span><strong>{{activeSessionCount}}</strong> active sessions</span></div></header>
  <div v-if="error" class="tp-notice tp-error" role="alert"><Icon name="signal"/><span>{{error}}</span><button type="button" aria-label="Dismiss error" @click="error=''"><Icon name="close"/></button></div>
  <div v-if="notice" class="tp-notice" role="status"><Icon name="check"/><span>{{notice}}</span><button type="button" aria-label="Dismiss message" @click="notice=''"><Icon name="close"/></button></div>
  <form v-if="bulkExport" class="tp-notice tp-bulk-export" @submit.prevent="exportOrganization"><div><strong>Export {{bulkExport.bucketId?(packageLibrary.buckets.find(b=>b.id===bulkExport.bucketId)?.name||'Unfiled'):'the whole library'}}</strong><p>Ordered ZIP with portable packages, Markdown reports, and a library index. Only saved work is included. Unzip to import individual packages.</p><label class="tp-check"><input v-model="bulkExport.includeNotes" type="checkbox" :disabled="!!pending"/>Include private package notes</label><label class="tp-check"><input v-model="bulkExport.includeEvidence" type="checkbox" :disabled="!!pending"/>Include copied logs and databases · review sensitive content before sharing</label><div class="tp-actions"><button type="submit" class="tp-primary" :disabled="!!pending">{{pending==='bulk-export'?'Exporting…':'Export to Downloads'}}</button><button type="button" :disabled="!!pending" @click="bulkExport=null">Cancel</button></div></div></form><div class="tp-workspace" :class="{'tp-list-mode':!selectedId&&!newOpen&&!librarySharing}">
    <aside v-if="!selectedId&&!newOpen&&!librarySharing" class="tp-library" aria-label="Package library"><div class="tp-library-top"><div><span class="tp-eyebrow">YOUR LIBRARY</span><button type="button" class="tp-icon-button" title="Refresh saved packages" aria-label="Refresh saved packages" :disabled="!!pending" @click="refresh"><Icon name="refresh"/></button></div><button type="button" class="tp-primary tp-new" :disabled="!!pending" @click="openNew()"><Icon name="plus"/>New issue package</button><label class="tp-search"><Icon name="search"/><input v-model="query" type="search" aria-label="Search all test plans" placeholder="Search all plans and history… e.g. sql-cache" maxlength="200"/></label><select v-if="!query.trim()" v-model="statusFilter" aria-label="Filter packages by status"><option value="">Every status</option><option v-for="status in PACKAGE_STATUSES" :key="status.id" :value="status.id">{{status.label}}</option></select><button v-if="clusterFilter&&!query.trim()" type="button" class="tp-filter" @click="clusterFilter=''">{{clusterDisplayName(clusterFilter)}}<Icon name="close"/></button></div>
      <div class="tp-library-list"><p v-if="loading" class="tp-library-empty">Opening your library…</p><PlanSearch v-if="!loading&&query.trim()" :key="searchRevision" :query="query" :request="request" :disabled="!!pending" @open-plan="openSearchPlan" @open-history="openSearchHistory" @import-repo="importSearchRepo"/><p v-if="!loading&&!query.trim()&&packages.length&&!filtered.length" class="tp-library-empty">No packages match this filter.</p><PackageLibrary v-if="!loading&&!query.trim()" :library="packageLibrary" :packages="packages" :visible="filtered" :selected-id="newOpen?'':selectedId" :busy="!!pending" @select="choosePackage" @save="saveOrganization" @export="prepareBulkExport"/></div><div class="tp-library-tools"><button type="button" class="tp-link" :disabled="!!pending" @click="librarySharing='bundle';newOpen=false"><Icon name="upload"/>Import a package</button><button type="button" class="tp-link" :disabled="!!pending" @click="librarySharing='archive';newOpen=false"><Icon name="lock"/>Open private archive</button></div><footer><Icon name="lock"/><span>Personal library · saved on this computer</span></footer>
    </aside>
    <main v-if="selectedId||newOpen||librarySharing" class="tp-main"><button type="button" class="tp-link tp-back-list" :disabled="!!pending" @click="selectedId='';newOpen=false;librarySharing=''">← All issue packages</button>
      <div v-if="librarySharing" class="tp-content"><Sharing :key="librarySharing" :initial-mode="librarySharing" @imported="imported"/></div><form v-else-if="newOpen" class="tp-create" @submit.prevent="createPackage"><div class="tp-create-emblem"><Icon name="boxes"/></div><span class="tp-eyebrow">MAKE ROOM FOR AN INVESTIGATION</span><h3>What are you working on?</h3><p>Start with a question. Cases and notes can take shape before an environment or fix is ready.</p><label>Package name<input ref="newTitle" v-model="createDraft.title" maxlength="200" required placeholder="Project visibility after a role change" :disabled="!!pending"/></label><label>GitHub issue <span>optional</span><input v-model="createDraft.issueUrl" @input="createDraft.issueTitle=''" type="url" placeholder="https://github.com/rancher/rancher/issues/…" :disabled="!!pending"/></label><label>Fix pull request <span>optional</span><input v-model="createDraft.fixUrl" type="url" placeholder="https://github.com/rancher/rancher/pull/…" :disabled="!!pending"/></label><label>{{createDraft.issueTitle?'Issue context · editable':'What should this establish?'}}<textarea v-model="createDraft.summary" rows="5" placeholder="Describe the issue, the expected behavior, and what you want to learn." :disabled="!!pending"/></label><div class="tp-actions"><button type="submit" class="tp-primary" :disabled="!!pending||!createDraft.title.trim()"><Icon name="plus"/>{{pending==='create'?'Creating…':'Create package'}}</button><button type="button" :disabled="!!pending" @click="newOpen=false">Cancel</button></div><p class="tp-hint">No tests run and no GitHub content changes when you create a package.</p></form>
      <div v-else-if="current&&!writingLoaded[current.id]" class="tp-content tp-empty" role="status"><Icon name="clock"/><h4>Opening your writing workspace…</h4><p>Checking for unfinished cases and observations.</p><button v-if="writingState.status==='error'" type="button" @click="loadWriting(current.id,true)">Retry draft recovery</button></div>
      <template v-else-if="current&&draft">
        <header class="tp-package-heading"><div><span class="tp-eyebrow">{{current.issueUrl?'ISSUE INVESTIGATION':'PERSONAL ISSUE PACKAGE'}}<span class="tp-status" :data-status="current.status">{{packageStatus(current.status)}}</span></span><h3>{{current.title}}</h3><button v-if="current.issueUrl" type="button" class="tp-link tp-issue" @click="openURL(current.issueUrl)">{{current.issueTitle||current.issueUrl}}<Icon name="external"/></button><IssueReadiness v-if="current.issueUrl" :issue-url="current.issueUrl" compact/><p v-else class="tp-hint">Created {{packageDate(current.createdAt)}} · {{current.cases.length}} cases · {{sessions.length}} sessions</p><button v-if="current.fixUrl" type="button" class="tp-link tp-issue tp-fix" @click="openURL(current.fixUrl)"><Icon name="branch"/>Fix: {{current.fixTitle||current.fixUrl}}<Icon name="external"/></button></div><button type="button" class="tp-primary" :disabled="!!pending||!current.cases.length||dirty" :title="dirty?'Save the plan before starting a session':''" @click="prepareSession"><Icon name="play"/>Start session</button></header>
        <nav class="tp-view-nav" aria-label="Package sections"><button v-for="item in [{id:'overview',label:'Overview',icon:'compass'},{id:'plan',label:'Test plan',icon:'file'},{id:'sessions',label:'Sessions',icon:'clock'},{id:'share',label:'Report & share',icon:'upload'}]" :key="item.id" type="button" :aria-current="view===item.id?'page':undefined" :disabled="!!pending" @click="view=item.id"><Icon :name="item.icon"/>{{item.label}}<span v-if="item.id==='plan'">{{draft.cases.length}}</span><span v-if="item.id==='sessions'">{{sessions.length}}</span></button><span class="tp-save-state"><span :class="{dirty}"></span>{{writingLabel}}</span></nav>
        <div v-if="dirty&&(view!=='plan'||staleDrafts[current.id])" class="tp-draft-bar"><span>{{staleDrafts[current.id]?'The saved plan changed. Reload it or explicitly keep your draft before saving.':writingRecovered[current.id]?'Recovered your unfinished writing. Save plan when this is ready to become a checkpoint.':'Draft recovery is automatic. Save plan to use these changes in new sessions and reports.'}}<small class="tp-writing-status" role="status">{{writingLabel}}</small></span><div><button v-if="staleDrafts[current.id]" type="button" class="tp-link" :disabled="!!pending" @click="keepPlanDraft">Keep my draft</button><button type="button" class="tp-link" :disabled="!!pending" @click="ask('discard',{title:'Discard these plan changes?',message:'Returns this package’s draft to its last saved version.',button:'Discard changes'})">Discard</button><button type="button" class="tp-primary" :disabled="!!pending" @click="savePlan">{{pending==='save'?'Saving…':'Save plan'}}</button></div></div>
        <div v-if="writingState.status==='error'||writingState.status==='conflict'" class="tp-notice tp-error" role="alert"><Icon name="signal"/><div><strong>Writing recovery needs attention</strong><p>{{writingState.error}} Your writing is still open here.</p><button type="button" :disabled="!!pending" @click="reviewWriting">Review recovery options</button></div></div>
        <section v-if="writingConflict?.id===current.id" class="tp-writing-review"><h4>Choose the writing to keep</h4><p>Review both copies. This changes the recovery draft; it does not publish a plan or alter a preserved session.</p><div class="tp-writing-review-columns"><div><h5>This window</h5><pre tabindex="0">{{JSON.stringify(writingConflict.local,null,2)}}</pre></div><div><h5>Saved recovery draft</h5><pre tabindex="0">{{JSON.stringify(writingConflict.remote.draft,null,2)}}</pre></div></div><div class="tp-actions"><button type="button" :disabled="!!pending" @click="resolveWriting(true)">Keep this window’s writing</button><button type="button" :disabled="!!pending" @click="resolveWriting(false)">Recover saved writing</button><button type="button" class="tp-link" @click="writingConflict=null">Cancel</button></div></section>
        <details v-if="heldObservations[current.id]?.length" class="tp-writing-review"><summary>{{heldObservations[current.id].length}} recovered observations need review</summary><p>Their original session or saved observation changed. These copies stay separate so preserved results are not overwritten.</p><div v-for="item in heldObservations[current.id]" :key="item.sessionId+'/'+item.caseId"><strong>{{sessions.find(session=>session.id===item.sessionId)?.name||'Removed session'}} · {{sessions.find(session=>session.id===item.sessionId)?.cases.find(c=>c.id===item.caseId)?.title||'Removed case'}}</strong><p>{{item.reason}}</p><pre tabindex="0">{{item.notes}}</pre><template v-if="recoverableObservation(item)"><details><summary>Compare the saved observation</summary><pre tabindex="0">{{sessions.find(session=>session.id===item.sessionId)?.results.find(result=>result.caseId===item.caseId)?.notes||'No saved observation'}}</pre></details><button type="button" :disabled="!!pending" @click="useRecoveredObservation(item)">Use this recovered text</button></template></div><button type="button" class="tp-danger-link" :disabled="!!pending" @click="ask('discard-recovery',{title:'Discard recovered observations?',message:'Removes these separate recovery copies. Saved session results stay unchanged.',button:'Discard recovery copies'})">Discard recovery copies…</button></details>
        <div v-if="confirmation" class="tp-confirm-wrap"><Confirm :key="confirmation.action+confirmation.sourceId+confirmation.caseId+confirmation.sessionId" :title="confirmation.title" :message="confirmation.message" :busy="!!pending" :button-label="confirmation.button" @confirm="confirmAction" @cancel="confirmation=null"/></div>
        <div v-if="view==='overview'" class="tp-overview tp-content"><div class="tp-overview-main"><span class="tp-eyebrow">THE QUESTION & THE CONTEXT</span><label class="tp-name-label">Package name<input v-model="draft.title" maxlength="200" :disabled="!!pending"/></label><div class="tp-two-fields"><label>QA status<select v-model="draft.status" :disabled="!!pending"><option v-for="status in PACKAGE_STATUSES" :key="status.id" :value="status.id">{{status.label}}</option></select></label><label>GitHub issue<input v-model="draft.issueUrl" @input="draft.issueTitle=''" type="url" placeholder="https://github.com/…" :disabled="!!pending"/></label></div><div class="tp-two-fields"><label>Fix pull request <span>optional</span><input id="issuePackageFix" v-model="draft.fixUrl" @input="draft.fixTitle=''" type="url" placeholder="https://github.com/…/pull/…" :disabled="!!pending"/></label><label>Fix label <span>optional</span><input v-model="draft.fixTitle" maxlength="500" placeholder="What the change is meant to do" :disabled="!!pending"/></label></div><div class="tp-fix-tools"><button type="button" class="tp-link" :disabled="!!pending||!pullRequestReference(draft.fixUrl)" @click="lookupFix('overview')"><Icon name="search"/>{{pending==='fix-lookup'?'Looking up…':'Look up on GitHub'}}</button><span class="tp-hint">An explicit read of the pull request through your Test Lab GitHub connection. Nothing is saved until you save the plan.</span></div><p v-if="fixLookupError.overview" class="tp-notice tp-error" role="alert"><Icon name="signal"/><span>{{fixLookupError.overview}}</span><button v-if="fixLookupNeedsConnection(fixLookupError.overview)" type="button" class="tp-link" @click="connectGitHub">Manage GitHub connection</button></p><div v-if="fixLookup.overview" class="tp-fix-readout"><Icon name="branch"/><div><strong>{{fixLookup.overview.label}}</strong><p>{{fixLookupState(fixLookup.overview)}} · {{fixLookup.overview.headRef}} → {{fixLookup.overview.baseRef}} · head {{fixLookup.overview.headSha.slice(0,10)}}<span v-if="fixLookup.overview.mergeSha"> · merged as {{fixLookup.overview.mergeSha.slice(0,10)}}</span></p><p v-if="fixLookup.overview.issues.length" class="tp-fix-issues">Closes <button v-for="issue in fixLookup.overview.issues" :key="issue" type="button" class="tp-link" :disabled="!!pending||draft.issueUrl===issue" @click="useLookupIssue(issue)">{{issue.split('/').slice(-3).join('/')}}{{draft.issueUrl===issue?' · linked':''}}</button></p><div class="tp-fix-readout-actions"><button v-if="draft.fixTitle!==fixLookup.overview.label" type="button" class="tp-link" :disabled="!!pending" @click="draft.fixTitle=fixLookup.overview.label">Use as fix label</button><small>Fetched {{packageDate(fixLookup.overview.fetchedAt,true)}}. Pull request state can change later; only the label and links you save are kept.</small></div></div></div><label>Investigation brief<textarea v-model="draft.summary" rows="6" placeholder="What’s happening? What should happen? What needs to be verified?" :disabled="!!pending"/></label><div class="tp-notes-heading"><label for="issuePackageNotes">Working notes</label><span><Icon name="lock"/>Private by default</span></div><textarea id="issuePackageNotes" v-model="draft.notes" rows="7" placeholder="Developer conversations, questions, observations, links, and the next thing to try…" :disabled="!!pending"/><p class="tp-hint">Notes stay out of reports and exports unless you explicitly include them. Keep passwords and tokens out of the package.</p><button type="button" class="tp-primary" :disabled="!!pending||!dirty" @click="savePlan"><Icon name="check"/>Save plan</button></div><aside class="tp-overview-aside"><div v-if="journey" class="tp-journey" aria-label="Investigation progress"><span class="tp-eyebrow">WHERE THIS STANDS</span><ol><li v-for="stage in journey.stages" :key="stage.id" :data-state="stage.state"><span class="tp-journey-dot" aria-hidden="true"></span><span><strong>{{stage.label}}<em>{{JOURNEY_STATE_LABELS[stage.state]}}</em></strong><small>{{stage.detail}}</small></span></li></ol><p>{{journey.next}}</p><button type="button" class="tp-link" :disabled="!!pending" @click="followJourney">{{journeyLabel}}<Icon name="arrow"/></button><small class="tp-journey-note">Derived from saved sessions. Package status and case outcomes stay yours to set.</small></div><div class="tp-session-glance"><h4>Latest sessions</h4><p v-if="!sessions.length" class="tp-hint">No recorded attempts yet.</p><button v-for="item in sessions.slice(0,4)" :key="item.id" type="button" :disabled="!!pending" @click="chooseSession(item.id);view='sessions'"><span class="tp-session-dot" :data-state="item.status"></span><span><strong>{{item.name}}</strong><small>{{item.status==='active'?'In progress':formatFinding(item.finding)}} · {{packageDate(item.startedAt)}}</small></span><Icon name="arrow"/></button></div><div class="tp-delete-package"><button type="button" class="tp-danger-link" :disabled="!!pending" @click="ask('delete',{title:'Delete this local issue package?',message:'Deletes this package, its sessions, and package-owned evidence from this computer. Lab source records and any GitHub backup stay in place.',button:'Delete local package'})"><Icon name="trash"/>Delete package…</button></div></aside></div>
        <section v-else-if="view==='plan'" class="tp-writing-plan" aria-label="Test plan editor">
          <header class="tp-writing-toolbar">
            <div><span class="tp-eyebrow">TEST PLAN</span><span class="tp-writing-caption">{{draft.cases.length === 1 ? '1 case' : draft.cases.length + ' cases'}}</span></div>
            <div class="tp-writing-tools">
              <span class="tp-writing-save" role="status">{{writingLabel}}</span>
              <button v-if="blankCase&&draft.cases.length" type="button" class="tp-link" @click="cancelBlankCase">Cancel new case</button>
              <button v-else-if="draft.cases.length" type="button" class="tp-link" :disabled="!canWriteCase||draft.cases.length>=250" @click="startCase"><Icon name="plus"/>Add case</button>
              <button ref="batchTitlesButton" type="button" class="tp-link" :disabled="!canWriteCase||draft.cases.length>=250" @click="openComposer">{{titleLines.trim()?'Resume title list':'Paste case titles'}}</button>
              <button type="button" class="tp-link" :aria-pressed="focusWriting" @click="focusWriting=!focusWriting">{{focusWriting?'Exit focus':'Focus'}}</button>
              <button type="button" class="tp-primary" :disabled="!dirty||!canWriteCase" aria-keyshortcuts="Control+Enter Meta+Enter" title="Save plan (Ctrl or ⌘ + Enter in a case)" @click="savePlan">Save plan</button>
            </div>
          </header>
          <div v-if="removedCase?.packageId===current.id" class="tp-plan-undo" role="status"><span>Removed “{{removedCase.item.title}}” from the plan.</span><button type="button" class="tp-link" :disabled="!!pending||draft.cases.length>=250" @click="undoRemoveCase">Undo</button><button type="button" class="tp-icon-button" aria-label="Dismiss removed case message" @click="removedCase=null"><Icon name="close"/></button></div>
          <div class="tp-plan" :class="{'tp-plan-empty':!showCaseList}">
            <aside v-if="showCaseList" class="tp-case-nav" aria-label="Test cases">
              <header><span class="tp-eyebrow">YOUR CASES</span><span class="tp-case-count">{{draft.cases.length}}</span></header>
              <button v-for="(item,index) in draft.cases" :key="item.id" type="button" class="tp-case-item" :class="{selected:!blankCase&&!composerOpen&&selectedCaseId===item.id}" :aria-current="!blankCase&&!composerOpen&&selectedCaseId===item.id?'true':undefined" :disabled="!!pending" @click="selectedCaseId=item.id;blankCase=null;composerOpen=false"><span>{{String(index+1).padStart(2,'0')}}</span><span><strong>{{item.title||'Untitled case'}}</strong><small>{{item.steps.length?`${item.steps.length} steps`:'Ready when you are'}}</small></span></button>
            </aside>
            <div class="tp-case-canvas">
              <TitleComposer v-if="composingTitles" :key="current.id" v-model="composerLines" :reviewing-suggestions="!!suggestedTitles" :existing-count="draft.cases.length" :package-title="current.title" :save-status="writingLabel" :save-error="error||writingState.error" :disabled="!!pending||!writingLoaded[current.id]" @create="createCases" @cancel="closeComposer"/>
              <div v-if="!composingTitles&&editingCase" @keydown="saveCaseShortcut">
                <CaseEditor ref="planCaseEditor" :key="editingCase.id" :model-value="editingCase" :number="blankCase?draft.cases.length+1:draft.cases.findIndex(item=>item.id===editingCase.id)+1" :disabled="!canWriteCase" :removable="!blankCase" plan-writing @update:model-value="editPlanCase" @remove="removeCase(editingCase.id)"/>
              </div>
              <p v-else-if="!composingTitles&&!writingLoaded[current.id]" class="tp-writing-save" role="status">Opening your writing draft…</p>
            </div>
          </div>
          <PlanEnvironment v-model="planClusterId" :request="request" :disabled="!!pending||!writingLoaded[current.id]" :sessions="sessions" v-model:session-id="copySessionId"/>
          <PlanStorage :package-id="current.id" :revision="current.revision" :writing-key="JSON.stringify(draft)+titleLines+planClusterId" :request="planStorageRequest" :before-sync="preparePlanFiles" :disabled="!!pending||!writingLoaded[current.id]" @imported="importedPlan" @changed="planFilesChanged"/>
          <button v-if="draft.cases.length" type="button" class="tp-link tp-copy-plan" :disabled="!canWriteCase||!!titleLines.trim()" @click="copyPlanMarkdown"><Icon name="copy"/>{{pending==='copy-plan'?'Copying…':'Copy Markdown for GitHub'}}</button>
          <details v-if="copiedPlan" class="tp-markdown-copy" :open="!!error"><summary>Markdown ready for GitHub</summary><textarea :value="copiedPlan" readonly rows="20" aria-label="Test plan Markdown" @focus="$event.target.select()"/></details>
        </section>
        <div v-else-if="view==='sessions'" class="tp-sessions tp-content">
          <form v-if="startOpen" id="package-session-start" class="tp-start" @submit.prevent="startSession"><div class="tp-section-heading"><div><span class="tp-eyebrow">{{startBaseline?'BASELINE → CANDIDATE':'A NEW CHECKPOINT'}}</span><h4>{{startBaseline?'Test the fix. Keep the comparison.':'Record an attempt.'}}</h4><p>{{startBaseline?'Repeat the baseline’s exact cases against your candidate. Results and step markers start fresh.':'Your saved plan becomes a preserved copy in this session.'}}</p></div><button type="button" class="tp-icon-button" aria-label="Cancel new session" :disabled="!!pending" @click="startOpen=false"><Icon name="close"/></button></div><div v-if="startBaseline" class="tp-baseline-brief"><Icon name="lock"/><div><span class="tp-eyebrow">PRESERVED BASELINE</span><strong>{{startBaseline.name}}</strong><p>{{startBaseline.environment?.rancherVersion||'Rancher version not recorded'}} · {{startBaseline.cases.length}} frozen cases · {{formatFinding(startBaseline.finding)}}</p><small>The comparison keeps a copy of this baseline. Later plan edits or deletion of the original session won’t change it.</small></div></div><div class="tp-two-fields"><label>Session name<input v-model="startDraft.name" maxlength="200" required :disabled="!!pending"/></label><label>Purpose<select v-model="startDraft.purpose" :disabled="!!pending||!!startBaseline"><option value="reproduction">Reproduce the original issue</option><option value="validation">Validate the fix</option><option value="exploration">Explore behavior</option></select></label></div><template v-if="startDraft.purpose==='validation'||startBaseline"><div class="tp-two-fields"><label>Fix under test <span>optional</span><input v-model="startDraft.fixUrl" type="url" placeholder="https://github.com/…/pull/…" :disabled="!!pending" @input="startDraft.fixTitle='';startDraft.fixCommit='';fixLookup.start=null;fixLookupError.start=''"/></label><label>Commit under test <span>optional</span><input v-model="startDraft.fixCommit" maxlength="40" pattern="[0-9a-fA-F]{7,40}" placeholder="Head commit SHA, filled by the lookup" :disabled="!!pending||!startDraft.fixUrl.trim()"/></label></div><div class="tp-fix-tools"><button type="button" class="tp-link" :disabled="!!pending||!pullRequestReference(startDraft.fixUrl)" @click="lookupFix('start')"><Icon name="search"/>{{pending==='fix-lookup'?'Looking up…':'Look up the current head commit'}}</button><span class="tp-hint">Recorded with this session as the fix it tested. Changing the package’s fix link later does not rewrite it.</span></div><p v-if="fixLookupError.start" class="tp-notice tp-error" role="alert"><Icon name="signal"/><span>{{fixLookupError.start}}</span><button v-if="fixLookupNeedsConnection(fixLookupError.start)" type="button" class="tp-link" @click="connectGitHub">Manage GitHub connection</button></p><div v-if="fixLookup.start" class="tp-fix-readout"><Icon name="branch"/><div><strong>{{fixLookup.start.label}}</strong><p>{{fixLookupState(fixLookup.start)}} · {{fixLookup.start.headRef}} → {{fixLookup.start.baseRef}} · head {{fixLookup.start.headSha.slice(0,10)}}<span v-if="fixLookup.start.mergeSha"> · merged as {{fixLookup.start.mergeSha.slice(0,10)}}</span></p><div class="tp-fix-readout-actions"><button v-if="fixLookup.start.mergeSha&&startDraft.fixCommit!==fixLookup.start.mergeSha" type="button" class="tp-link" :disabled="!!pending" @click="startDraft.fixCommit=fixLookup.start.mergeSha">Use the merge commit instead</button><button v-if="startDraft.fixCommit!==fixLookup.start.headSha" type="button" class="tp-link" :disabled="!!pending" @click="startDraft.fixCommit=fixLookup.start.headSha">Use the head commit</button><small>Fetched {{packageDate(fixLookup.start.fetchedAt,true)}}. Confirm the candidate build actually contains this commit; Runway does not verify that.</small></div></div></div></template><label>{{startBaseline?'Candidate environment':'Environment'}}<select v-model="startDraft.clusterId" :disabled="!!pending"><option value="">Describe an environment manually</option><option v-for="cluster in clusterWorkspaces" :key="cluster.id" :value="cluster.id">{{clusterDisplayName(cluster.id)}} · {{cluster.version||'version not recorded'}}{{cluster.archived?' · retained history':''}}</option></select></label><div v-if="startDraft.clusterId" class="tp-environment-preview"><p v-if="environmentLoading&&!environmentPreview" class="tp-info" role="status"><Icon name="clock"/>Loading the recorded environment…</p><p v-if="environmentError" class="tp-notice tp-error" role="alert">{{environmentError}}<button type="button" class="tp-link" :disabled="!!pending" @click="previewEnvironment()">Retry</button></p><Environment v-if="environmentPreview" :environment="environmentPreview" :name="clusterDisplayName(startDraft.clusterId)" preview :busy="environmentLoading||!!pending" @refresh="previewEnvironment(true)"/></div><div v-else><label>Rancher URL <span>optional</span><input v-model="startDraft.url" type="url" placeholder="https://rancher.example.com" :disabled="!!pending"/></label><div class="tp-two-fields"><label>Rancher version<input v-model="startDraft.rancherVersion" placeholder="e.g. v2.15.2" :disabled="!!pending"/></label><label>Kubernetes version<input v-model="startDraft.kubernetesVersion" placeholder="Exact version, if known" :disabled="!!pending"/></label></div></div><details class="tp-details"><summary>Additional environment details</summary><label v-if="startDraft.clusterId">Kubernetes version <span>manually recorded, optional</span><input v-model="startDraft.kubernetesVersion" placeholder="Exact version, if known" :disabled="!!pending"/></label><label>Images & digests <span>one per line</span><textarea v-model="startDraft.images" rows="3" placeholder="rancher/rancher@sha256:…" :disabled="!!pending"/></label><label>Configuration & prerequisites<textarea v-model="startDraft.configuration" rows="3" placeholder="Topology, relevant flags, account roles, fixtures. No credentials." :disabled="!!pending"/></label></details><div class="tp-info"><Icon name="clock"/><p>Steps create manual time markers. No tests run or logs stream automatically. Attach lab evidence or take a Rancher / webhook log snapshot as you work.</p></div><div class="tp-actions"><button type="submit" class="tp-primary" :disabled="!!pending||environmentLoading||!startDraft.name.trim()"><Icon name="play"/>{{pending==='start'?'Starting…':'Start recording steps'}}</button><button type="button" :disabled="!!pending" @click="startOpen=false">Cancel</button></div></form>
          <template v-else><div v-if="sessions.length" class="tp-session-selector"><label>Session<select :value="selectedSessionId" :disabled="!!pending" @change="chooseSession($event.target.value)"><option v-for="item in sessions" :key="item.id" :value="item.id">{{item.name}} · {{item.status==='active'?'In progress':formatFinding(item.finding)}}</option></select></label><button type="button" :disabled="!!pending||dirty||!current.cases.length" @click="prepareSession"><Icon name="plus"/>New session</button></div><div v-if="!session" class="tp-empty"><Icon name="clock"/><h4>Keep each attempt intact.</h4><p>Reproduce the issue in one session. Validate the candidate in another. Each keeps the plan and environment it started with.</p><button type="button" class="tp-primary" :disabled="!!pending||dirty||!current.cases.length" @click="prepareSession"><Icon name="play"/>Start the first session</button><small v-if="!current.cases.length">Add and save a case in the Test plan first.</small></div>
          <div v-else-if="searchBaselineMatch&&session.baseline?.sessionId===searchBaselineMatch.sourceId"><button type="button" class="tp-link" @click="searchBaselineMatch=null">← Back to validation session</button><BaselineView :baseline="session.baseline" :case-id="searchBaselineMatch.caseId" :owner-name="session.name"/></div>
          <template v-else><div class="tp-session-header"><div><span class="tp-eyebrow">{{nicePurpose(session.purpose)}}<span class="tp-status" :data-status="session.status">{{session.status==='active'?'In progress':'Preserved'}}</span></span><h4>{{session.name}}</h4><p>{{packageDate(session.startedAt,true)}}<span v-if="session.status==='completed'&&packageDate(session.finishedAt)!=='Not recorded'"> → {{packageDate(session.finishedAt,true)}}</span></p><button v-if="session.fixUrl" type="button" class="tp-link tp-issue tp-fix" @click="openURL(session.fixUrl)"><Icon name="branch"/>Fix under test: {{session.fixTitle||session.fixUrl}}<span v-if="session.fixCommit"> · commit {{session.fixCommit.slice(0,10)}}</span><Icon name="external"/></button></div><button v-if="session.status==='active'" type="button" class="tp-primary" :disabled="!!pending" @click="prepareFinish"><Icon name="check"/>Finish session</button><div v-else class="tp-preserved-actions"><div class="tp-finding" :data-finding="session.finding"><Icon :name="session.finding==='validated'?'check':'bookmark'"/>{{formatFinding(session.finding)}}</div><button type="button" class="tp-primary" :disabled="!!pending||!session.cases.length" @click="prepareValidation(session)"><Icon name="layers"/>Validate against this baseline</button></div></div>
            <Environment :environment="session.environment" :name="displayEnvironment(session.environment)" @open-cluster="openClusterWorkspace"/>
            <div v-if="finishOpen" class="tp-finish"><h4>Preserve this checkpoint</h4><p>Finishing locks this session’s cases, results, and evidence. Unrun cases remain unrun. You can start another session at any time.</p><div class="tp-two-fields"><label>Finding<select v-model="finishDraft.finding" :disabled="!!pending"><option v-for="finding in findingOptions" :key="finding.id" :value="finding.id">{{finding.label}}</option></select></label><div class="tp-finish-progress"><strong>{{progress.complete}} / {{progress.total}}</strong><span>cases have an outcome</span></div></div><label>Conclusion<textarea v-model="finishDraft.conclusion" rows="4" placeholder="What did this establish? What remains uncertain or untested?" :disabled="!!pending"/></label><div class="tp-actions"><button type="button" class="tp-primary" :disabled="!!pending" @click="finishSession">{{pending==='finish'?'Preserving…':'Finish & preserve'}}</button><button type="button" :disabled="!!pending" @click="finishOpen=false">Keep working</button></div></div>
            <div v-if="session.conclusion" class="tp-conclusion"><span class="tp-eyebrow">THE FINDING</span><p>{{session.conclusion}}</p></div>
            <div class="tp-result-stats"><span><strong>{{progress.passed}}</strong> passed</span><span><strong>{{progress.failed}}</strong> failed</span><span><strong>{{progress.blocked}}</strong> blocked</span><span><strong>{{progress.total-progress.complete}}</strong> not run</span><span class="tp-stats-note">Checking steps does not mark a case passed.</span></div>
            <Execution id="package-execution" tabindex="-1" :session="session" :case-id="sessionCaseId" :observation="observation" :observation-blocked="observationBlocked" :case-draft="sessionCaseDraft" :can-edit-case="canEditSessionCase" :busy="!!pending" @update-case-draft="updateSessionCaseDraft" @save-case-details="saveSessionCaseDetails" :load-case-report="loadCaseReport" @select-case="selectExecutionCase" @update:observation="observation=$event" @mark-step="markStep($event.step,$event.done)" @outcome="outcome" @save-observation="saveObservation" @logs="prepareLogCapture($event.caseId,$event.stepId)" @attach-evidence="evidenceForCase" @run-automation="runCaseAutomation"/>
            <Comparison v-if="session.baseline" :session="session" :busy="!!pending" @select-case="selectExecutionCase"/>
            <section class="tp-evidence"><header><div><span class="tp-eyebrow">THE EVIDENCE</span><h4>Keep the finding connected.</h4><p>Keep a point-in-time record of what happened. Copied evidence stays with this package.</p></div><div v-if="session.status==='active'" class="tp-evidence-actions"><button v-if="session.environment?.clusterId" type="button" :disabled="!!pending" @click="prepareLogCapture()"><Icon name="terminal"/>Get log snapshot</button><button type="button" :disabled="!!pending" @click="prepareEvidence"><Icon name="plus"/>Attach evidence</button></div></header>
              <LogCapture v-if="logCaptureOpen" id="package-log-capture" :key="`${current.id}/${session.id}/${logCaseId}/${logStepId}`" :pkg="current" :session="session" :request="request" :busy="!!pending" :case-id="logCaseId" :step-id="logStepId" @capture="captureLogs" @close="logCaptureOpen=false"/>
              <form v-if="evidenceOpen" id="package-evidence-form" class="tp-evidence-form" @submit.prevent="attachEvidence"><div class="tp-two-fields"><label>Evidence type<select v-model="evidenceDraft.kind" :disabled="!!pending"><option value="test-run">Test Lab result</option><option value="cache-snapshot">Cache Lab snapshot</option><option value="note">Written observation</option></select></label><label>Attach to<select v-model="evidenceDraft.caseId" :disabled="!!pending"><option value="">Entire session</option><option v-for="item in session.cases" :key="item.id" :value="item.id">{{item.title}}</option></select></label></div><label v-if="evidenceDraft.caseId">Step <span>optional</span><select v-model="evidenceDraft.stepId" :disabled="!!pending"><option value="">Entire case</option><option v-for="(step,index) in session.cases.find(item=>item.id===evidenceDraft.caseId)?.steps||[]" :key="step.id" :value="step.id">Step {{index+1}} · {{step.instruction.slice(0,100)}}</option></select></label><template v-if="evidenceDraft.kind!=='note'"><button type="button" class="tp-link" :disabled="!!pending" @click="refreshEvidence"><Icon name="refresh"/>Refresh saved lab evidence</button><label>Saved lab evidence<select v-model="sourceKey" :disabled="!!pending" required><option value="">Choose a saved record…</option><option v-for="source in evidenceSources" :key="source.key" :value="source.key">{{source.name}} · {{source.hint}}</option></select></label><p v-if="!evidenceSources.length" class="tp-hint">No eligible saved {{evidenceDraft.kind==='test-run'?'results':'snapshots'}}{{session.environment?.clusterId?' for this cluster':''}}. Finish a lab run or capture a snapshot, then refresh the saved evidence list.</p><label v-if="evidenceDraft.kind==='cache-snapshot'" class="tp-check"><input v-model="evidenceDraft.includeDatabase" type="checkbox" :disabled="!!pending"/><span>Copy the SQLite database into this package <small>Optional, up to 32 MiB. Otherwise, only snapshot metadata is preserved.</small></span></label></template><label v-else>Evidence name<input v-model="evidenceDraft.name" :disabled="!!pending" required maxlength="500" placeholder="Observed project visibility"/></label><label>What does this evidence show?<textarea v-model="evidenceDraft.description" :disabled="!!pending" rows="3" placeholder="Explain why this result or snapshot matters to the investigation."/></label><div class="tp-actions"><button type="submit" class="tp-primary" :disabled="!!pending||(evidenceDraft.kind!=='note'&&!sourceKey)||(evidenceDraft.kind==='note'&&(!evidenceDraft.name.trim()||!evidenceDraft.description.trim()))">{{pending==='evidence'?'Attaching…':'Attach to session'}}</button><button type="button" :disabled="!!pending" @click="evidenceOpen=false">Cancel</button></div></form>
              <p v-if="!sessionEvidence.length&&!evidenceOpen&&!logCaptureOpen" class="tp-evidence-empty">No evidence attached yet. Step timestamps are markers, not a recording of cluster activity.</p><div v-for="item in sessionEvidence" :key="item.id" class="tp-evidence-row"><Icon :name="item.kind==='cache-snapshot'?'database':item.kind==='test-run'?'flask':item.kind==='pod-logs'?'terminal':'file'"/><div><strong>{{item.name||'Written observation'}}</strong><p>{{item.description}}</p><p v-if="item.kind==='test-run'" class="tp-log-provenance"><span>Test Lab · {{item.metadata?.status||'Status not recorded'}} · {{item.metadata?.results?.length||0}} test events</span><span>rancher/tests@{{item.metadata?.sha||'Source not recorded'}}</span></p><p v-if="item.kind==='pod-logs'" class="tp-log-provenance"><span>{{item.metadata?.component==='webhook'?'Webhook':'Rancher'}} · {{item.metadata?.pod}} / {{item.metadata?.container}}</span><span>Captured {{packageDate(item.capturedAt,true)}}{{item.metadata?.previous?' · previous container':''}}{{item.metadata?.truncated?' · size limit reached':''}}</span></p><small>{{packageDate(item.attachedAt,true)}} · {{item.artifact&&!item.artifact.omitted?`${packageBytes(item.artifact.bytes)} copied`:item.artifact?.omitted?'File omitted from imported bundle':'Metadata / observation'}}<span v-if="item.caseId"> · {{session.cases.find(c=>c.id===item.caseId)?.title||'Case reference'}}<template v-if="item.stepId"> · Step {{(session.cases.find(c=>c.id===item.caseId)?.steps.findIndex(step=>step.id===item.stepId)??-1)+1}}</template></span></small><details v-if="item.metadata" class="tp-evidence-metadata"><summary>Preserved metadata</summary><pre tabindex="0">{{JSON.stringify(item.metadata,null,2)}}</pre></details><button v-if="item.artifact&&!item.artifact.omitted&&item.artifact.mediaType?.startsWith('text/')" type="button" class="tp-link" :disabled="!!pending" @click="readEvidence(item)">Read copied log</button><div v-if="evidencePreview?.id===item.id" class="tp-copied-log"><header><strong>{{evidencePreview.name}}</strong><button type="button" class="tp-icon-button" aria-label="Close copied log" @click="evidencePreview=null"><Icon name="close"/></button></header><p v-if="evidencePreview.truncated" class="tp-hint">Showing the first 400,000 characters. Include this copied log in a portable bundle to keep the complete file.</p><pre tabindex="0">{{evidencePreview.text}}</pre></div></div><button v-if="item.kind==='test-run'" type="button" class="tp-icon-button" title="Open source Test Lab result" aria-label="Open source Test Lab result" @click="openClusterTestRun(item.sourceId)"><Icon name="external"/></button><button v-if="item.kind==='cache-snapshot'" type="button" class="tp-icon-button" title="Open source Cache Lab snapshot" aria-label="Open source Cache Lab snapshot" @click="openClusterCache(item.workspaceId,item.sourceId)"><Icon name="external"/></button><button v-if="session.status==='active'" type="button" class="tp-icon-button" title="Remove attached evidence" aria-label="Remove attached evidence" :disabled="!!pending" @click="ask('remove-evidence',{sessionId:session.id,sourceId:item.id,title:'Remove this attached evidence?',message:'Removes this evidence and its copied attachment from the package. The original lab record stays in place.',button:'Remove evidence'})"><Icon name="trash"/></button></div>
            </section>
            <details v-if="sessions.length>1" class="tp-comparison"><summary><Icon name="layers"/>Compare recorded checkpoints</summary><div class="tp-comparison-table"><table><thead><tr><th>Session</th><th>Rancher / Kubernetes</th><th>Cases</th><th>Finding</th></tr></thead><tbody><tr v-for="item in sessions" :key="item.id"><td><button type="button" class="tp-link" :disabled="!!pending" @click="chooseSession(item.id)">{{item.name}}</button><small>{{nicePurpose(item.purpose)}} · {{packageDate(item.startedAt)}}</small></td><td>{{item.environment?.rancherVersion||'Unknown'}}<small>{{item.environment?.kubernetesVersion||'Unknown'}}</small></td><td>{{sessionProgress(item.results).passed}} passed · {{sessionProgress(item.results).failed}} failed<small>{{sessionProgress(item.results).complete}} / {{item.cases.length}} have outcomes</small></td><td>{{item.status==='active'?'In progress':formatFinding(item.finding)}}</td></tr></tbody></table></div><p class="tp-hint">Each session preserves its own plan. Different cases or environment details can limit a comparison.</p></details>
            <div class="tp-session-footer"><span><Icon :name="session.status==='completed'?'lock':'clock'"/>{{session.status==='completed'?'Preserved session. Start another attempt to record new findings.':'Saved as you record steps and outcomes.'}}</span><button type="button" class="tp-danger-link" :disabled="!!pending" @click="ask('delete-session',{sessionId:session.id,title:'Delete this recorded session?',message:'Deletes this session and its package-owned evidence. The package plan and original lab records remain available.',button:'Delete session'})">Delete session…</button></div>
          </template></template>
        </div>
        <div v-else-if="view==='share'" class="tp-content"><p v-if="dirty" class="tp-info"><Icon name="signal"/>Reports and exports use the saved plan. Save your changes to include them.</p><Sharing :key="current.id" :pkg="current" @imported="imported"/></div>
      </template>
      <div v-else class="tp-welcome"><div class="tp-welcome-art"><span></span><Icon name="boxes"/><span></span></div><span class="tp-eyebrow">A HOME FOR THE WHOLE INVESTIGATION</span><h3>Good testing leaves a trail.</h3><p>Write the plan before the fix. Preserve what you reproduced. Show exactly what you validated.</p><button type="button" class="tp-primary" :disabled="!!pending" @click="openNew()"><Icon name="plus"/>Create your first package</button><div class="tp-welcome-flow"><div><span>01</span><Icon name="file"/><h4>Shape the plan</h4><p>Manual cases, expected behavior, and working notes.</p></div><div><span>02</span><Icon name="clock"/><h4>Preserve the attempt</h4><p>Environment details, step markers, and lab evidence.</p></div><div><span>03</span><Icon name="upload"/><h4>Share the finding</h4><p>A readable report and a portable package to repeat.</p></div></div></div>
    </main>
  </div>
</section>
</template>
<style scoped>
.issue-packages{color:var(--runway-ink);font-size:13px;line-height:1.6;min-width:0}.issue-packages *{box-sizing:border-box}.issue-packages svg{width:17px;height:17px;flex-shrink:0}.issue-packages button{display:inline-flex;gap:8px;align-items:center;justify-content:center;min-height:36px;padding:8px 13px;border:1px solid var(--runway-border);border-radius:8px;background:var(--runway-raised);color:var(--runway-ink);font:inherit;font-size:12px;font-weight:550;cursor:pointer;text-align:left}.issue-packages button:hover:not(:disabled){border-color:var(--runway-accent)}.issue-packages button:disabled{opacity:.45;cursor:not-allowed}.issue-packages :focus-visible{outline:2px solid var(--runway-accent);outline-offset:3px}.issue-packages .tp-primary{background:var(--runway-accent);color:var(--runway-soft);border-color:var(--runway-accent);font-weight:650}.issue-packages .tp-link{border:0;background:none;padding:4px;color:var(--runway-accent);min-height:30px}.issue-packages .tp-icon-button{width:32px;height:32px;min-height:32px;padding:5px;border:0;background:none;color:var(--runway-muted)}.issue-packages .tp-danger-link{background:none;border:0;padding:5px;color:var(--runway-error);font-size:11px}.issue-packages input:not([type=checkbox]),.issue-packages select,.issue-packages textarea{border:1px solid var(--runway-control);background:var(--runway-input);color:var(--runway-ink);border-radius:8px;padding:11px 12px;font:inherit;font-size:12px;font-weight:400;width:100%;min-width:0;line-height:1.6}.issue-packages textarea{resize:vertical}.issue-packages ::placeholder{color:var(--runway-muted);opacity:.85}.issue-packages input[type=checkbox]{width:17px;height:17px;accent-color:var(--runway-accent);flex-shrink:0}.issue-packages label{font-size:12px;font-weight:600;display:grid;gap:7px;margin-bottom:18px}.issue-packages label>span:not(.tp-search-icon){color:var(--runway-muted);font-weight:400}.issue-packages h2,.issue-packages h3,.issue-packages h4,.issue-packages p{margin:0}.tp-hero{display:flex;justify-content:space-between;align-items:center;gap:30px;padding:28px 32px;margin-bottom:20px;border:1px solid var(--runway-border);border-radius:20px;background:radial-gradient(ellipse at right top,color-mix(in srgb,var(--runway-accent) 8%,transparent),transparent 62%),var(--runway-card)}.tp-eyebrow{font-size:9px;font-weight:700;letter-spacing:.16em;color:var(--runway-muted);display:flex;align-items:center;gap:9px;line-height:1.6}.tp-hero h2{font-size:38px;letter-spacing:-.045em;font-weight:650;line-height:1.2;margin:12px 0 9px}.tp-hero h2>span{color:var(--runway-gold)}.tp-hero p{color:var(--runway-muted);font-size:13px}.tp-hero-counts{display:flex;gap:30px;flex-shrink:0}.tp-hero-counts>span{display:grid;color:var(--runway-muted);font-size:11px;gap:3px}.tp-hero-counts strong{font-size:28px;font-weight:550;letter-spacing:-.04em;color:var(--runway-ink)}.tp-notice{display:flex;align-items:flex-start;gap:10px;border:1px solid var(--runway-border);background:var(--runway-accent-soft);border-radius:10px;padding:12px 16px;margin-bottom:14px;color:var(--runway-accent);font-size:12px;overflow-wrap:anywhere}.tp-notice>svg{margin-top:3px}.tp-notice>span{flex:1}.tp-notice>button{border:0;background:none;color:inherit;padding:0;min-height:24px}.tp-error{color:var(--runway-error)}.tp-workspace{display:grid;grid-template-columns:260px minmax(0,1fr);border:1px solid var(--runway-border);border-radius:18px;overflow:hidden;background:var(--runway-card);min-height:780px;box-shadow:var(--runway-shadow)}.tp-library{background:var(--runway-soft);border-right:1px solid var(--runway-border);display:flex;flex-direction:column;min-width:0}.tp-library-top{padding:20px 16px;border-bottom:1px solid var(--runway-border)}.tp-library-top>div{display:flex;align-items:center;justify-content:space-between;margin-bottom:12px}.tp-new{width:100%;margin-bottom:18px}.issue-packages .tp-search{display:flex;align-items:center;gap:8px;border:1px solid var(--runway-border);border-radius:8px;padding:0 10px;margin-bottom:10px;background:var(--runway-input);color:var(--runway-muted)}.issue-packages .tp-search input{border:0;padding:10px 0;background:none;font-size:11px}.issue-packages .tp-search input:focus-visible{outline-offset:2px}.tp-library-top select{padding:8px 10px;font-size:11px;border-color:var(--runway-border)}.issue-packages .tp-filter{font-size:10px;margin-top:10px;max-width:100%;color:var(--runway-accent);overflow-wrap:anywhere}.tp-filter svg{width:12px;height:12px}.tp-library-list{padding:10px 8px;max-height:660px;overflow:auto;overscroll-behavior:contain;scrollbar-gutter:stable;flex:1}.tp-library-empty{padding:25px 14px;color:var(--runway-muted);font-size:12px}.issue-packages .tp-package-row{width:100%;border:1px solid transparent;background:none;padding:12px 10px;align-items:flex-start;justify-content:flex-start;gap:10px;margin:3px 0;position:relative;min-width:0}.tp-package-row.selected{background:var(--runway-raised);border-color:var(--runway-border);box-shadow:inset 3px 0 var(--runway-accent)}.tp-package-icon{padding-top:3px;color:var(--runway-muted)}.tp-package-row.selected .tp-package-icon{color:var(--runway-accent)}.tp-package-row>span:nth-child(2){min-width:0;flex:1}.tp-package-row strong{font-size:12px;font-weight:650;display:block;overflow-wrap:anywhere;line-height:1.6}.tp-package-row small{font-size:10px;display:block;color:var(--runway-muted);margin-top:4px;font-weight:400;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.tp-package-meta{display:flex;justify-content:space-between;gap:8px;font-size:9px;color:var(--runway-muted);margin-top:11px;font-weight:400}.tp-package-row i{width:6px;height:6px;background:var(--runway-gold);border-radius:50%;position:absolute;right:8px;top:9px}.tp-library-tools{display:grid;gap:3px;padding:10px 16px;border-top:1px solid var(--runway-border)}.tp-library-tools>.tp-link{justify-content:flex-start;font-size:10px}.tp-library footer{border-top:1px solid var(--runway-border);padding:15px 17px;display:flex;align-items:center;gap:8px;color:var(--runway-muted);font-size:9px}.tp-library footer svg{width:13px;height:13px}.tp-main{min-width:0}.tp-package-heading{display:flex;align-items:flex-start;justify-content:space-between;gap:25px;padding:27px 30px 22px}.tp-package-heading>div{min-width:0}.tp-package-heading h3{font-size:25px;font-weight:650;letter-spacing:-.035em;line-height:1.35;overflow-wrap:anywhere;margin-top:10px}.tp-package-heading>button{flex-shrink:0;margin-top:16px}.issue-packages .tp-issue{font-size:11px;max-width:100%;overflow-wrap:anywhere;justify-content:flex-start;padding:0;margin-top:6px}.tp-issue svg{width:12px;height:12px}.tp-status{display:inline-flex;font-size:9px;font-weight:650;letter-spacing:.02em;padding:3px 7px;border:1px solid var(--runway-border);border-radius:5px;color:var(--runway-muted);background:var(--runway-soft);white-space:nowrap;text-transform:none}.tp-status[data-status=active],.tp-status[data-status=reproducing],.tp-status[data-status=awaiting-fix],.tp-status[data-status=validating]{color:var(--runway-gold)}.tp-status[data-status=verified],.tp-status[data-status=completed]{color:var(--runway-accent)}.tp-view-nav{display:flex;gap:3px;align-items:center;padding:0 25px;border-bottom:1px solid var(--runway-border);overflow:auto}.issue-packages .tp-view-nav button{background:none;border:0;border-radius:0;padding:13px 11px;border-bottom:2px solid transparent;color:var(--runway-muted);font-size:11px;white-space:nowrap}.tp-view-nav button[aria-current=page]{color:var(--runway-accent);border-bottom-color:var(--runway-accent);font-weight:650}.tp-view-nav button>span{font-size:9px;color:var(--runway-muted);padding:1px 5px;background:var(--runway-soft);border-radius:4px}.tp-save-state{margin-left:auto;display:inline-flex;gap:7px;align-items:center;font-size:9px;color:var(--runway-muted);white-space:nowrap;padding-left:12px}.tp-save-state>span{width:5px;height:5px;background:var(--runway-accent);border-radius:50%}.tp-save-state>span.dirty{background:var(--runway-gold)}.tp-draft-bar{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:10px 27px;background:color-mix(in srgb,var(--runway-gold) 7%,var(--runway-card));border-bottom:1px solid var(--runway-border);font-size:11px;color:var(--runway-muted)}.tp-draft-bar>div{display:flex;gap:10px;flex-shrink:0}.tp-draft-bar button{font-size:10px;padding:5px 10px;min-height:30px}.tp-content{padding:28px 30px}.tp-confirm-wrap{padding:20px 26px}.tp-overview{display:grid;grid-template-columns:minmax(0,1fr) 235px;gap:30px}.tp-overview-main>.tp-eyebrow{margin-bottom:17px}.tp-name-label input{font-size:16px!important;font-weight:550!important}.tp-two-fields{display:grid;grid-template-columns:1fr 1fr;gap:18px}.tp-notes-heading{display:flex;justify-content:space-between;align-items:center;margin:25px 0 8px;gap:10px}.tp-notes-heading label{margin:0}.tp-notes-heading>span{display:flex;align-items:center;gap:5px;font-size:10px;color:var(--runway-muted)}.tp-notes-heading svg{width:12px;height:12px}.issue-packages .tp-hint{font-size:11px;color:var(--runway-muted);line-height:1.7;margin:10px 0}.tp-overview-main>.tp-primary{margin-top:8px}.tp-journey{padding:20px;border:1px solid var(--runway-border);border-radius:12px;background:var(--runway-soft)}.tp-journey ol{list-style:none;margin:0;padding:0;display:grid;gap:13px}.tp-journey li{display:flex;gap:11px;align-items:flex-start}.tp-journey li>span:last-child{min-width:0}.tp-journey strong{display:flex;align-items:baseline;gap:7px;flex-wrap:wrap;font-size:11px}.tp-journey em{font-style:normal;font-weight:400;font-size:9px;color:var(--runway-muted)}.tp-journey li[data-state=active] em{color:var(--runway-gold)}.tp-journey li[data-state=done] em{color:var(--runway-accent)}.tp-journey li[data-state=attention] em{color:var(--runway-gold)}.tp-journey small{display:block;font-size:9px;color:var(--runway-muted);margin-top:3px;line-height:1.6;overflow-wrap:anywhere}.tp-journey-dot{width:8px;height:8px;border-radius:50%;border:1px solid var(--runway-border);margin-top:4px;flex-shrink:0;background:transparent}.tp-journey li[data-state=done] .tp-journey-dot{background:var(--runway-accent);border-color:var(--runway-accent)}.tp-journey li[data-state=active] .tp-journey-dot{background:var(--runway-gold);border-color:var(--runway-gold)}.tp-journey li[data-state=attention] .tp-journey-dot{border-color:var(--runway-gold)}.tp-journey>p{font-size:11px;line-height:1.8;color:var(--runway-ink);margin:16px 0 4px}.tp-journey>button{font-size:11px!important}.tp-journey-note{margin-top:10px;font-size:9px;color:var(--runway-muted);line-height:1.6;display:block}.tp-fix{display:flex;gap:5px;align-items:center}.tp-fix svg:first-child{flex-shrink:0}.tp-fix-tools{display:flex;align-items:center;gap:14px;flex-wrap:wrap;margin:-4px 0 10px}.tp-fix-tools>.tp-link{margin:0}.tp-fix-tools>.tp-hint{margin:0;flex:1;min-width:200px}.tp-fix-readout{display:flex;gap:14px;align-items:flex-start;padding:16px 18px;border:1px solid var(--runway-border);border-radius:12px;background:var(--runway-soft);margin:0 0 18px}.tp-fix-readout>svg{width:18px;height:18px;color:var(--runway-accent);flex-shrink:0;margin-top:2px}.tp-fix-readout>div{min-width:0;flex:1}.tp-fix-readout strong{display:block;font-size:12px;overflow-wrap:anywhere}.tp-fix-readout p{font-size:11px;color:var(--runway-muted);margin:6px 0 0;overflow-wrap:anywhere}.tp-fix-issues .tp-link{margin:0 10px 0 0;padding:0;font-size:11px}.tp-fix-readout-actions{display:flex;gap:14px;align-items:center;flex-wrap:wrap;margin-top:8px}.tp-fix-readout-actions .tp-link{margin:0;padding:0}.tp-fix-readout-actions small{font-size:9px;color:var(--runway-muted);line-height:1.6;flex:1;min-width:200px}.tp-session-glance{padding:24px 0}.tp-session-glance h4{font-size:12px;font-weight:600}.issue-packages .tp-session-glance>button{display:flex;width:100%;border:0;border-bottom:1px solid var(--runway-border);border-radius:0;background:none;padding:14px 0;text-align:left}.tp-session-glance button>span:nth-child(2){flex:1;min-width:0}.tp-session-glance strong{display:block;font-size:11px;overflow-wrap:anywhere}.tp-session-glance small{font-size:9px;display:block;color:var(--runway-muted);font-weight:400;margin-top:4px}.tp-session-glance svg{width:13px;height:13px}.tp-session-dot{width:6px;height:6px;border-radius:50%;background:var(--runway-accent)}.tp-session-dot[data-state=active]{background:var(--runway-gold)}.tp-delete-package{border-top:1px solid var(--runway-border);padding-top:16px}.tp-plan{display:grid;grid-template-columns:210px minmax(0,1fr);min-height:620px}.tp-case-nav{border-right:1px solid var(--runway-border);padding:18px 12px;background:color-mix(in srgb,var(--runway-soft) 40%,var(--runway-card))}.tp-case-nav>header{display:flex;align-items:center;justify-content:space-between;margin:0 5px 12px}.issue-packages .tp-case-item{width:100%;display:flex;align-items:flex-start;justify-content:flex-start;gap:10px;border:1px solid transparent;background:none;padding:12px 10px;margin-bottom:4px}.tp-case-item.selected{background:var(--runway-raised);border-color:var(--runway-border)}.tp-case-item>span:first-child{font-family:ui-monospace,monospace;font-size:10px;color:var(--runway-muted);padding-top:2px}.tp-case-item strong{display:block;font-size:11px;overflow-wrap:anywhere}.tp-case-item small{display:block;font-size:9px;margin-top:6px;color:var(--runway-muted);font-weight:400}.tp-case-nav>.tp-link{font-size:11px;margin-top:10px}.tp-case-canvas{padding:26px 28px;min-width:0}.tp-empty{display:grid;justify-items:center;text-align:center;gap:16px;padding:70px 35px;color:var(--runway-muted)}.tp-empty>svg{width:38px;height:38px;color:var(--runway-accent)}.tp-empty h4{font-size:22px;font-weight:550;letter-spacing:-.03em;color:var(--runway-ink)}.tp-empty p{max-width:460px;font-size:12px;line-height:1.8}.tp-empty small{font-size:10px}.tp-start{max-width:850px}.tp-section-heading{display:flex;justify-content:space-between;align-items:flex-start;margin-bottom:23px}.tp-section-heading h4{font-size:23px;font-weight:550;letter-spacing:-.03em;margin:8px 0}.tp-section-heading p{font-size:12px;color:var(--runway-muted)}.tp-details{margin:5px 0 20px;border-top:1px solid var(--runway-border);padding-top:15px}.tp-details summary{cursor:pointer;font-size:12px;color:var(--runway-accent);margin-bottom:15px}.tp-actions{display:flex;align-items:center;gap:10px;flex-wrap:wrap}.tp-info{display:flex;align-items:flex-start;gap:11px;border:1px solid var(--runway-border);border-radius:9px;background:var(--runway-soft);padding:15px;margin:18px 0!important;color:var(--runway-muted);font-size:11px;line-height:1.8}.tp-info svg{margin-top:2px;color:var(--runway-accent)}.tp-session-selector{display:flex;align-items:flex-end;gap:18px;border-bottom:1px solid var(--runway-border);padding-bottom:22px;margin-bottom:25px}.tp-session-selector label{flex:1;max-width:620px;margin:0}.tp-session-selector>button{margin-bottom:2px;flex-shrink:0}.tp-session-header{display:flex;gap:20px;justify-content:space-between;align-items:center;margin-bottom:18px}.tp-session-header h4{font-size:23px;font-weight:600;letter-spacing:-.03em;margin:8px 0}.tp-session-header p{font-size:10px;color:var(--runway-muted)}.tp-session-header>button{flex-shrink:0}.tp-finding{display:inline-flex;align-items:center;gap:8px;padding:8px 12px;border:1px solid var(--runway-border);border-radius:8px;font-size:11px;color:var(--runway-gold);white-space:nowrap}.tp-finding[data-finding=validated],.tp-finding[data-finding=reproduced]{color:var(--runway-accent)}.tp-environment{border:1px solid var(--runway-border);border-radius:11px;background:var(--runway-soft);padding:17px 20px;margin-bottom:22px}.tp-environment>div{display:flex;align-items:center;gap:10px;flex-wrap:wrap}.tp-environment>div>svg{color:var(--runway-accent)}.tp-environment strong{font-size:12px;overflow-wrap:anywhere}.tp-environment .tp-link{margin-left:auto;font-size:10px}.tp-environment dl{display:grid;grid-template-columns:repeat(3,1fr);gap:15px;margin:16px 0 0}.tp-environment dt{font-size:9px;color:var(--runway-muted);margin-bottom:4px}.tp-environment dd{font-size:12px;margin:0;overflow-wrap:anywhere}.tp-environment details{font-size:11px;color:var(--runway-muted);margin-top:15px;padding-top:12px;border-top:1px solid var(--runway-border)}.tp-environment summary{cursor:pointer}.tp-environment code{display:block;font-size:10px;overflow-wrap:anywhere;margin:8px 0}.tp-environment details p{white-space:pre-wrap;margin:8px 0}.tp-finish{border:1px solid color-mix(in srgb,var(--runway-accent) 45%,var(--runway-border));border-radius:12px;background:var(--runway-accent-soft);padding:22px;margin-bottom:22px}.tp-finish h4{font-size:18px;letter-spacing:-.025em;font-weight:600}.tp-finish>p{font-size:12px;color:var(--runway-muted);margin:10px 0 20px}.tp-finish-progress{display:grid;align-content:center;justify-content:center;gap:3px}.tp-finish-progress strong{font-size:22px;font-weight:550}.tp-finish-progress span{font-size:10px;color:var(--runway-muted)}.tp-conclusion{border-left:2px solid var(--runway-accent);padding:3px 18px;margin:25px 0}.tp-conclusion p{font-size:13px;line-height:1.8;white-space:pre-wrap;margin-top:8px}.tp-result-stats{display:flex;flex-wrap:wrap;align-items:center;gap:18px;padding:12px 0;color:var(--runway-muted);font-size:10px;border-bottom:1px solid var(--runway-border)}.tp-result-stats strong{font-size:17px;font-weight:550;color:var(--runway-ink);margin-right:3px}.tp-stats-note{margin-left:auto;font-size:9px}.tp-execution{display:grid;grid-template-columns:190px minmax(0,1fr);border-bottom:1px solid var(--runway-border);margin-bottom:27px}.tp-execution-cases{padding:16px 14px 20px 0;border-right:1px solid var(--runway-border)}.issue-packages .tp-execution-cases button{display:flex;align-items:flex-start;justify-content:flex-start;text-align:left;gap:8px;width:100%;border:1px solid transparent;background:none;padding:12px 8px;margin:3px 0}.tp-execution-cases button.selected{background:var(--runway-soft);border-color:var(--runway-border)}.tp-execution-cases button>span:first-child{font:10px ui-monospace,monospace;color:var(--runway-muted);padding-top:4px}.tp-execution-cases strong{font-size:11px;display:block;overflow-wrap:anywhere}.tp-execution-cases small{display:block;font-size:9px;margin-top:6px;color:var(--runway-muted);font-weight:400}.issue-packages [data-outcome=passed]{color:var(--runway-accent)}.issue-packages [data-outcome=failed]{color:var(--runway-error)}.issue-packages [data-outcome=blocked]{color:var(--runway-gold)}.tp-execution-case{padding:23px 0 24px 25px;min-width:0}.tp-execution-case>header{display:flex;gap:14px;align-items:center;justify-content:space-between;margin-bottom:18px}.tp-execution-case>header h4{font-size:17px;letter-spacing:-.02em;font-weight:600}.tp-precondition{padding:12px 15px;background:var(--runway-soft);border-radius:8px;margin:15px 0}.tp-precondition>span{font-size:9px;font-weight:650;color:var(--runway-muted)}.tp-precondition p{font-size:11px;line-height:1.8;margin-top:5px;white-space:pre-wrap}.tp-execution-step{padding:17px 0;border-bottom:1px solid var(--runway-border)}.tp-execution-step label{display:flex;align-items:flex-start;gap:12px;margin:0;cursor:pointer}.tp-execution-step label input{margin-top:3px}.tp-execution-step label>span{display:block;min-width:0}.tp-execution-step label small{display:block;font-size:8px;letter-spacing:.12em;color:var(--runway-muted);margin-bottom:5px}.tp-execution-step label strong{font-size:12px;line-height:1.7;color:var(--runway-ink);font-weight:550;white-space:pre-wrap}.tp-execution-step>p{margin:9px 0 0 29px;white-space:pre-wrap;font-size:11px;color:var(--runway-muted);line-height:1.8}.tp-execution-step>p>span{font-weight:600;margin-right:7px;color:var(--runway-ink)}.tp-execution-step time{display:block;margin:8px 0 0 29px;font-size:9px;color:var(--runway-accent)}.tp-execution-step.done label small{color:var(--runway-accent)}.tp-observation{margin-top:25px}.tp-observation label{margin-bottom:8px}.tp-observation-actions{display:flex;gap:12px;flex-wrap:wrap;align-items:center;justify-content:space-between;margin-top:13px}.tp-outcomes{display:flex;flex-wrap:wrap;gap:5px}.tp-outcomes button{font-size:10px;min-height:30px;padding:5px 9px;background:var(--runway-soft)}.tp-outcomes button[aria-pressed=true]{border-color:currentColor;background:var(--runway-accent-soft)}.tp-observation-actions>.tp-link{font-size:10px}.tp-preserved-note{font-size:12px;line-height:1.8;white-space:pre-wrap;color:var(--runway-muted);padding:12px 0}.tp-evidence>header{display:flex;align-items:center;justify-content:space-between;gap:20px;margin-bottom:18px}.tp-evidence h4{font-size:19px;font-weight:600;letter-spacing:-.03em;margin:7px 0}.tp-evidence header p{font-size:11px;color:var(--runway-muted)}.tp-evidence>header>button{flex-shrink:0}.tp-evidence-empty{padding:24px;border:1px dashed var(--runway-border);border-radius:10px;color:var(--runway-muted);font-size:11px;text-align:center}.tp-evidence-form{padding:20px;background:var(--runway-soft);border:1px solid var(--runway-border);border-radius:10px;margin-bottom:20px}.issue-packages .tp-check{display:flex;align-items:flex-start;gap:10px;font-size:11px}.tp-check input{margin-top:2px}.tp-check small{display:block;font-size:10px;line-height:1.8;margin-top:4px}.tp-evidence-row{display:flex;align-items:flex-start;gap:12px;padding:17px 0;border-bottom:1px solid var(--runway-border)}.tp-evidence-row>svg{margin-top:3px;color:var(--runway-accent)}.tp-evidence-row>div{flex:1;min-width:0}.tp-evidence-row strong{display:block;font-size:12px;overflow-wrap:anywhere}.tp-evidence-row p{font-size:11px;color:var(--runway-muted);white-space:pre-wrap;margin:5px 0}.tp-evidence-row small{font-size:9px;color:var(--runway-muted)}.tp-evidence-metadata{margin-top:12px;font-size:10px;color:var(--runway-muted)}.tp-evidence-metadata summary{cursor:pointer;color:var(--runway-accent)}.tp-evidence-metadata pre,.tp-copied-log pre{font:10px/1.8 ui-monospace,monospace;white-space:pre-wrap;overflow-wrap:anywhere;max-height:340px;overflow:auto;background:var(--runway-soft);border:1px solid var(--runway-border);border-radius:8px;padding:14px;margin-top:8px}.tp-copied-log{margin-top:10px}.tp-copied-log header{display:flex;align-items:center;justify-content:space-between}.tp-observation label small{font-size:10px;font-weight:400;color:var(--runway-gold)}.tp-session-footer{margin-top:25px;display:flex;align-items:center;justify-content:space-between;gap:20px;padding-top:15px;border-top:1px solid var(--runway-border)}.tp-session-footer>span{display:flex;align-items:center;gap:8px;color:var(--runway-muted);font-size:10px}.tp-session-footer svg{width:13px;height:13px}.tp-comparison{margin-top:25px;border:1px solid var(--runway-border);border-radius:10px;padding:16px}.tp-comparison summary{display:flex;gap:9px;align-items:center;cursor:pointer;color:var(--runway-accent);font-size:12px}.tp-comparison-table{margin-top:15px;overflow:auto}.tp-comparison table{width:100%;border-collapse:collapse;font-size:11px}.tp-comparison th{text-align:left;font-size:10px;color:var(--runway-muted);padding:9px 10px;font-weight:550;background:var(--runway-soft)}.tp-comparison td{padding:11px 10px;border-bottom:1px solid var(--runway-border)}.tp-comparison small{display:block;color:var(--runway-muted);font-size:9px;margin-top:4px}.tp-comparison td button{font-size:11px!important;justify-content:flex-start;padding:0!important}.tp-create{max-width:700px;margin:0 auto;padding:45px 40px}.tp-create-emblem{width:50px;height:50px;border:1px solid var(--runway-border);border-radius:14px;background:var(--runway-accent-soft);display:grid;place-items:center;color:var(--runway-accent);margin-bottom:22px}.tp-create-emblem svg{width:27px;height:27px}.tp-create h3{font-size:31px;font-weight:600;letter-spacing:-.04em;margin:10px 0}.tp-create>p:not(.tp-hint){font-size:13px;line-height:1.8;color:var(--runway-muted);margin:12px 0 25px}.tp-create>label:first-of-type input{font-size:15px}.tp-welcome{display:flex;flex-direction:column;align-items:center;text-align:center;padding:65px 35px 35px}.tp-welcome-art{display:flex;gap:22px;align-items:center;margin-bottom:33px}.tp-welcome-art>svg{width:58px;height:58px;stroke-width:1.1;color:var(--runway-accent)}.tp-welcome-art>span{display:block;width:55px;height:1px;background:linear-gradient(90deg,transparent,var(--runway-border))}.tp-welcome-art>span:last-child{transform:rotate(180deg)}.tp-welcome h3{font-size:34px;font-weight:600;letter-spacing:-.045em;line-height:1.3;margin:14px 0}.tp-welcome>p{max-width:460px;font-size:13px;color:var(--runway-muted);line-height:1.9;margin-bottom:26px}.tp-welcome-flow{display:grid;grid-template-columns:repeat(3,1fr);text-align:left;gap:20px;margin-top:58px;width:100%;max-width:760px}.tp-welcome-flow>div{position:relative;border-top:1px solid var(--runway-border);padding-top:23px}.tp-welcome-flow>div>span{font:10px ui-monospace,monospace;position:absolute;right:0;top:25px;color:var(--runway-muted)}.tp-welcome-flow svg{color:var(--runway-accent);width:21px;height:21px;margin-bottom:18px}.tp-welcome-flow h4{font-size:13px;font-weight:600;margin-bottom:8px}.tp-welcome-flow p{font-size:11px;color:var(--runway-muted);line-height:1.8}
@media(min-width:1600px){.tp-workspace{grid-template-columns:280px minmax(0,1fr)}.tp-overview{grid-template-columns:minmax(0,1fr) 290px;gap:45px}.tp-plan{grid-template-columns:240px minmax(0,1fr)}.tp-execution{grid-template-columns:230px minmax(0,1fr)}}
@media(max-width:1250px){.tp-overview{grid-template-columns:minmax(0,1fr)}.tp-overview-aside{display:grid;grid-template-columns:1fr 1fr;gap:20px}.tp-delete-package{grid-column:1/-1}.tp-session-glance{padding:0}.tp-view-nav{padding:0 15px}.tp-save-state{display:none}.tp-plan{grid-template-columns:170px minmax(0,1fr)}.tp-case-canvas{padding:22px}.tp-workspace{grid-template-columns:225px minmax(0,1fr)}.tp-package-heading{padding:24px}.tp-package-heading h3{font-size:22px}.tp-content{padding:24px}.tp-execution{grid-template-columns:160px minmax(0,1fr)}.tp-execution-case{padding-left:19px}.tp-stats-note{width:100%;margin-left:0}.tp-package-heading>button{font-size:11px;padding:8px 10px}}
@media(max-width:1000px){.tp-workspace{grid-template-columns:1fr}.tp-library{border-right:0;border-bottom:1px solid var(--runway-border)}.tp-library-top{display:grid;grid-template-columns:1fr 1fr;gap:10px;padding:15px}.tp-library-top>div,.tp-library-top .tp-new,.tp-library-top .tp-search{margin:0}.tp-library-list{display:block;max-height:300px;overflow:auto;padding:5px 10px}.issue-packages .tp-package-row{min-width:220px;width:250px}.tp-library-tools{display:grid;gap:3px;padding:10px 16px;border-top:1px solid var(--runway-border)}.tp-library-tools>.tp-link{justify-content:flex-start;font-size:10px}.tp-library footer{padding:8px 15px}.tp-plan{grid-template-columns:200px minmax(0,1fr)}.tp-execution{grid-template-columns:190px minmax(0,1fr)}.tp-hero-counts{gap:20px}.tp-hero{padding:24px}.tp-hero h2{font-size:32px}}
@media(max-width:850px){.tp-plan,.tp-execution{grid-template-columns:1fr}.tp-case-nav,.tp-execution-cases{border-right:0;border-bottom:1px solid var(--runway-border);padding:13px;display:flex;align-items:center;gap:8px;overflow:auto}.tp-case-nav>header{display:none}.issue-packages .tp-case-item{width:230px;min-width:200px;margin:0}.tp-case-nav>.tp-link{white-space:nowrap}.issue-packages .tp-execution-cases>button{width:210px;min-width:180px;margin:0}.tp-execution-case{padding:20px 0}}
@media(max-width:650px){.tp-hero{align-items:flex-start;flex-direction:column;gap:20px}.tp-hero-counts{width:100%;gap:35px}.tp-hero-counts>span{display:flex;align-items:baseline;gap:8px}.tp-hero-counts strong{font-size:21px}.tp-package-heading{flex-direction:column;gap:10px}.tp-package-heading>button{margin-top:0}.tp-view-nav button svg{display:none}.issue-packages .tp-view-nav button{padding:12px 8px;font-size:10px}.tp-draft-bar{flex-direction:column;align-items:flex-start;padding:13px 20px}.tp-overview-aside,.tp-two-fields{grid-template-columns:1fr;gap:0}.tp-overview-aside{gap:20px}.tp-plan,.tp-execution{grid-template-columns:1fr}.tp-case-nav,.tp-execution-cases{border-right:0;border-bottom:1px solid var(--runway-border);padding:13px}.tp-case-nav{display:flex;align-items:center;gap:8px;overflow:auto}.tp-case-nav>header{display:none}.issue-packages .tp-case-item{width:190px;min-width:150px;margin:0}.tp-case-nav>.tp-link{white-space:nowrap}.tp-execution-cases{display:flex;overflow:auto;gap:8px}.issue-packages .tp-execution-cases>button{width:180px;min-width:150px;margin:0}.tp-execution-case{padding:20px 0}.tp-environment dl{grid-template-columns:1fr 1fr}.tp-session-header,.tp-evidence>header,.tp-session-footer{flex-direction:column;align-items:flex-start}.tp-session-selector{flex-direction:column;align-items:stretch}.tp-session-selector>button{align-self:flex-start}.tp-welcome{padding:45px 25px}.tp-welcome h3{font-size:28px}.tp-welcome-flow{grid-template-columns:1fr;gap:24px;margin-top:35px}.tp-welcome-flow>div{padding-left:38px}.tp-welcome-flow svg{position:absolute;left:0;top:25px}.tp-create{padding:30px 24px}.tp-create h3{font-size:27px}.tp-library-top{grid-template-columns:1fr}.tp-library-list{max-height:300px}}
.tp-evidence-actions{display:flex;gap:8px;flex-wrap:wrap;justify-content:flex-end}.tp-step-footer{display:flex;align-items:center;justify-content:space-between;gap:12px;margin:9px 0 0 29px;flex-wrap:wrap}.tp-step-footer time{margin:0}.tp-step-footer .tp-link{font-size:10px;padding:4px 0}.tp-step-footer .tp-link svg{width:13px;height:13px}.tp-log-provenance{display:grid;gap:4px;font-size:10px!important;overflow-wrap:anywhere}.tp-log-provenance>span:last-child{color:var(--runway-muted)}.tp-environment-preview .tp-error{margin:14px 0}.tp-environment-preview .tp-error button{margin-left:auto;flex-shrink:0}@media(max-width:650px){.tp-evidence-actions{justify-content:flex-start}}
.tp-baseline-brief{display:flex;align-items:flex-start;gap:14px;padding:20px;border:1px solid var(--runway-border);border-radius:12px;background:var(--runway-accent-soft);margin-bottom:24px}.tp-baseline-brief>svg{width:20px;height:20px;color:var(--runway-accent);flex-shrink:0}.tp-baseline-brief strong{display:block;font-size:15px;margin:7px 0;overflow-wrap:anywhere}.tp-baseline-brief p{font-size:12px;color:var(--runway-ink);margin:6px 0}.tp-baseline-brief small{font-size:11px;color:var(--runway-muted);line-height:1.7}.tp-preserved-actions{display:grid;gap:13px;justify-items:end}.tp-preserved-actions .tp-primary{font-size:12px}#package-session-start{scroll-margin-top:95px}#package-execution:focus{outline:none}@media(max-width:650px){.tp-preserved-actions{justify-items:start}}
.tp-writing-status{display:block;font-size:10px;color:var(--runway-muted);margin-top:5px}.tp-writing-review{margin:20px 30px;padding:20px;border:1px solid var(--runway-border);border-radius:12px;background:var(--runway-soft)}.tp-writing-review h4{font-size:17px;margin:0 0 9px}.tp-writing-review h5{font-size:12px;margin:12px 0}.tp-writing-review p{font-size:12px;line-height:1.8;color:var(--runway-muted)}.tp-writing-review summary{cursor:pointer;font-size:13px;color:var(--runway-gold)}.tp-writing-review-columns{display:grid;grid-template-columns:1fr 1fr;gap:16px}.tp-writing-review-columns>div{min-width:0}.tp-writing-review pre{font:11px/1.8 ui-monospace,monospace;padding:16px;background:var(--runway-input);max-height:300px;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;border-radius:8px;margin:12px 0}.tp-writing-review>div>strong{display:block;font-size:12px;margin-top:20px}.tp-writing-review+.tp-confirm-wrap{margin-top:0}@media(max-width:650px){.tp-writing-review{margin:15px}.tp-writing-review-columns{grid-template-columns:1fr}}
</style>

<style scoped>.tp-hero{padding:16px 20px;min-height:0}.tp-hero h2{font-size:26px;line-height:1.2}.tp-hero p{margin-top:4px;font-size:12px}.tp-workspace,.tp-workspace.tp-list-mode{display:block;max-width:1150px;margin:18px auto}.tp-list-mode .tp-library{width:100%;border:0}.tp-library-top{display:flex;align-items:center;gap:12px;flex-wrap:wrap;padding:14px}.tp-library-top>div{display:flex}.tp-library-top>div>.tp-eyebrow{display:none}.tp-library-top .tp-search{flex:1;margin:0;min-width:180px}.tp-library-top .tp-new{width:auto;margin:0}.tp-library-top select{width:auto}.tp-library-list{max-height:none;overflow:visible}.tp-back-list{padding:14px 20px}.tp-package-heading{padding:18px 22px}.tp-package-heading h3{font-size:22px}.tp-main{width:100%}</style>

<style scoped>.issue-packages .tp-hero h2{font-size:28px}.issue-packages .tp-hero{padding:14px 20px;border-radius:10px}.issue-packages .tp-hero-counts strong{font-size:24px}</style>

<style scoped>
.tp-copy-plan{margin:12px 28px 18px}.tp-plan-undo{display:flex;align-items:center;gap:14px;margin:12px 28px 0;padding:10px 14px;border:1px solid var(--runway-border);border-radius:8px;color:var(--runway-muted);font-size:11px}.tp-plan-undo>span{flex:1;overflow-wrap:anywhere}.tp-plan-undo button{font-size:11px}.tp-writing-toolbar{display:flex;align-items:center;justify-content:space-between;gap:20px;padding:22px 28px 10px}.tp-writing-toolbar>div:first-child{display:grid;gap:8px}.tp-writing-caption{font-size:11px;color:var(--runway-muted)}.tp-writing-tools{display:flex;align-items:center;justify-content:flex-end;flex-wrap:wrap;gap:12px}.tp-writing-tools button{font-size:11px}.tp-writing-save{font-size:10px;color:var(--runway-muted)}.tp-case-count{font:10px ui-monospace,monospace;color:var(--runway-muted)}.tp-writing-plan .tp-plan{min-height:620px}.tp-writing-plan .tp-plan-empty{display:block}.tp-writing-plan .tp-case-nav{background:transparent;padding-top:25px}.tp-writing-plan .tp-case-item{padding:14px 10px}.tp-writing-plan .tp-case-item strong{font-weight:500;line-height:1.7}.tp-writing-plan .tp-case-item small{font-size:10px;margin-top:3px}.tp-writing-plan .tp-case-canvas{padding:40px clamp(24px,4vw,65px) 64px;min-width:0}.tp-markdown-copy{margin:24px 28px;font-size:12px;color:var(--runway-muted)}.tp-markdown-copy summary{cursor:pointer;margin-bottom:15px}.tp-markdown-copy textarea{font:11px/1.8 ui-monospace,monospace}.issue-packages.tp-focused{position:fixed;inset:0;z-index:200;background:var(--runway-soft);overflow:auto;padding:0 24px 40px;overscroll-behavior:contain}.tp-focused>.tp-hero,.tp-focused>.tp-link,.tp-focused .tp-back-list,.tp-focused .tp-package-heading,.tp-focused .tp-view-nav{display:none}.tp-focused .tp-workspace{max-width:1200px;margin:20px auto;border:0;box-shadow:none}.tp-focused .tp-writing-toolbar{padding-top:25px}.tp-focused .tp-writing-plan .tp-case-canvas{padding-top:55px}.tp-focused .tp-writing-plan .tp-plan{min-height:calc(100vh - 190px)}@media(max-width:1050px){.tp-writing-toolbar{align-items:flex-start;flex-wrap:wrap}.tp-writing-tools{justify-content:flex-start}.tp-writing-save{display:none}}@media(max-width:650px){.tp-writing-toolbar{padding:20px 20px 8px}.tp-writing-plan .tp-case-canvas{padding:30px 20px 45px}.tp-writing-tools{gap:9px}.issue-packages.tp-focused{padding:0}.tp-focused .tp-workspace{margin:0}.tp-writing-plan .tp-plan{min-height:0}.tp-writing-plan .tp-case-nav{padding:12px}.tp-markdown-copy{margin:20px}}
</style>
