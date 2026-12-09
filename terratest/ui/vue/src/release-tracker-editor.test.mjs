import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {setImmediate} from 'node:timers/promises';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {window, document:window.document, Element:window.Element, SVGElement:window.SVGElement,
  Document:window.Document, CustomEvent:window.CustomEvent, localStorage:{getItem:() => null}});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  if (!url.endsWith('.vue')) return next(url, context);
  let source = 'export default {render: () => null}';
  if (url.endsWith('/ReleaseTrackers.vue') || url.endsWith('/TrackerWorkQueue.vue') || url.endsWith('/AddIssueToTracker.vue') || url.endsWith('/DailyReadinessPanel.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id:'release-trackers', inlineTemplate:true}).content;
  }
  return {format:'module', source, shortCircuit:true};
}});
window.setInterval = () => 0;
window.location = new URL('http://runway.test/');
const {default:ReleaseTrackers} = await import('./ReleaseTrackers.vue');
const {default:AddIssueToTracker} = await import('./AddIssueToTracker.vue');
const {default:TrackerWorkQueue} = await import('./TrackerWorkQueue.vue');
const {changeTracker, loadTrackers, trackerBusy, trackerAction, selectedTracker} = await import('./release-trackers-store.mjs');
const {dailyReadiness} = await import('./daily-readiness-store.mjs');
const {myWorkSnapshot} = await import('./my-work-store.mjs');
const {createApp, h, nextTick, reactive} = await import('vue');
hook.deregister();

const tracker = {
  id:'release-1', name:'Saved release', month:'2026-12', milestones:[], holidays:[],
  checkpoints:Array.from({length:9}, (_, index) => ({
    id:String(index), name:'Checkpoint ' + index, date:'2026-12-10', milestone:'',
  })),
};

for (const [view, compact, alternate] of [
  ['Home', false, 'View all 9 dates'],
  ['My Work', true, 'Link a GitHub milestone'],
]) {
  test(view + ' preserves a tracker draft when another tracker offers an edit shortcut', async t => {
    globalThis.fetch = async () => Response.json({trackers:[tracker]});
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp(ReleaseTrackers, {compact});
    app.mount(host);
    t.after(() => {app.unmount(); host.remove();});
    await setImmediate();
    const button = label => [...host.querySelectorAll('button')].find(el => el.textContent.trim() === label);
    assert.equal(button(alternate).disabled, false);
    button('+ Add tracker').click();
    await nextTick();
    const input = host.querySelector('input[placeholder="October 2026"]');
    input.value = 'Unsaved planning notes';
    input.dispatchEvent(new window.Event('input'));
    await nextTick();
    if (!button(alternate).disabled) button(alternate).click();
    await nextTick();
    assert.equal(host.querySelector('.rt-editor legend').textContent, 'New release tracker');
    assert.equal(host.querySelector('input[placeholder="October 2026"]').value, 'Unsaved planning notes');
    assert.equal(button(alternate).disabled, true);
    button('Cancel').click();
    await nextTick();
    assert.equal(button(alternate).disabled, false);
    button(alternate).click();
    await nextTick();
    assert.equal(host.querySelector('.rt-editor legend').textContent, 'Edit release tracker');
  });
}

function mount(t, component, props) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(component, props);
  app.mount(host);
  t.after(() => {app.unmount(); host.remove();});
  return host;
}

const button = (host, label) => [...host.querySelectorAll('button')].find(el => el.textContent.trim() === label);
const submit = host => host.querySelector('.rt-editor').dispatchEvent(new window.Event('submit'));

test('both tracker upload controls offer the Confluence Word export and omit PDF', async t => {
  globalThis.fetch = async () => Response.json({trackers:[tracker]});
  const host = mount(t, ReleaseTrackers);
  await setImmediate();

  for (const action of ['+ Add tracker', 'Edit']) {
    button(host, action).click();
    await nextTick();
    if (action === 'Edit') {
      button(host, 'Import plan').click();
      await nextTick();
    }
    const upload = host.querySelector('input[type=file]');
    assert.ok(upload);
    const formats = upload.getAttribute('accept').split(',');
    assert.ok(formats.includes('.doc') && formats.includes('.docx'));
    assert.ok(!formats.includes('.pdf'));
    assert.match(host.querySelector('.rt-editor').textContent, /Tentative Release Planning document from Confluence as a Word file/);
    button(host, 'Cancel').click();
    await nextTick();
  }
});

