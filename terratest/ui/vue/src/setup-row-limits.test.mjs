import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { parseHTML } from 'linkedom';

const staticRoot = new URL('../../static/', import.meta.url);
const features = new URL('setup/', staticRoot);
const source = [
  ...readdirSync(features).sort().map(file => readFileSync(new URL(file, features), 'utf8')),
  readFileSync(new URL('interactive_setup.js', staticRoot), 'utf8'),
].join('\n');
const html = readFileSync(new URL('../../templates/interactive_setup.html', import.meta.url), 'utf8');

function openEditor(deploymentType, count) {
  const { window, document } = parseHTML(html);
  document.getElementById('setup-data').textContent = JSON.stringify({
    embedded: true, deploymentType, versions: Array(count).fill('v2.16.0'),
  });
  runInNewContext(`(() => {\n${source}\n})()`, {
    document, window, AbortController, URLSearchParams, queueMicrotask, setTimeout, clearTimeout,
    fetch: async () => ({ ok: true, json: async () => ({ ready: true, items: [] }) }),
    EventSource: class { close() {} },
  });
  const root = document.getElementById('interactiveSetupRoot');
  const notify = (name, detail) => root.dispatchEvent(new window.CustomEvent(name, { detail }));
  return { document, notify };
}

for (const [deployment, limit, label] of [
  ['linode-docker-cattle', 6, /Linode Docker setup supports up to 6/],
  ['hosted-tenant-k3s', 4, /Hosted tenant K3s supports up to 4/],
]) {
  test(`${deployment} keeps its row limit through startup and lifecycle refresh`, () => {
    const { document, notify } = openEditor(deployment, limit);
    const button = document.getElementById('addBtn');
    assert.equal(button.disabled, true);
    assert.match(button.title, /Startup/);
    notify('rancher-control-panel-booting', { booting: false });
    assert.equal(button.disabled, true);
    assert.equal(button.getAttribute('aria-disabled'), 'true');
    assert.match(button.title, label);

    document.querySelector(`button[data-remove-index="${limit - 1}"]`).click();
    assert.equal(button.disabled, false);
    notify('rancher-control-panel-lifecycle', { busy: true });
    assert.equal(button.disabled, true);
    notify('rancher-control-panel-lifecycle', { busy: false });
    assert.equal(button.disabled, false);
    button.click();
    assert.equal(document.querySelectorAll('#rows input[data-index]').length, limit);
    assert.equal(button.disabled, true);
    assert.match(button.title, label);
  });
}
