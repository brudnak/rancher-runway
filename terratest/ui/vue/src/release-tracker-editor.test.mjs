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
  if (url.endsWith('/ReleaseTrackers.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id:'release-trackers', inlineTemplate:true}).content;
  }
  return {format:'module', source, shortCircuit:true};
}});
window.setInterval = () => 0;
window.location = new URL('http://runway.test/');
const {default:ReleaseTrackers} = await import('./ReleaseTrackers.vue');
const {createApp, nextTick} = await import('vue');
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
