import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { registerHooks } from "node:module";
import test from "node:test";
import { parseHTML } from "linkedom";

const { window } = parseHTML("<html><body></body></html>");
Object.assign(globalThis, { window, document: window.document, Element: window.Element, SVGElement: window.SVGElement });
const { compileScript, parse } = await import("@vue/compiler-sfc");
const hook = registerHooks({ load(url, context, next) {
  let source;
  if (["/ImageLookupPanel.vue", "/ImageLookupResultGroup.vue", "/ImageInspectionDetails.vue", "/ImageInspectionComparison.vue"].some(path => url.endsWith(path))) {
    const { descriptor } = parse(readFileSync(new URL(url), "utf8"));
    source = compileScript(descriptor, { id: "lookup", inlineTemplate: true }).content;
  } else if (url.endsWith(".vue")) {
    source = "export default {render: () => null}";
  } else if (url.endsWith("/store.js")) {
    source = "import {ref} from 'vue'; export const activeTab = ref('images'); export const apiFetch = (...args) => globalThis.fetch(...args);";
  } else return next(url, context);
  return { format: "module", source, shortCircuit: true };
}});
const { default: Panel } = await import("./ImageLookupPanel.vue");
const { searchRegistryTags } = await import("./image-lookup-search.mjs");
const { captureImageObservation, compareImageObservations } = await import("./image-inspection-evidence.mjs");
const { createApp, nextTick } = await import("vue");
hook.deregister();

const flush = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick(); };

function group(repository, count) {
  const tags = Array.from({ length: count }, (_, i) => ({
    name: i + 1 === count ? "v2.17-head" : `v2.16-head-build-${i + 1}`,
    channel: "head",
  }));
  return { registry: "docker.io", repository, tags, matched: count, scanned: count };
}

function mount(t, groups, inspect) {
  const calls = [];
  globalThis.fetch = async (url, options) => {
    const body = JSON.parse(options.body);
    calls.push({ url, body });
    if (url !== "/api/images/search") return { json: async () => inspect(url, body) };
    return { json: async () => ({ groups }) };
  };
  const host = document.createElement("div");
  const app = createApp(Panel);
  app.mount(host);
  t.after(() => app.unmount());
  return { host, calls };
}

function search(host) {
  host.querySelector("form").dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
  return flush();
}

const rows = group => [...group.querySelectorAll(".il-image-title")].map(button => button.textContent);
const more = group => group.querySelector("button[aria-label^='Show ']");
const groups = host => [...host.querySelectorAll(".il-results > article")];

test("each repository initially renders 20 rows and reveals the rest without another registry request", async t => {
  const { host, calls } = mount(t, [group("rancher/rancher", 45), group("rancher/rancher-agent", 24)]);
  await search(host);
  const [server, agent] = groups(host);
  assert.equal(rows(server).length, 20);
  assert.equal(rows(agent).length, 20);
  assert.match(server.textContent, /20 of 45 shown/);
  more(server).click();
  await nextTick();
  assert.equal(rows(server).length, 40);
  assert.equal(rows(agent).length, 20);
  assert.match(more(server).textContent, /5 more/);
  more(server).click();
  await nextTick();
  assert.equal(rows(server).length, 45);
  assert.equal(rows(server).at(-1), "v2.17-head");
  assert.equal(more(server), null);
  assert.equal(calls.length, 1);
  await search(host);
  assert.equal(rows(groups(host)[0]).length, 20);
  assert.equal(calls.length, 2);
});