test('a conflicting save preserves the draft and cannot overwrite or delete the changed tracker after reload', async t => {
  let saved = {...tracker, notes:'Initial notes'};
  let revision = 'one';
  const writes = [];
  globalThis.fetch = async (path, options) => {
    if (path === '/api/issue-packages') return Response.json({packages:[]});
    if (options.method === 'POST') {
      const body = JSON.parse(options.body);
      writes.push(body);
      if (body.revision !== revision) return new Response('Trackers changed; reload before saving.', {status:409});
      saved = body.tracker;
    }
    return Response.json({trackers:[saved], revision});
  };
  const host = mount(t, ReleaseTrackers);
  await setImmediate();
  button(host, 'Edit').click();
  await nextTick();
  const notes = host.querySelector('textarea[placeholder^="Release context"]');
  notes.value = 'My unsaved work';
  notes.dispatchEvent(new window.Event('input'));

  saved = {...tracker, notes:'Newer notes from another window'};
  revision = 'two';
  submit(host);
  await setImmediate();
  assert.equal(writes[0].revision, 'one');
  assert.match(host.querySelector('[role=alert]').textContent, /changed/i);
  assert.equal(notes.value, 'My unsaved work');

  button(host, 'Reload saved trackers').click();
  await setImmediate();
  assert.equal(button(host, 'Save & load release issues').disabled, true);
  assert.equal(button(host, 'Delete tracker').disabled, true);
  assert.match(host.querySelector('.rt-editor [role=alert]').textContent, /Your edits are still here/);
  submit(host);
  await setImmediate();
  assert.equal(writes.length, 1);
  assert.equal(saved.notes, 'Newer notes from another window');
  assert.equal(notes.value, 'My unsaved work');

  button(host, 'Cancel').click();
  await nextTick();
  button(host, 'Edit').click();
  await nextTick();
  assert.equal(host.querySelector('textarea[placeholder^="Release context"]').value, 'Newer notes from another window');
  assert.equal(button(host, 'Save & load release issues').disabled, false);
});

test('reloading an unrelated tracker change keeps the original draft editable', async t => {
  let revision = 'one', extra = [];
  const writes = [];
  globalThis.fetch = async (path, options) => {
    if (path === '/api/issue-packages') return Response.json({packages:[]});
    if (options.method === 'POST') writes.push(JSON.parse(options.body));
    return Response.json({trackers:[tracker, ...extra], revision});
  };
  const host = mount(t, ReleaseTrackers);
  await setImmediate();
  button(host, 'Edit').click();
  await nextTick();
  extra = [{...tracker, id:'other', name:'Other release'}];
  revision = 'two';
  button(host, 'Reload saved trackers').click();
  await setImmediate();
  assert.equal(button(host, 'Save & load release issues').disabled, false);
  submit(host);
  await setImmediate();
  assert.equal(writes[0].revision, 'two');
  assert.equal(host.querySelector('.rt-editor'), null);
});

test('two tracker actions waiting on the same load make a single write', async () => {
  const writes = [];
  const deferred = Promise.withResolvers();
  globalThis.fetch = async (path, options) => {
    if (path === '/api/issue-packages') return Response.json({packages:[]});
    if (options.method !== 'POST') return deferred.promise;
    writes.push(JSON.parse(options.body));
    return Response.json({revision:'three', trackers:[tracker]});
  };
  const loading = loadTrackers();
  const first = changeTracker('refresh', tracker);
  const second = changeTracker('refresh', tracker);
  assert.equal(trackerBusy.value, true);
  assert.equal(trackerAction.value, 'refresh:release-1');
  assert.equal(await second, false);
  deferred.resolve(Response.json({revision:'two', trackers:[tracker]}));
  await loading;
  assert.equal(await first, true);
  assert.deepEqual(writes.map(write => [write.action, write.revision]), [['refresh', 'two']]);
  assert.equal(trackerBusy.value, false);
});

