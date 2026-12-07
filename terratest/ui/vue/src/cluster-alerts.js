import { ref } from "vue";
import { clusterItems } from "../../static/control_panel_utils.js";

// GPU cost reminders state
const gpuReminderSettingsKey = "rancherGpuReminderSettings";
const gpuReminderIntervals = [15, 30, 60];
const loadGPUReminderSettings = () => {
  try {
    const parsed = JSON.parse(localStorage.getItem(gpuReminderSettingsKey) || "{}");
    const intervalMinutes = gpuReminderIntervals.includes(Number(parsed.intervalMinutes)) ? Number(parsed.intervalMinutes) : 15;
    return {
      intervalMinutes,
      disabled: Boolean(parsed.disabled),
      lastReminderAt: Number(parsed.lastReminderAt || 0),
    };
  } catch {
    return { intervalMinutes: 15, disabled: false, lastReminderAt: 0 };
  }
};
export const gpuReminderSettings = ref(loadGPUReminderSettings());
export const gpuReminderModalOpen = ref(false);
export const gpuReminderBody = ref("");

// GPU settings management
export const saveGPUReminderSettings = () => {
  localStorage.setItem(gpuReminderSettingsKey, JSON.stringify(gpuReminderSettings.value));
  window.rancherGpuReminderSettings = gpuReminderSettings.value;
  window.dispatchEvent(new CustomEvent("rancher-control-panel:gpu-reminders", {
    detail: { settings: gpuReminderSettings.value }
  }));
};

export const hideGPUReminderModal = () => {
  gpuReminderModalOpen.value = false;
  document.body.classList.remove("overflow-hidden");
};

export const showGPUReminderModal = clusters => {
  const count = clusters.length;
  const instanceTypes = [...new Set(clusters.map(c => c.gpuWorkerInstanceType).filter(Boolean))];
  const instanceText = instanceTypes.length === 1 ? ` (${instanceTypes[0]})` : "";
  gpuReminderBody.value = count === 1
    ? `Reminder: 1 GPU worker node${instanceText} is active. Are you still using it?`
    : `Reminder: ${count} GPU worker nodes${instanceText} are active. Are you still using them?`;

  gpuReminderSettings.value.lastReminderAt = Date.now();
  saveGPUReminderSettings();
  gpuReminderModalOpen.value = true;
  document.body.classList.add("overflow-hidden");
};

export const updateGPUReminder = (curState, busy, bootPending) => {
  const clusters = clusterItems(curState).filter(c => c?.type === "local" && (c.gpuWorkerIp || c.gpuWorkerPrivateIp));
  if (busy) {
    hideGPUReminderModal();
    return;
  }
  if (!clusters.length || gpuReminderSettings.value.disabled || bootPending) {
    return;
  }
  if (gpuReminderModalOpen.value) {
    return;
  }
  const intervalMs = gpuReminderSettings.value.intervalMinutes * 60 * 1000;
  if (Date.now() - gpuReminderSettings.value.lastReminderAt < intervalMs) {
    return;
  }
  showGPUReminderModal(clusters);
};

// Leader tracking and cluster highlights
let previousLeaders = new Map();
export const pendingLeaderHighlights = ref(new Map());
export const lastLeaderChangeMessage = ref("");

export const updateLeaderTracking = curState => {
  const messages = [];
  const nextLeaders = new Map();

  clusterItems(curState).forEach(cluster => {
    const pods = Array.isArray(cluster.pods) ? cluster.pods : [];
    const currentLeader = pods.find(pod => pod.leader && pod.leaderLabel === "Leader") || pods.find(pod => pod.leader);
    const currentLeaderName = currentLeader ? currentLeader.name : "";
    const previousLeaderName = previousLeaders.get(cluster.id) || "";

    if (currentLeaderName) {
      nextLeaders.set(cluster.id, currentLeaderName);
    }

    if (currentLeaderName && previousLeaderName && previousLeaderName !== currentLeaderName) {
      pendingLeaderHighlights.value.set(cluster.id, currentLeaderName);
      window.setTimeout(() => {
        if (pendingLeaderHighlights.value.get(cluster.id) === currentLeaderName) {
          pendingLeaderHighlights.value.delete(cluster.id);
        }
      }, 4500);
      messages.push(`${cluster.name} leader changed to ${currentLeaderName}`);
    }
  });

  previousLeaders = nextLeaders;
  lastLeaderChangeMessage.value = messages.join(" • ");
};