test("filters and ordering include matches beyond the first visible page", async t => {
  const { host, calls } = mount(t, [group("rancher/rancher", 45)]);
  await search(host);
  const sort = host.querySelector("select[aria-label='Sort image tags']");
  for (const option of sort.options) option.selected = false;
  sort.querySelector('[value="tag-desc"]').selected = true;
  sort.dispatchEvent(new window.Event("change", { bubbles: true }));
  await flush();
  assert.equal(calls.at(-1).body.sortBy, "tag");
  assert.equal(rows(groups(host)[0])[0], "v2.17-head");

  const patch = host.querySelector('input[placeholder="2.15 or 2.15.1"]');
  patch.value = "2.17";
  patch.dispatchEvent(new window.Event("input", { bubbles: true }));
  await flush();
  assert.deepEqual(rows(groups(host)[0]), ["v2.17-head"]);
  assert.equal(more(groups(host)[0]), null);
  assert.equal(calls.length, 2);
});

test("source checks can find an image beyond the initial page and its row keeps the exact reference", async t => {
  const target = "docker.io/rancher/rancher:v2.17-head";
  const { host, calls } = mount(t, [group("rancher/rancher", 24)], (url, body) => {
    if (url === "/api/images/inspect?view=source") {
      return { source: body.reference === target ? "https://github.com/rancher/rancher" : "https://github.com/rancher/rancher-prime" };
    }
    assert.equal(url, "/api/images/inspect");
    return { digest: "sha256:" + "a".repeat(64) };
  });
  await search(host);
  const select = host.querySelector('select[title^="Filter loaded tags"]');
  for (const option of select.options) option.selected = false;
  select.querySelector('[value="Community"]').selected = true;
  select.dispatchEvent(new window.Event("change", { bubbles: true }));
  await flush();
  assert.equal(groups(host).length, 0);
  const nextBatch = [...host.querySelectorAll("button")].find(button => button.textContent.trim() === "Check next 12");
  nextBatch.click();
  await flush();
  const [result] = groups(host);
  assert.deepEqual(rows(result), ["v2.17-head"]);
  assert.equal(calls.filter(call => call.url.endsWith("view=source")).length, 24);
  result.querySelector(".il-image-title").click();
  await flush();
  assert.equal(calls.at(-1).url, "/api/images/inspect");
  assert.equal(calls.at(-1).body.reference, target);
});

test("older search APIs retry supported fields and expand only an empty moving selector result", async () => {
  const sent = [];
  globalThis.fetch = async (_, { body }) => {
    const fields = JSON.parse(body);
    sent.push(fields);
    if ("scanMode" in fields) throw new Error('unknown field "scanMode"');
    const tags = fields.query.endsWith("-head") ? [] : [{ name: "v2.16.0-aaaaaaa-head" }];
    return { json: async () => ({ groups: [{ tags }] }) };
  };
  const query = "stgregistry.suse.com/rancher/rancher-server:v2.16.0-head";
  const request = { registry: "all", repository: "all", query, limit: 200, includeArtifacts: false, scanMode: "complete" };
  const result = await searchRegistryTags(request, new AbortController());
  assert.equal(sent.length, 3);
  assert.equal("scanMode" in sent[1], false);
  assert.equal(sent[2].query, query.replace(/head$/, ""));
  assert.equal(result.legacyRequestFallback, true);
  assert.equal(result.aliasFallbackExpanded, true);
  assert.equal(result.groups[0].tags[0].name, "v2.16.0-aaaaaaa-head");
});

