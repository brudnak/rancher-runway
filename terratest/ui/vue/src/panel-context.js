import { computed, ref } from "vue";

// Token & Config retrieval
const setupData = JSON.parse(document.getElementById("control-panel-data")?.textContent || "{}");
export const token = setupData.token || "";
export const localMCPReady = setupData.localMCPReady === true;

export const state = ref(window.rancherControlPanelState || {});
export const appBuild = computed(() => state.value?.panel?.build || setupData.build || {});

export const refreshStatus = ref("Waiting for first refresh...");

// Helper: standard API fetch
export const apiFetch = async (path, options = {}) => {
  const response = await fetch(path, {
    ...options,
    headers: {
      "X-Control-Panel-Token": token,
      "Content-Type": "application/json",
      Accept: "application/json",
      ...(options.headers || {}),
    },
  });
  if (!response.ok) {
    const error = new Error((await response.text()).trim() || "Request failed.");
    error.status = response.status;
    throw error;
  }
  return response;
};
