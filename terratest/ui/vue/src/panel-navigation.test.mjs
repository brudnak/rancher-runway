import test from 'node:test';
import assert from 'node:assert/strict';
import { parseHTML } from 'linkedom';
import { workspaceTools, toolGroups } from './home-workspace.mjs';
import { primaryNavigationTools, navigationGroups, navigationGroup, matchingNavigationGroups, navigationFocusIndex, isComposingKey, workspaceShortcutAvailable, navigationActivityLabels } from './panel-navigation.mjs';

test('the navigation contains every Home workspace exactly once in the same hierarchy', () => {
 const ids = [...primaryNavigationTools.map(tool=>tool.id),...navigationGroups.flatMap(group => group.tabs.map(tab => tab.id))];
 assert.deepEqual([...ids].sort(), workspaceTools.map(tool => tool.id).sort());
 assert.equal(new Set(ids).size, ids.length);
 assert.deepEqual(navigationGroups.map(group => group.id), toolGroups.map(group => group.id));
 assert.equal(navigationGroup('cache').id, 'investigate');
 assert.equal(navigationGroup('home'), undefined);
 assert.equal(navigationGroup('my-work'), undefined);
 assert.deepEqual(primaryNavigationTools.map(tool=>tool.id), ['my-work']);
});
test('group menus narrow browsing, while search always finds tools across the whole app', () => {
 assert.deepEqual(matchingNavigationGroups('', 'operate').map(group => group.id), ['operate']);
 assert.deepEqual(matchingNavigationGroups('sqlite', 'operate').flatMap(group => group.tabs.map(tab => tab.id)), ['cache','steve']);
 assert.deepEqual(matchingNavigationGroups('  PR   image  ').flatMap(group => group.tabs.map(tab => tab.id)), ['pr-builds','images']);
 assert.equal(matchingNavigationGroups('no-such-workspace').length, 0);
 assert.ok(!matchingNavigationGroups('', 'investigate').flatMap(group=>group.tabs).some(tool=>tool.id==='my-work'));
 assert.ok(matchingNavigationGroups('my work').flatMap(group=>group.tabs).some(tool=>tool.id==='my-work'));
 assert.equal(matchingNavigationGroups('').flatMap(group => group.tabs).length, workspaceTools.length);
});
test('keyboard navigation wraps focus, supports boundaries, and leaves activation to Enter or Space', () => {
 assert.equal(navigationFocusIndex('ArrowDown', 4, 5), 0);
 assert.equal(navigationFocusIndex('ArrowUp', 0, 5), 4);
 assert.equal(navigationFocusIndex('Home', 2, 5), 0);
 assert.equal(navigationFocusIndex('End', 2, 5), 4);
 assert.equal(navigationFocusIndex('Enter', 2, 5), null);
 assert.equal(navigationFocusIndex(' ', 2, 5), null);
 assert.equal(navigationFocusIndex('ArrowDown', 0, 0), null);
});

test('workspace shortcuts leave native and custom dialogs in control of the keyboard', t => {
  const { document } = parseHTML('<body><dialog></dialog><div aria-modal="true" hidden></div></body>');
  const previous = globalThis.document;
  globalThis.document = document;
  t.after(() => { if (previous === undefined) delete globalThis.document; else globalThis.document = previous; });
  // linkedom has no layout, so emulate the relevant visible and hidden rectangles.
  for (const element of document.querySelectorAll('dialog, [aria-modal]')) {
    element.getClientRects = () => element.hidden ? [] : [{}];
  }
  const picker = document.querySelector('dialog');
  assert.equal(workspaceShortcutAvailable({}), true);
  picker.setAttribute('open', '');
  assert.equal(workspaceShortcutAvailable({}), false);
  picker.removeAttribute('open');
  const confirmation = document.querySelector('[aria-modal]');
  confirmation.removeAttribute('hidden');
  assert.equal(workspaceShortcutAvailable({}), false);
  confirmation.hidden = true;
  assert.equal(workspaceShortcutAvailable({}), true);
  assert.equal(workspaceShortcutAvailable({ defaultPrevented: true }), false);
});

test('search accepts IME confirmation keys without activating workspace navigation', () => {
  assert.equal(isComposingKey({ key: 'Enter', isComposing: true }), true);
  assert.equal(isComposingKey({ key: 'Enter', keyCode: 229, isComposing: false }), true);
  assert.equal(isComposingKey({ key: 'Enter', keyCode: 13, isComposing: false }), false);
});

test('workspace activity follows concurrent run stages and legacy cleanup into the relevant workspace', () => {
  const records = [
    { runId: 'a', operation: 'readiness', running: true },
    { runId: 'b', operation: 'downstream', running: true },
    { runId: 'c', operation: 'setup', running: false },
  ];
  const state = { runOperations: records, setup: { runId: 'c', running: true }, cleanupBatch: { running: true } };
  assert.deepEqual(navigationActivityLabels(state), {
    runs: 'Readiness checks running, Downstream provisioning running',
    destroy: 'Batch destroy running',
  });
  assert.deepEqual(navigationActivityLabels({ setup: { running: true } }), { setup: 'AWS setup running' });
  assert.deepEqual(navigationActivityLabels({}), {});
});
