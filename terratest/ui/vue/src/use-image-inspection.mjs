import { computed, nextTick, onBeforeUnmount, ref, shallowRef } from "vue";
import { apiFetch, activeTab } from "./store.js";
import { readImageJSON } from "./image-workspace.mjs";
import { captureImageObservation } from "./image-inspection-evidence.mjs";

export function useImageInspection(searched, searchLoading, recordInspection) {
  const selectedReference = ref("");
  const inspectPlatform = ref("linux/amd64");
  const inspectLoading = ref(false);
  const inspectError = ref("");
  const inspection = ref(null);
  const observation = shallowRef(null);
  const baseline = shallowRef(null);
  const detailPanel = ref(null);
  const detailFocus = ref(false);
  const recentInspections = ref([]);
  const detailVisible = computed(() => Boolean(selectedReference.value || inspectLoading.value || inspectError.value || inspection.value));
  let pending;
  let trigger;

  async function inspectReference(reference) {
    reference = String(reference || "").trim();
    if (!reference) return;
    if (!detailVisible.value) trigger = document.activeElement;
    if (!searched.value && !searchLoading.value) detailFocus.value = true;
    pending?.abort();
    const controller = new AbortController();
    pending = controller;
    const platform = inspectPlatform.value;
    selectedReference.value = reference;
    inspectLoading.value = true;
    inspectError.value = "";
    inspection.value = null;
    observation.value = null;
    await nextTick();
    if (controller.signal.aborted) return;
    detailPanel.value?.focus({ preventScroll: true });
    if (window.innerWidth < 1100) detailPanel.value?.scrollIntoView({ block: "start" });

    try {
      const payload = await readImageJSON(signal => apiFetch("/api/images/inspect", {
        method: "POST",
        signal,
        body: JSON.stringify({ reference, platform, includeBuildYaml: true }),
      }), controller, "Image inspection", 100000);
      if (pending !== controller || controller.signal.aborted) return;
      if (!payload || typeof payload !== "object" || Array.isArray(payload) || !payload.digest) {
        throw new Error("The image inspection returned an invalid response. Try again.");
      }
      const result = { ...payload, reference: payload.reference || reference };
      inspection.value = result;
      observation.value = captureImageObservation(result, platform, new Date().toISOString());
      recordInspection(reference, platform, payload);
      const older = recentInspections.value.filter(item => item.reference !== reference || item.platform !== platform);
      recentInspections.value = [{ reference, platform }, ...older].slice(0, 5);
    } catch (error) {
      if (pending === controller && error?.name !== "AbortError") {
        inspectError.value = error instanceof Error ? error.message : "Image inspection failed.";
      }
    } finally {
      if (pending === controller) inspectLoading.value = false;
    }
  }

  function closeDetails() {
    pending?.abort();
    pending = null;
    detailFocus.value = false;
    if (trigger?.isConnected && activeTab.value === "images") trigger.focus({ preventScroll: true });
    trigger = null;
    inspectLoading.value = false;
    inspectError.value = "";
    inspection.value = null;
    observation.value = null;
    selectedReference.value = "";
  }

  function reopenInspection(item) {
    inspectPlatform.value = item.platform;
    return inspectReference(item.reference);
  }

  onBeforeUnmount(() => {
    pending?.abort();
    pending = null;
  });

  return {
    selectedReference, inspectPlatform, inspectLoading, inspectError, inspection,
    observation, baseline, detailVisible, detailPanel, detailFocus, recentInspections,
    inspectReference, closeDetails, reopenInspection,
  };
}