test('Home milestone and whole-release links reopen the group and scope the correct queue', async t => {
  function link(number) {
    return {
      config:{repo:'rancher/rancher', milestone:number},
      snapshot:{milestone:{title:'Milestone '+number}, issues:[{
        number, state:'open', title:'Issue '+number, html_url:'https://github.com/rancher/rancher/issues/'+number,
      }]},
    };
  }
  const first = {...tracker, id:'first', name:'First release', milestones:[link(1),link(2)]};
  const second = {...tracker, id:'second', name:'Second release', milestones:[link(3)]};
  globalThis.fetch = async () => Response.json({revision:'one', trackers:[first, second]});
  const home = mount(t, ReleaseTrackers);
  await setImmediate();
  button(home, 'Milestone 2').click();
  const work = mount(t, {render:() => h(ReleaseTrackers, {compact:true}, {
    tracker:({tracker}) => h(TrackerWorkQueue, {tracker}),
  })});
  await setImmediate();
  const group = work.querySelector('.rt-group');
  const issues = () => [...group.querySelectorAll('.mw-issue-title')].map(el => el.textContent);
  assert.deepEqual(issues(), ['Issue 2']);

  button(group, 'All release lines').click();
  await nextTick();
  button(home, 'Milestone 2').click();
  await nextTick();
  assert.deepEqual(issues(), ['Issue 2']);

  group.querySelector('.rt-expand').click();
  await nextTick();
  assert.equal(group.querySelector('.mw-issue-title'), null);
  button(home, 'Open work →').click();
  await nextTick();
  assert.equal(group.querySelector('.rt-expand').getAttribute('aria-expanded'), 'true');
  assert.deepEqual(issues(), ['Issue 1', 'Issue 2']);

  button(home, 'Milestone 3').click();
  await nextTick();
  assert.deepEqual(issues(), ['Issue 1', 'Issue 2']);
  assert.equal(work.querySelectorAll('.rt-group')[1].querySelector('.mw-issue-title').textContent, 'Issue 3');
});

test('direct links also show archived queues while normal selection clears on archive or deletion', async t => {
  let saved = {...tracker, milestones:[{
    config:{repo:'rancher/rancher', milestone:5}, snapshot:{milestone:{title:'Archived line'}, issues:[]},
  }]};
  globalThis.fetch = async () => Response.json({revision:'one', trackers:saved ? [saved] : []});
  const home = mount(t, ReleaseTrackers);
  await setImmediate();
  selectedTracker.value = saved.id;
  saved = {...saved, archived:true};
  await loadTrackers();
  assert.equal(selectedTracker.value, '');

  const archived = home.querySelector('.rt-heading input[type=checkbox]');
  archived.checked = true;
  archived.dispatchEvent(new window.Event('change'));
  await nextTick();
  button(home, 'Open work →').click();
  await loadTrackers();
  assert.equal(selectedTracker.value, saved.id);
  const work = mount(t, {render:() => h(ReleaseTrackers, {compact:true}, {
    tracker:({tracker}) => h(TrackerWorkQueue, {tracker}),
  })});
  await setImmediate();
  assert.equal(work.querySelector('.rt-expand').getAttribute('aria-expanded'), 'true');
  assert.equal(work.querySelector('.rt-group .mw-release-radar h2') !== null, true);

  selectedTracker.value = saved.id;
  saved = null;
  await loadTrackers();
  assert.equal(selectedTracker.value, '');
  assert.equal(work.querySelector('.rt-group'), null);
});

test('an individually added issue stays visible when returning to a previously filtered tracker', async t => {
  const issue = {number:42, state:'open', title:'Individually added', html_url:'https://github.com/rancher/rancher/issues/42'};
  const linked = {number:1, state:'open', title:'Linked issue', html_url:'https://github.com/rancher/rancher/issues/1'};
  const release = {...tracker, milestones:[{
    config:{repo:'rancher/rancher', milestone:1}, snapshot:{milestone:{title:'Release line'}, issues:[linked]},
  }], issues:[{repo:'rancher/rancher', number:42, snapshot:issue}]};
  globalThis.fetch = async () => Response.json({revision:'one', trackers:[release]});
  const home = mount(t, ReleaseTrackers);
  await setImmediate();
  button(home, 'Release line').click();
  const queue = mount(t, TrackerWorkQueue, {tracker:release});
  assert.deepEqual([...queue.querySelectorAll('.mw-issue-title')].map(el => el.textContent), ['Linked issue']);

  const add = mount(t, AddIssueToTracker, {issue:{url:issue.html_url, title:issue.title, number:42}});
  button(add, 'Add to release tracker').click();
  await setImmediate();
  button(add, 'View in My Work →').click();
  await nextTick();
  assert.deepEqual([...queue.querySelectorAll('.mw-issue-title')].map(el => el.textContent), ['Individually added', 'Linked issue']);
});


