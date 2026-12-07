import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';
import {setImmediate} from 'node:timers/promises';
import {parseHTML} from 'linkedom';

const {window} = parseHTML('<html><body></body></html>');
Object.assign(globalThis, {
  window, document: window.document, Element: window.Element, SVGElement: window.SVGElement, CustomEvent: window.CustomEvent,
});
const {compileScript, parse} = await import('@vue/compiler-sfc');
const hook = registerHooks({load(url, context, next) {
  let source;
  if (url.endsWith('/PRBuildVerifierPanel.vue') || url.endsWith('/ImageLookupPanel.vue')) {
    const {descriptor} = parse(readFileSync(new URL(url), 'utf8'));
    source = compileScript(descriptor, {id: 'pr-image', inlineTemplate: true}).content;
  } else if (url.endsWith('.vue')) {
    source = 'export default {render: () => null}';
  } else if (url.endsWith('/store.js')) {
    source = `import {ref} from 'vue'; export const activeTab = ref('pr-builds');
      export const apiFetch = (...args) => globalThis.fetch(...args);`;
  } else return next(url, context);
  return {format: 'module', source, shortCircuit: true};
}});
const {default: Verifier} = await import('./PRBuildVerifierPanel.vue');
const {default: ImageLookup} = await import('./ImageLookupPanel.vue');
const {activeTab} = await import('./store.js');
hook.deregister();
const {createApp, h, nextTick} = await import('vue');
const digest = letter => 'sha256:' + letter.repeat(64);
const repository = 'registry.example:5000/team/server';
const observed = {
  found: true, reference: repository + ':head', digest: digest('a'), platformDigest: digest('b'),
  platform: 'linux/arm64/v8', match: {relation: 'equal'},
};

test('PR Image Check copies distinct observed references and opens the proved leaf in Image Lookup', async t => {
  const host = document.createElement('div');
  const app = createApp({render: () => [h(Verifier), h(ImageLookup)]});
  app.mount(host);
  t.after(() => app.unmount());
  const copied = [], inspected = [];
  window.runtime = {ClipboardSetText: text => copied.push(text)};
  let platform = 'linux/arm64';
  let server = observed;
  globalThis.fetch = async (url, options) => {
    if (url === '/api/pr-builds/verify') return Response.json({platform, tag: 'head', registries: [{registry: 'test', server, agent: {found: false}}]});
    assert.equal(url, '/api/images/inspect');
    inspected.push({tab: activeTab.value, ...JSON.parse(options.body)});
    return Response.json({digest: digest('b')});
  };
  const form = host.querySelector('.pr-search-form');
  const url = form.querySelector('input[type="url"]');
  url.value = 'https://github.com/rancher/rancher/pull/42';
  url.dispatchEvent(new window.Event('input'));
  const verify = async () => {
    activeTab.value = 'pr-builds';
    form.dispatchEvent(new window.Event('submit', {cancelable: true}));
    await setImmediate();
  };
  const button = label => [...host.querySelectorAll('.pr-workspace button')].find(el => el.textContent.trim() === label);
  await verify();
  button('Copy registry reference').click();
  button('Copy platform image').click();
  button('Copy evidence brief').click();
  await nextTick();
  assert.deepEqual(copied.slice(0, 2), [repository + '@' + digest('a'), repository + '@' + digest('b')]);
  assert.ok(copied[2].includes(`| Exact revision | linux/arm64/v8 | ${copied[1]} | ${copied[0]} |`));
  for (const label of ['Inspect server', 'Inspect this image']) {
    button(label).click();
    await setImmediate();
    assert.deepEqual(inspected.at(-1), {tab: 'images', reference: copied[1], platform: 'linux/arm64/v8', includeBuildYaml: true});
  }

  for (const partial of [{platformDigest: ''}, {platform: 'linux/amd64'}, {platform: ''}, {error: 'Platform not confirmed'}]) {
    server = {...observed, ...partial};
    await verify();
    assert.ok(button('Copy registry reference'));
    assert.equal(button('Copy platform image'), undefined);
    assert.equal(button('Inspect server'), undefined);
    assert.equal(button('Inspect this image'), undefined);
    assert.doesNotMatch(host.querySelector('.pr-matrix').textContent, /Exact revision/);
  }
  platform = '';
  server = {...observed, platform: ''};
  await verify();
  button('Copy evidence brief').click();
  await nextTick();
  assert.match(copied.at(-1), /Platform: Not recorded/);
  assert.doesNotMatch(copied.at(-1), /linux\/amd64|Exact revision/);
  assert.match(host.querySelector('.pr-evidence-path').textContent, /Platform not recorded/);
  assert.equal(inspected.length, 2);
});
