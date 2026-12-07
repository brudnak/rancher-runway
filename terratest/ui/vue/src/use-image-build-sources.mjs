import { computed, onBeforeUnmount, ref, watch } from "vue";
import { digestReference, rancherBuildSource } from "./image-workspace.mjs";
import { apiFetch, activeTab } from "./store.js";

export const sourceBatchSize = 12;

export function useImageBuildSources(candidateGroups, searchResponse) {
  const buildSourceFilter = ref("");
  const buildSources = ref(new Map());
  const checkingSources = ref(false);
  let sourceController;

  const sourceCandidates = computed(() => {
    const unique = new Map();
    for (const group of candidateGroups.value) {
      for (const tag of group.visibleTags) unique.set(tag.sourceKey, tag);
    }
    return [...unique.values()];
  });
  const uncheckedSources = computed(() => sourceCandidates.value.filter(tag => !buildSources.value.has(tag.sourceKey)));
  const failedSources = computed(() => sourceCandidates.value.filter(tag => buildSources.value.get(tag.sourceKey) === "Failed"));
  const displayGroups = computed(() => buildSourceFilter.value
    ? candidateGroups.value.map(group => ({
      ...group,
      visibleTags: group.visibleTags.filter(tag => buildSources.value.get(tag.sourceKey) === buildSourceFilter.value),
    })).filter(group => group.visibleTags.length || group.error)
    : candidateGroups.value);

  function stopSourceChecks() {
    sourceController?.abort();
    sourceController = null;
    checkingSources.value = false;
  }

  async function checkSources(candidates, limit = sourceBatchSize) {
    if (checkingSources.value || !candidates.length) return;
    const controller = new AbortController();
    sourceController = controller;
    checkingSources.value = true;
    const queue = candidates.slice(0, limit);
    async function worker() {
      while (queue.length && !controller.signal.aborted) {
        const tag = queue.shift();
        try {
          const response = await apiFetch("/api/images/inspect?view=source", {
            method: "POST",
            signal: controller.signal,
            body: JSON.stringify({ reference: tag.sourceReference, platform: tag.platform }),
          });
          const payload = await response.json();
          if (controller.signal.aborted) return;
          if (typeof payload.source !== "string" && !payload.primeHead) throw new Error("Missing image source response");
          buildSources.value.set(tag.sourceKey, rancherBuildSource(payload.source ?? payload.primeHead?.source));
        } catch {
          if (controller.signal.aborted) return;
          if (!buildSources.value.get(tag.sourceKey)) buildSources.value.set(tag.sourceKey, "Failed");
        }
      }
    }
    try {
      await Promise.all([worker(), worker(), worker()]);
    } finally {
      if (sourceController === controller) {
        sourceController = null;
        checkingSources.value = false;
      }
    }
  }

  function recordInspection(reference, platform, payload) {
    const source = rancherBuildSource(payload.primeHead?.source);
    const pinned = digestReference(reference, payload.digest);
    for (const tag of sourceCandidates.value) {
      if (tag.platform === platform && (tag.sourceReference === reference || tag.sourceReference === pinned)) {
        buildSources.value.set(tag.sourceKey, source);
      }
    }
  }

  watch(searchResponse, () => {
    stopSourceChecks();
    buildSources.value.clear();
  }, { flush: "sync" });

  watch([sourceCandidates, () => Boolean(buildSourceFilter.value), activeTab], () => {
    stopSourceChecks();
    if (buildSourceFilter.value && activeTab.value === "images") void checkSources(uncheckedSources.value);
  });

  onBeforeUnmount(stopSourceChecks);

  return {
    buildSourceFilter, buildSources, checkingSources, sourceCandidates,
    uncheckedSources, failedSources, checkSources, displayGroups, recordInspection,
  };
}