test('a release queue can start and rescan its own briefing without an individual milestone intake', async t => {
  const issue = {number:42, state:'open', title:'Release issue', html_url:'https://github.com/rancher/rancher/issues/42'};
  const release = {...tracker, issues:[{repo:'rancher/rancher', number:42, snapshot:issue}]};
  const saved = {trackerId:release.id, milestone:release.name, status:'completed', total:1,
    startedAt:'2026-12-08T18:00:00Z', entries:[{issueUrl:issue.html_url, number:42, title:issue.title, verdict:'pending'}]};
  const requests = [];
  globalThis.fetch = async (path, options) => {
    requests.push({path, ...JSON.parse(options.body)});
    return Response.json({report:saved});
  };
  dailyReadiness.value = {report:{...saved, trackerId:'another-release'}};
  t.after(() => {dailyReadiness.value = {enabled:false, report:null};});
  const host = mount(t, TrackerWorkQueue, {tracker:release});
  assert.equal(host.querySelector('.daily-panel'), null);

  button(host, 'Scan release readiness').click();
  await setImmediate();
  const panel = host.querySelector('.daily-panel');
  assert.match(panel.querySelector('.daily-meta').textContent, /Saved releaseRelease tracker/);
  assert.match(panel.querySelector('.daily-list').textContent, /Release issue/);
  const rescan = button(panel, 'Scan now');
  assert.equal(rescan.disabled, false);
  rescan.click();
  await setImmediate();
  assert.deepEqual(requests.map(({path, action, trackerId}) => [path, action, trackerId]), [
    ['/api/issue-readiness/daily', 'scan', release.id],
    ['/api/issue-readiness/daily', 'scan', release.id],
  ]);
});


for (const scope of ['tracker', 'milestone']) {
  test(scope + ' briefing recognizes added issues and respects newer scan evidence', async t => {
    const config = {repo:'rancher/rancher', milestone:1, scope:'all'};
    const makeIssue = number => ({number, state:'open', labels:[], title:'Issue '+number,
      updated_at:'2026-12-07T10:00:00Z', html_url:'https://github.com/rancher/rancher/issues/'+number});
    const snapshot = reactive({config, milestone:{number:1,title:'Line'}, issues:[makeIssue(1), makeIssue(2), makeIssue(3)]});
    const isTracker = scope === 'tracker';
    const props = isTracker ? {tracker:{...tracker, milestones:[{config, snapshot}]}} : {snapshot};
    const startedAt = '2026-12-08T10:00:00Z';
    myWorkSnapshot.value = isTracker ? null : snapshot;
    dailyReadiness.value = {report:{config, trackerId:isTracker ? tracker.id : undefined, startedAt,
      entries:snapshot.issues.map(issue => ({title:issue.title, number:issue.number, issueUrl:issue.html_url,
        closed:issue.number === 2, qaNone:issue.number === 3, verdict:'pending'})),
      status:'completed', total:3, milestone:isTracker ? tracker.name : snapshot.milestone.title}};
    t.after(() => {dailyReadiness.value = {enabled:false, report:null}; myWorkSnapshot.value = null;});
    const host = mount(t, TrackerWorkQueue, props);
    const panel = host.querySelector('.daily-panel');
    const changed = () => panel.textContent.includes('Your issue list has changed');
    assert.equal(changed(), false);

    snapshot.issues.push(makeIssue(4));
    await nextTick();
    assert.equal(changed(), true);
    snapshot.issues.pop();
    await nextTick();
    assert.equal(changed(), false);
    snapshot.issues[1].updated_at = '2026-12-09T10:00:00Z';
    await nextTick();
    assert.equal(changed(), true);

    snapshot.issues[0].state = 'closed';
    snapshot.issues[1].state = 'closed';
    snapshot.issues[2].labels = [{name:'QA/None'}];
    await nextTick();
    assert.equal(changed(), true);
    assert.equal(button(panel, 'Scan now').disabled, isTracker);
    assert.equal(!!button(host, isTracker ? 'Scan release readiness' : 'Scan milestone readiness'), !isTracker);
  });
}