test("pinning compares two observations of a moving tag without fetching the baseline again", async t => {
  const digest = char => "sha256:" + char.repeat(64);
  const first = {
    digest: digest("a"), selectedManifestDigest: digest("1"), selectedPlatform: "linux/amd64",
    platform: "linux/amd64",
    platforms: [{ os: "linux", architecture: "amd64", digest: digest("1") }],
    config: { os: "linux", architecture: "amd64", digest: digest("3"),
      env: ['CATTLE_WEBHOOK_VERSION="1.0"'], labels: { "org.opencontainers.image.revision": "first-revision" } },
  };
  const second = {
    ...first, digest: digest("b"), selectedManifestDigest: digest("2"),
    platforms: [{ os: "linux", architecture: "amd64", digest: digest("2") }],
    config: { ...first.config, env: [], labels: { "io.rancher.webhook.version": "1.1" } },
  };
  const otherPlatform = { ...second, selectedPlatform: "linux/arm64", config: { ...second.config, architecture: "arm64" } };
  const replies = [first, second, otherPlatform];
  const { host, calls } = mount(t, [group("rancher/rancher", 1)], (url, body) => {
    assert.equal(url, "/api/images/inspect");
    assert.equal(body.reference, "docker.io/rancher/rancher:v2.17-head");
    assert.equal(body.platform, "linux/amd64");
    return replies.shift();
  });
  const button = label => [...host.querySelectorAll("button")].find(b => b.textContent.trim() === label);
  const comparison = () => host.querySelector('[aria-label="Compare inspections"]');
  const field = name => [...comparison().querySelectorAll("tr")].find(tr => tr.querySelector("th")?.textContent.startsWith(name));
  await search(host);
  groups(host)[0].querySelector(".il-image-title").click();
  await flush();
  button("Pin this inspection").click();
  await flush();
  assert.match(comparison().textContent, /Inspection pinned/);
  assert.equal(calls.length, 2);
  host.querySelector('[aria-label="Close image details"]').click();
  await flush();
  groups(host)[0].querySelector(".il-image-title").click();
  await flush();
  assert.equal(calls.length, 3);
  assert.equal(field("Reference digest").querySelector("span").textContent, "Changed");
  assert.deepEqual([...field("Reference digest").querySelectorAll("td")].map(td => td.textContent), [first.digest, second.digest]);
  assert.equal(field("Platform manifest digest").querySelector("span").textContent, "Changed");
  assert.equal(field("Configuration digest").querySelector("span").textContent, "Unchanged");
  assert.equal(field("Source revision").querySelector("span").textContent, "Unavailable");
  assert.equal(field("OSS revision").querySelector("span").textContent, "Unavailable");
  assert.deepEqual([...field("Webhook version").querySelectorAll("td")].map(td => td.textContent), ["1.0", "1.1"]);
  button("Refresh details").click();
  await flush();
  assert.equal(calls.length, 4);
  assert.match(comparison().textContent, /Requested linux\/amd64 · Observed linux\/arm64/);
  assert.match(comparison().textContent, /does not confirm the requested platform/);
  assert.equal(field("Configuration digest").querySelector("span").textContent, "Not compared");
  assert.equal(field("Reference digest").querySelector("span").textContent, "Changed");
  button("Pin current instead").click();
  await flush();
  assert.match(comparison().textContent, /Inspection pinned/);
  button("Clear pin").click();
  await flush();
  assert.ok(button("Pin this inspection"));
  assert.equal(calls.length, 4);
});


test("comparison honors the resolved manifest identity and confirmed ARM variant", () => {
  const config = { os: "linux", architecture: "arm64", digest: "config-a" };
  const response = {
    reference: "rancher/rancher:head", digest: "index", config,
    platforms: [{ ...config, variant: "v8", digest: "top-level-index" }],
    selectedManifestDigest: "leaf-a", selectedPlatform: "linux/arm64/v8",
  };
  const first = captureImageObservation(response, "linux/arm64", "2026-01-01");
  const second = captureImageObservation({
    ...response, selectedPlatform: "linux/arm64/v9", selectedManifestDigest: "leaf-b",
  }, "linux/arm64", "2026-01-02");
  assert.equal(first.platform, "linux/arm64/v8");
  assert.equal(first.manifest, "leaf-a");
  const comparison = compareImageObservations(first, second);
  assert.match(comparison.platformWarning, /different platforms/);
  assert.equal(comparison.rows.find(row => row.key === "manifest").status, "Not compared");
  const older = captureImageObservation({
    ...response, selectedPlatform: undefined, selectedManifestDigest: undefined,
  }, "linux/arm64", "2026-01-03");
  assert.equal(older.manifest, "");
  assert.match(compareImageObservations(first, older).platformWarning, /could not be confirmed/);
});
