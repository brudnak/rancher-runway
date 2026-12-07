import { reactive, ref } from "vue";
import { apiFetch, refreshStatus } from "./panel-context.js";
import { writeTextToClipboard } from "./clipboard.js";

// Upgrade command warning notice state
export const upgradeCommandModalOpen = ref(false);

// Action trackers (to disable individual buttons when busy)
export const activeDownloadClusterId = ref("");
export const activeCopyClusterId = ref("");
export const activeCopyHelmClusterId = ref("");
export const activeCopyHelmUpgradeClusterId = ref("");
export const activeOpenKubeconfigPathClusterId = ref("");
export const activeCopyKubeconfigPathClusterId = ref("");
export const activeCopyLinodeIPClusterId = ref("");

// Clipboard copy helpers
export const copyTextToClipboard = async (text, successMessage) => {
  const value = String(text || "").trim();
  if (!value) {
    refreshStatus.value = "No value is available to copy yet.";
    return false;
  }
  try {
    await writeTextToClipboard(value);
    refreshStatus.value = successMessage;
    return true;
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Failed to copy to clipboard.";
    return false;
  }
};

// Path operations
export const openLocalPath = async (rawPath, options = {}) => {
  const path = String(rawPath || "").trim();
  if (!path) {
    refreshStatus.value = "No local path recorded to open.";
    return false;
  }
  try {
    const response = await apiFetch("/api/open-path", {
      method: "POST",
      body: JSON.stringify({ path: rawPath, reveal: Boolean(options.reveal) }),
    });
    refreshStatus.value = options.reveal ? "Revealed local path." : "Opened local folder.";
    return true;
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Failed to open local path.";
    return false;
  }
};

// Kubeconfig, Helm, and Linode actions
export const openKubeconfigFolder = async cluster => {
  const clusterId = cluster?.id || "";
  if (!clusterId || activeOpenKubeconfigPathClusterId.value) return;

  activeOpenKubeconfigPathClusterId.value = clusterId;
  const opened = await openLocalPath(cluster?.kubeconfigPath || "", { reveal: true });
  activeOpenKubeconfigPathClusterId.value = "";
  flashKubeconfigPathAction(clusterId, "open", opened ? "success" : "error");
};

export const copyKubeconfigPath = async cluster => {
  const clusterId = cluster?.id || "";
  if (!clusterId || activeCopyKubeconfigPathClusterId.value) return;

  activeCopyKubeconfigPathClusterId.value = clusterId;
  const copied = await copyTextToClipboard(cluster?.kubeconfigPath || "", "Copied kubeconfig path to clipboard.");
  activeCopyKubeconfigPathClusterId.value = "";
  flashKubeconfigPathAction(clusterId, "copy", copied ? "success" : "error");
};

export const copyLinodeIP = async cluster => {
  const clusterId = cluster?.id || "";
  if (!clusterId || activeCopyLinodeIPClusterId.value) return;

  activeCopyLinodeIPClusterId.value = clusterId;
  const copied = await copyTextToClipboard(cluster?.loadBalancer || "", "Copied Linode IP to clipboard.");
  activeCopyLinodeIPClusterId.value = "";
  flashKubeconfigPathAction(clusterId, "copy-linode-ip", copied ? "success" : "error");
};

export const downloadKubeconfig = async clusterId => {
  if (activeDownloadClusterId.value) return;
  activeDownloadClusterId.value = clusterId;
  refreshStatus.value = "Downloading kubeconfig...";
  try {
    const response = await apiFetch("/api/kubeconfig/save", {
      method: "POST",
      body: JSON.stringify({ cluster: clusterId }),
    });
    const data = await response.json();
    refreshStatus.value = `Saved ${data.filename || "kubeconfig"} to Downloads.`;
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Failed download.";
  } finally {
    activeDownloadClusterId.value = "";
  }
};

export const copyKubeconfig = async clusterId => {
  if (activeCopyClusterId.value) return;
  activeCopyClusterId.value = clusterId;
  refreshStatus.value = "Copying kubeconfig...";

  try {
    const response = await apiFetch(`/api/kubeconfig?cluster=${encodeURIComponent(clusterId)}`, { headers: { Accept: "application/x-yaml" } });
    await writeTextToClipboard(await response.text());
    refreshStatus.value = "Copied kubeconfig to clipboard.";
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Failed to copy kubeconfig.";
  } finally {
    activeCopyClusterId.value = "";
  }
};

export const copyHelmInstallCommand = async (clusterId, mode = "install") => {
  const upgradeMode = mode === "upgrade";
  if (upgradeMode ? activeCopyHelmUpgradeClusterId.value : activeCopyHelmClusterId.value) return;

  if (upgradeMode) {
    activeCopyHelmUpgradeClusterId.value = clusterId;
  } else {
    activeCopyHelmClusterId.value = clusterId;
  }
  refreshStatus.value = upgradeMode ? "Copying prepared Helm upgrade command..." : "Copying Helm install command...";

  try {
    const response = await apiFetch(`/api/helm-command?cluster=${encodeURIComponent(clusterId)}${upgradeMode ? "&mode=upgrade" : ""}`);
    await writeTextToClipboard(await response.text());
    refreshStatus.value = upgradeMode ? "Copied prepared Helm upgrade command to clipboard." : "Copied Helm install command to clipboard.";
    if (upgradeMode) {
      upgradeCommandModalOpen.value = true;
    }
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Failed to copy Helm command.";
  } finally {
    if (upgradeMode) {
      activeCopyHelmUpgradeClusterId.value = "";
    } else {
      activeCopyHelmClusterId.value = "";
    }
  }
};

// Kubeconfig Path Action Feedbacks
export const kubeconfigPathActionFeedback = reactive(new Map());
const kubeconfigPathActionTimers = new Map();

export const flashKubeconfigPathAction = (clusterId, action, status) => {
  const key = `${action}:${clusterId}`;
  window.clearTimeout(kubeconfigPathActionTimers.get(key));
  kubeconfigPathActionFeedback.set(key, status);
  kubeconfigPathActionTimers.set(key, window.setTimeout(() => {
    if (kubeconfigPathActionFeedback.get(key) === status) {
      kubeconfigPathActionFeedback.delete(key);
    }
  }, 1800));
};

// GPU Command copying feedback
export const gpuCommandCopyFeedback = reactive(new Map());
const gpuCommandCopyTimers = new Map();

export const flashGPUCommandCopy = (clusterId, commandIndex, status) => {
  const key = `${clusterId}:${commandIndex}`;
  window.clearTimeout(gpuCommandCopyTimers.get(key));
  gpuCommandCopyFeedback.set(key, status);
  gpuCommandCopyTimers.set(key, window.setTimeout(() => {
    if (gpuCommandCopyFeedback.get(key) === status) {
      gpuCommandCopyFeedback.delete(key);
    }
  }, 1800));
};
