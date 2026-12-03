import assert from 'node:assert/strict';
import test from 'node:test';
import {registerHooks} from 'node:module';
import {effectScope,ref} from 'vue';
import {searchSavedInvestigation, formatInvestigationEvidence} from './assistant-investigation-search.mjs';

const hook=registerHooks({load(url,ctx,next){
  if(url.endsWith('/store.js'))return {format:'module',shortCircuit:true,source:
    "import {ref} from 'vue';export const activeTab=ref('packages');export const setActivePanelTab=id=>{activeTab.value=id};export const apiFetch=()=>{throw Error('unexpected request')}"};
  return next(url,ctx);
}});
const {activeTab}=await import('./store.js');
const {captureAssistantIssue,useAssistantIssue}=await import('./assistant-issue-context.mjs');
const {issuePackageIntent,issuePackageSummaries}=await import('./issue-packages-store.mjs');
const {useAssistantEvidencePackage,investigationEvidenceTarget,investigationEvidenceNotice,searchInvestigationEvidence,openInvestigationEvidence}=await import('./assistant-investigation-evidence.mjs');
hook.deregister();

const pkg={
  id:'packageA',revision:'saved1',title:'Shared package title',issueUrl:'https://github.com/example/repo/issues/5',notes:'hidden-package-field',
  updatedAt:'2026-12-02T13:00:00Z',
  cases:[{id:'chart',title:'Check chart rollout',preconditions:'hidden-setup-field',expected:'Current chart healthy',steps:[
    {instruction:'Inspect the new chart deployment',expected:'Current chart healthy'}, {instruction:'secret=private-token'},
  ]}],
  sessions:[{id:'frozen1',status:'completed',finishedAt:'2026-12-01T13:00:00Z',finding:'reproduced',conclusion:'hidden-conclusion',
    cases:[{id:'chart',title:'Check chart rollout',expected:'Previous chart version',steps:[{instruction:'Review the old chart'}]}],
    results:[{caseId:'chart',outcome:'failed',notes:'hidden-result-note'}],evidence:[{description:'hidden-evidence'}]},
  {id:'active1',status:'active',cases:[{id:'chart',title:'Check chart rollout',expected:'hidden-active-session'}]}],
};

test('the saved plan and completed sessions retain distinct test definitions and source identities',()=>{
  const planned=searchSavedInvestigation(pkg,'What are our current chart steps?');
  assert.equal(planned.length,1);assert.equal(planned[0].kind,'plan');
  assert.match(planned[0].excerpt,/new chart deployment/);
  const frozen=searchSavedInvestigation(pkg,'What happened to the chart in the last session?');
  assert.equal(frozen.length,1);assert.match(frozen[0].excerpt,/failed/);assert.match(frozen[0].excerpt,/Previous chart/);
  assert.equal(frozen[0].observedAt,'2026-12-01T13:00:00.000Z');
  assert.equal(frozen[0].sessionId,'frozen1');assert.notEqual(frozen[0].id,planned[0].id);
  assert.match(frozen[0].source,/Package packageA \/ completed session frozen1 \/ case chart \/ package revision saved1/);
  assert.doesNotMatch(formatInvestigationEvidence([...planned,...frozen]),/hidden-|private-token/);
  for(const query of ['hidden-package-field','private-token','pineapple mousse','']) assert.deepEqual(searchSavedInvestigation(pkg,query),[]);
});

test('older results describe unknown outcomes and dates, and broken records do not create evidence',()=>{
  const older={id:'old',sessions:[{id:'historic',status:'completed',cases:[{id:'case1',title:'Chart readiness'}]}]};
  const [hit]=searchSavedInvestigation(older,'chart');
  assert.equal(hit.revision,'');assert.equal(hit.observedAt,'');assert.match(hit.excerpt,/outcome: unknown/);
  assert.deepEqual(searchSavedInvestigation(older,'what did we test last time?'),[]);
  assert.deepEqual(searchSavedInvestigation({id:'bad/path',cases:[{id:'other',title:'chart'}]},'chart'),[]);
  assert.deepEqual(searchSavedInvestigation({id:'ok',cases:[null,'bad',{title:'chart'}],sessions:'oops'},'chart'),[]);
});

test('the latest completed session cannot borrow evidence from older cases or a timestamp tie',()=>{
  const empty={id:'latest',status:'completed',finishedAt:'2026-12-02T13:00:00Z',cases:[]};
  const older=pkg.sessions[0];
  for (const previous of [older,{...older,finishedAt:empty.finishedAt}]) {
    const saved={...pkg,sessions:[previous,empty]};
    assert.deepEqual(searchSavedInvestigation(saved,'What did we test last time?'),[]);
    assert.equal(searchSavedInvestigation(saved,'Which chart session failed?')[0]?.sessionId,previous.id);
  }
});

test('same-title packages stay isolated, with exact issue resolution and revision-bound source navigation',()=>{
  const scope=effectScope();
  const other={...pkg,id:'packageB',revision:'saved2',issueUrl:'https://github.com/other/repo/issues/5',cases:[{id:'chart',title:'Check chart rollout',expected:'Wrong package data'}]};
  const selected=ref(pkg),issue=ref({url:pkg.issueUrl,title:'Issue'});activeTab.value='packages';
  scope.run(()=>{useAssistantEvidencePackage(()=>activeTab.value==='packages'?selected.value:null);useAssistantIssue('my-work',()=>issue.value);});
  try{
    issuePackageSummaries.value=[pkg,other];
    let target=investigationEvidenceTarget.value;
    assert.equal(target.id,'packageA');
    const [hit]=searchInvestigationEvidence(target,'current chart steps');
    assert.doesNotMatch(hit.excerpt,/Wrong package data/);
    selected.value=other;
    assert.deepEqual(searchInvestigationEvidence(target,'chart'),[]);assert.equal(openInvestigationEvidence(hit),false);
    activeTab.value='my-work';
    target=investigationEvidenceTarget.value;assert.equal(target.id,'packageA');
    const [frozen]=searchInvestigationEvidence(target,'chart last session');
    assert.equal(openInvestigationEvidence(frozen),true);
    assert.deepEqual(issuePackageIntent.value,{packageId:'packageA',sessionId:'frozen1',caseId:'chart'});
    activeTab.value='my-work';issuePackageSummaries.value=[pkg,{...other,issueUrl:pkg.issueUrl}];
    assert.equal(investigationEvidenceTarget.value,null);
    assert.match(investigationEvidenceNotice.value,/multiple saved packages/);
    assert.deepEqual(searchInvestigationEvidence(target,'chart'),[]);
    issue.value=null;assert.equal(captureAssistantIssue(),null);assert.equal(investigationEvidenceTarget.value,null);
  }finally{scope.stop();issuePackageSummaries.value=[];activeTab.value='home';}
});
