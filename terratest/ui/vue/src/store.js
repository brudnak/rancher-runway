import { quitRunway } from "./quit-runway.mjs";
import { ref, reactive, computed, watch, nextTick } from "vue";
import { resumableTab, workspaceTools } from "./home-workspace.mjs";
import { readJSON } from "./read-json.mjs";
import { CONFIRMATION_TEXT, isConfirmed } from "./confirmation.mjs";
import { sameRunKey } from "../../static/control_panel_utils.js";
import { activeOperations, operationSnapshot, runAdmissionBlocked } from "../../static/control_panel_runs.js";

import { upgradeCommandModalOpen } from "./cluster-file-actions.js";
import { apiFetch, refreshStatus, state } from "./panel-context.js";
import {
  logs, openCleanupBatchLogs, openCleanupLogs, openDownstreamLogs, openReadinessLogs,
  syncCleanupBatchLogModal, syncCleanupLogModal, syncRunLogModal,
} from "./panel-log-viewer.js";
import {
  gpuReminderModalOpen, lastLeaderChangeMessage, updateGPUReminder, updateLeaderTracking,
} from "./cluster-alerts.js";

export * from "./panel-context.js";
export * from "./cluster-file-actions.js";
export {
  gpuReminderSettings, gpuReminderBody, gpuReminderModalOpen, saveGPUReminderSettings,
  hideGPUReminderModal, showGPUReminderModal, pendingLeaderHighlights,
  lastLeaderChangeMessage, updateLeaderTracking,
} from "./cluster-alerts.js";
export {
  logs, activeDockerLogsClusterId, logFilename, openLogModal, closeLogModal, renderLogViewer,
  setActiveLogContext, fetchPodLogTail, fetchDockerLogs, stopStream, streamLogs, loadLogs,
  loadDockerLogs, loadSteveLogs, streamSteveLogs, openSetupLogs, openReadinessLogs,
  openDownstreamLogs, openCleanupLogs, openCleanupBatchLogs, downloadLogs,
} from "./panel-log-viewer.js";

// Shared Reactive State variables
export const bootPending = ref(true);
export const bootDetail = ref("Checking local config, run slots, Terraform state, lifecycle processes, clusters, and AWS inventory before enabling actions.");
export const refreshedAt = ref(null);
export const previousWorkspaceTab = ref(resumableTab(localStorage.getItem("rancherControlPanelTab")));
export const activeTab = ref("home");
export const cacheWorkspaceIntent = ref("");
export const activeDestroyTab = ref(localStorage.getItem("rancherDestroyTab") || "slots");

// Theme management
const savedTheme = localStorage.getItem("rancherControlPanelTheme");
const hintedTheme = new URLSearchParams(window.location.search).get("systemTheme");
const systemDark = hintedTheme === "dark" || (!hintedTheme && window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
export const theme = ref(savedTheme ? savedTheme : (systemDark ? "dark" : "light"));

// Fullscreen management
export const fullscreen = ref(false);

// Dangerous confirmation modal state
export const dangerConfirm = reactive({
  show: false,
  title: "",
  body: "",
  confirmText: "",
  accentText: "Confirmation required",
  input: "",
  error: "",
  resolve: null,
});

// Manual Linode cleanup warning state
export const manualLinodeCleanupWarning = reactive({
  show: false,
  key: "",
  source: "cleanup",
  runId: "",
  warning: "",
});

// Toast notice state
export const notice = reactive({
  show: false,
  title: "",
  body: "",
  timer: null,
});

// Preflight checks state
export const preflight = ref(window.rancherControlPanelPreflight || { ready: false, summary: "Preflight has not run yet.", items: [] });
export const preflightChecking = ref(false);

// Cost DB reset & Cleanup states
export const selectedCleanupRunId = ref("");
export const selectedCleanupRunIds = ref([]);
export const cleanupStarting = ref(false);
export const cleanupLabOptions = reactive({testLab:false,cacheLab:false});
const snapshotLabCleanup = () => ({cleanupTestLab:cleanupLabOptions.testLab,cleanupCacheLab:cleanupLabOptions.cacheLab});
const labCleanupDescription = options => ` After successful infrastructure cleanup, ${options.cleanupTestLab ? "linked Test Lab results and logs will be deleted" : "Test Lab results will be kept"}, and ${options.cleanupCacheLab ? "linked Cache Lab workspaces and snapshots will be deleted" : "Cache Lab snapshots will be kept"}. Active lab work is preserved. Saved test plans and config templates are kept.`;
export const cleanupBatchStarting = ref(false);
export const downstreamRetryingRunId = ref("");
export const dismissedCleanupResultKey = ref("");
export const costResetting = ref(false);
export const localArtifactsCleaning = ref(false);

// Active cluster viewing context
export const activeClusterRunKey = ref("");
export const activeClusterHAKey = ref("");

// Setup pending safety locks
export const setupLaunchPendingUntil = ref(0);
export const pendingAbortOperation = ref("");
const pendingAbortRunId = ref("");
const pendingSetupRunId = ref("");
export const refreshInFlight = ref(false);
export const manualRefreshInFlight = ref(false);
export const refreshError = ref("");
let refreshRequest = null;

// Lifecycle checkers
export const awsLifecycleRunning = computed(() =>
  activeOperations(state.value).some(([name]) => ["setup", "readiness", "downstream", "cleanup", "awsCleanup"].includes(name))
);
export const linodeLifecycleRunning = computed(() =>
  activeOperations(state.value).some(([name]) => ["linodeSetup", "linodeCleanup"].includes(name))
);
export const cleanupBatchRunning = computed(() => Boolean(state.value?.cleanupBatch?.running));
export const lifecycleRunning = computed(() =>
  Boolean(awsLifecycleRunning.value || linodeLifecycleRunning.value || cleanupBatchRunning.value || cleanupBatchStarting.value)
);
export const canStartSetup = computed(() => Boolean(
  state.value?.workspace?.canStartIsolatedRun && !bootPending.value &&
  !cleanupStarting.value && !cleanupBatchStarting.value && setupLaunchPendingUntil.value <= Date.now()
));
export const runProvisioningBlocked = runId => Boolean(
  bootPending.value || cleanupStarting.value || cleanupBatchStarting.value ||
  runAdmissionBlocked(state.value, runId)
);

export const runIsLinodeDocker = run => run?.deploymentType === "linode-docker-cattle";
export const runDestroyBlocked = () => lifecycleRunning.value;

const cleanupRunIdsInState = () => Array.isArray(state.value?.workspace?.runs)
  ? state.value.workspace.runs.map(run => String(run?.runId || "").trim()).filter(Boolean)
  : [];

const dedupeRunIds = runIds => {
  const selected = [];
  for (const rawRunId of Array.isArray(runIds) ? runIds : []) {
    const runId = String(rawRunId || "").trim();
    if (runId && !selected.some(existing => sameRunKey(existing, runId))) {
      selected.push(runId);
    }
  }
  return selected;
};

export const cleanupSelectionLocked = computed(() =>
  Boolean(bootPending.value || lifecycleRunning.value || cleanupStarting.value || cleanupBatchStarting.value)
);

export const toggleCleanupRunSelection = runId => {
  if (cleanupSelectionLocked.value) return;
  const normalized = String(runId || "").trim();
  if (!normalized) return;
  const selected = dedupeRunIds(selectedCleanupRunIds.value);
  const index = selected.findIndex(existing => sameRunKey(existing, normalized));
  if (index >= 0) {
    selected.splice(index, 1);
  } else {
    selected.push(normalized);
  }
  selectedCleanupRunIds.value = selected;
};

export const selectAllCleanupRuns = () => {
  if (cleanupSelectionLocked.value) return;
  selectedCleanupRunIds.value = cleanupRunIdsInState();
};

export const clearCleanupRunSelection = () => {
  if (cleanupSelectionLocked.value) return;
  selectedCleanupRunIds.value = [];
};

watch(cleanupRunIdsInState, availableRunIds => {
  const next = dedupeRunIds(selectedCleanupRunIds.value).filter(selectedRunId =>
    availableRunIds.some(availableRunId => sameRunKey(availableRunId, selectedRunId))
  );
  if (next.length !== selectedCleanupRunIds.value.length || next.some((runId, index) => runId !== selectedCleanupRunIds.value[index])) {
    selectedCleanupRunIds.value = next;
  }
}, { immediate: true });

export const lifecycleBusyDetail = () => {
  const busy = runProvisioningBlocked("") || setupLaunchPendingUntil.value > Date.now();
  return {
    busy,
    message: busy ? state.value?.workspace?.setupBlockedReason || "Waiting for an available run slot." : "",
    busyByDeployment: { "ha-rke2": busy, "hosted-tenant-k3s": busy, "linode-docker-cattle": busy },
  };
};

export const dispatchSetupLifecycleState = () => {
  dispatchSetupRootEvent("rancher-control-panel-lifecycle", lifecycleBusyDetail());
};

const dispatchSetupRootEvent = (eventName, detail) => {
  const root = document.getElementById("interactiveSetupRoot");
  if (!root) return;
  root.dispatchEvent(new CustomEvent(eventName, { detail }));
};

// Theme Action
export const setTheme = (nextTheme, persist = true) => {
  theme.value = nextTheme;
  document.documentElement.classList.toggle("dark", nextTheme === "dark");
  document.body.classList.toggle("dark", nextTheme === "dark");
  if (persist) {
    localStorage.setItem("rancherControlPanelTheme", nextTheme);
  }
  window.dispatchEvent(new CustomEvent("rancher-control-panel:theme", { detail: { theme: nextTheme } }));
};

// Fullscreen Actions
const wailsRuntime = () => window.runtime || null;

export const syncFullscreenButton = async () => {
  let nativeFullscreen = false;
  const runtime = wailsRuntime();
  if (runtime?.WindowIsFullscreen) {
    try {
      nativeFullscreen = Boolean(await runtime.WindowIsFullscreen());
    } catch (_) {
      nativeFullscreen = false;
    }
  }
  fullscreen.value = Boolean(nativeFullscreen || document.fullscreenElement);
  document.body.dataset.panelFullscreen = fullscreen.value ? "true" : "false";
  window.dispatchEvent(new CustomEvent("rancher-control-panel:fullscreen", { detail: { fullscreen: fullscreen.value } }));
};

export const setPanelFullscreen = async nextFullscreen => {
  const runtime = wailsRuntime();
  try {
    if (runtime?.WindowFullscreen && runtime?.WindowUnfullscreen) {
      if (nextFullscreen) {
        await runtime.WindowFullscreen();
      } else {
        await runtime.WindowUnfullscreen();
      }
    } else if (document.fullscreenEnabled) {
      if (nextFullscreen && !document.fullscreenElement) {
        await document.documentElement.requestFullscreen();
      } else if (!nextFullscreen && document.fullscreenElement) {
        await document.exitFullscreen();
      }
    } else {
      document.body.dataset.panelFullscreen = nextFullscreen ? "true" : "false";
      fullscreen.value = Boolean(nextFullscreen);
    }
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Fullscreen request failed";
  } finally {
    window.setTimeout(syncFullscreenButton, 120);
  }
};

// Tab management
export const setActivePanelTab = tab => {
  const fromHome = activeTab.value === "home";
  const availableTabs = new Set(["home", ...workspaceTools.map(tool => tool.id)]);
  activeTab.value = availableTabs.has(tab) ? tab : "home";
  if (fromHome || activeTab.value === "home") nextTick(() => {
    if (activeTab.value === "home") {
      window.scrollTo({ top: 0, behavior: "instant" });
      document.getElementById("home-title")?.focus({ preventScroll: true });
    } else {
      document.getElementById("panelTabs")?.scrollIntoView({ block: "start" });
      Array.from(document.querySelectorAll("#panelTabs [aria-current=page], #panelTabs [data-active-workspace], #panelTabs .panel-nav-mobile")).find(element => element.getClientRects().length)?.focus({ preventScroll: true });
    }
  });
  window.dispatchEvent(new CustomEvent("rancher-control-panel:tab", { detail: { tab: activeTab.value } }));
  if (activeTab.value === "setup" && state.value) {
    dispatchSetupLifecycleState();
  }
};

export const setActiveDestroyTab = tab => {
  activeDestroyTab.value = tab === "costs" ? "costs" : "slots";
  localStorage.setItem("rancherDestroyTab", activeDestroyTab.value);
};

// Toast Notice controller
export const showPanelNotice = (title, body) => {
  if (notice.timer) {
    window.clearTimeout(notice.timer);
  }
  notice.title = title;
  notice.body = body;
  notice.show = true;
  notice.timer = window.setTimeout(() => {
    notice.show = false;
    notice.timer = null;
  }, 9000);
};

export const hidePanelNotice = () => {
  if (notice.timer) {
    window.clearTimeout(notice.timer);
    notice.timer = null;
  }
  notice.show = false;
};

const shownManualLinodeCleanupWarningKeys = new Set();

const completedCleanupWarning = (source, operation) => {
  const warning = String(operation?.warning || "").trim();
  if (!warning || operation?.running || !operation?.finishedAt) {
    return null;
  }
  const runIdentity = source === "cleanupBatch"
    ? (Array.isArray(operation?.runIds) ? operation.runIds.join(",") : "batch")
    : String(operation?.runId || "unknown-run");
  return {
    source,
    runId: source === "cleanupBatch" ? "" : runIdentity,
    warning,
    key: [source, runIdentity, operation.finishedAt, warning].join("|"),
  };
};

const maybeShowManualLinodeCleanupWarning = currentState => {
  const cleanupBatch = currentState?.cleanupBatch || {};
  const hasBatchContext = Boolean(
    cleanupBatch.running ||
    cleanupBatch.startedAt ||
    cleanupBatch.finishedAt ||
    (Array.isArray(cleanupBatch.runIds) && cleanupBatch.runIds.length)
  );
  const candidate = hasBatchContext
    ? completedCleanupWarning("cleanupBatch", cleanupBatch)
    : completedCleanupWarning("cleanup", currentState?.cleanup || {});
  if (!candidate || shownManualLinodeCleanupWarningKeys.has(candidate.key)) {
    return;
  }

  shownManualLinodeCleanupWarningKeys.add(candidate.key);
  manualLinodeCleanupWarning.key = candidate.key;
  manualLinodeCleanupWarning.source = candidate.source;
  manualLinodeCleanupWarning.runId = candidate.runId;
  manualLinodeCleanupWarning.warning = candidate.warning;
  manualLinodeCleanupWarning.show = true;
  document.body.classList.add("overflow-hidden");
};

export const hideManualLinodeCleanupWarning = () => {
  manualLinodeCleanupWarning.show = false;
  if (!logs.show && !dangerConfirm.show && !gpuReminderModalOpen.value && !upgradeCommandModalOpen.value) {
    document.body.classList.remove("overflow-hidden");
  }
};

// Dangerous confirmation modal controller
export const requestTypedConfirmation = ({ title, body, confirmText, accentText = "Confirmation required" }) =>
  new Promise(resolve => {
    dangerConfirm.title = title;
    dangerConfirm.body = body;
    dangerConfirm.confirmText = confirmText;
    dangerConfirm.accentText = accentText;
    dangerConfirm.input = "";
    dangerConfirm.error = "";
    dangerConfirm.resolve = resolve;
    dangerConfirm.show = true;
    document.body.classList.add("overflow-hidden");
  });

export const closeDangerConfirm = result => {
  dangerConfirm.show = false;
  document.body.classList.remove("overflow-hidden");
  if (dangerConfirm.resolve) {
    dangerConfirm.resolve(result);
    dangerConfirm.resolve = null;
  }
};

export const submitDangerConfirm = () => {
  if (!dangerConfirm.show) return;
  if (!isConfirmed(dangerConfirm.input)) {
    dangerConfirm.error = `Type ${CONFIRMATION_TEXT} to continue.`;
    return;
  }
  closeDangerConfirm(true);
};

export const maybeShowGPUReminder = curState => {
  const busy = Boolean(
    curState?.setup?.running ||
    curState?.readiness?.running ||
    curState?.downstream?.running ||
    curState?.cleanup?.running ||
    curState?.awsCleanup?.running ||
    curState?.cleanupBatch?.running ||
    cleanupStarting.value ||
    cleanupBatchStarting.value ||
    setupLaunchPendingUntil.value > Date.now()
  );
  updateGPUReminder(curState, busy, bootPending.value);
};

export const reviewManualLinodeCleanupWarning = () => {
  const source = manualLinodeCleanupWarning.source;
  hideManualLinodeCleanupWarning();
  setActiveDestroyTab("slots");
  setActivePanelTab("destroy");
  if (source === "cleanupBatch") {
    openCleanupBatchLogs();
    return;
  }
  openCleanupLogs(false);
};

// Main operational runners
export const runSetup = async () => {
  if (state.value?.setup?.running) {
    await abortOperation("setup", state.value.setup.runId);
  }
};

export const abortOperation = async (operation, runId = "", options = {}) => {
  if (!options.skipConfirmation) {
    const cleanupBatchAbort = operation === "cleanupBatch";
    const downstreamAbort = operation === "downstream";
    const label = operation === "setup" || operation === "linodeSetup"
      ? "setup"
      : cleanupBatchAbort
        ? "destroy batch"
        : operation;
    const confirmed = await requestTypedConfirmation({
      title: cleanupBatchAbort ? "Stop destroy batch?" : `Stop ${label} process?`,
      body: cleanupBatchAbort
        ? "This interrupts the current cleanup phase—recorded Linode downstream deletion or Terraform destroy—and prevents queued slots from starting. Queued slots stay recorded. The current slot also stays recorded, but its infrastructure may be partially cleaned up and should be reviewed before retrying."
        : downstreamAbort
          ? "This stops only downstream provisioning. The ready management Rancher and its run record stay intact; any partial Linode resources remain recorded for retry or destroy."
          : `This asks the local ${label} test process to stop and preserves Terraform state plus the run record. It does not destroy AWS resources.`,
      confirmText: cleanupBatchAbort ? "Stop destroy batch" : "Request stop",
      accentText: cleanupBatchAbort ? "Cleanup interruption" : "Confirmation required",
    });
    if (!confirmed) {
      return false;
    }
  }

  pendingAbortOperation.value = operation;
  pendingAbortRunId.value = runId;
  refreshStatus.value = `Requesting stop for ${operation}...`;

  try {
    await apiFetch("/api/operations/abort", {
      method: "POST",
      body: JSON.stringify({ operation, runId, confirm: CONFIRMATION_TEXT }),
    });
    if (operation === "cleanupBatch") {
      state.value = {
        ...(state.value || {}),
        cleanupBatch: {
          ...(state.value?.cleanupBatch || {}),
          cancelRequested: true,
        },
      };
      syncCleanupBatchLogModal(state.value);
    }
    refreshStatus.value = `Stop requested for ${operation}.`;
    refresh();
    return true;
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Abort request failed.";
    pendingAbortOperation.value = "";
    pendingAbortRunId.value = "";
    return false;
  }
};

export const stopOperationThenOpenDestroy = async (operation, runId = "") => {
  const targetRunId = String(runId || "").trim();
  const label = operation === "setup" ? "setup" : "readiness";
  const confirmed = await requestTypedConfirmation({
    title: `Stop ${label}, then open destroy?`,
    body: `This requests a stop for the running ${label} process and moves run ${targetRunId || "this slot"} into the Destroy tab. Cleanup requires a separate review and confirmation. Cleanup removes tracked downstream clusters first. Management Terraform destroy is attempted even if downstream cleanup fails. Downstream failures produce a warning; management Terraform failures retain run records for retry.`,
    confirmText: "Stop and open destroy",
    accentText: "Stop before destroy",
  });
  if (!confirmed) return;

  const stopped = await abortOperation(operation, targetRunId, { skipConfirmation: true });
  if (!stopped) return;

  selectedCleanupRunId.value = targetRunId;
  setActiveDestroyTab("slots");
  setActivePanelTab("destroy");
  refresh();
};

export const runReadiness = async (runId = "") => {
  try {
    await apiFetch("/api/readiness", { method: "POST", body: JSON.stringify({ runId }) });
    refreshStatus.value = "Readiness requested...";
    await refresh();
    dispatchSetupLifecycleState();
    openReadinessLogs(runId);
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Readiness failed.";
  }
};

export const retryDownstream = async runId => {
  const targetRunId = String(runId || "").trim();
  if (!targetRunId || downstreamRetryingRunId.value || runProvisioningBlocked(targetRunId)) {
    return;
  }

  const confirmed = await requestTypedConfirmation({
    title: `Retry downstream provisioning for run ${targetRunId}?`,
    body: "The management Rancher is already ready. This retries only the frozen Linode downstream plan and may create billable Linode resources; it does not rerun or destroy management setup.",
    confirmText: "Retry downstream",
    accentText: "Linode provisioning retry",
  });
  if (!confirmed) return;

  downstreamRetryingRunId.value = targetRunId;
  try {
    await apiFetch("/api/downstream/retry", {
      method: "POST",
      body: JSON.stringify({ runId: targetRunId, confirm: CONFIRMATION_TEXT }),
    });
    await refresh();
    refreshStatus.value = "Downstream retry requested...";
    dispatchSetupLifecycleState();
    openDownstreamLogs(targetRunId);
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Downstream retry failed.";
  } finally {
    downstreamRetryingRunId.value = "";
  }
};

export const runCleanup = async (runId = selectedCleanupRunId.value, { preserveLabData = false } = {}) => {
  const targetRunId = String(runId || "").trim();
  if (!targetRunId) {
    refreshStatus.value = "Select a run before starting destroy.";
    return;
  }

  if (bootPending.value) return;

  const recordedTarget = () => (state.value?.workspace?.runs || []).find(run => sameRunKey(run.runId, targetRunId));
  const targetRun = recordedTarget();
  if (!targetRun) {
    refreshStatus.value = `Run ${targetRunId} is no longer recorded. Refresh the cluster list before starting destroy.`;
    return;
  }
  const deploymentType = targetRun.deploymentType;
  const linodeRun = runIsLinodeDocker(targetRun);

  if (cleanupStarting.value || runDestroyBlocked(targetRun)) {
    return;
  }

  const labCleanup = preserveLabData
    ? { cleanupTestLab: false, cleanupCacheLab: false }
    : snapshotLabCleanup();
  const confirmed = await requestTypedConfirmation({
    title: `Destroy run ${targetRunId}?`,
    body: (linodeRun
      ? "This destroys the entire Linode run using its recorded Terraform state, including all Linode instances and AWS Route53 records in that run. The run slot is removed only after destroy succeeds."
      : "This destroys the entire run, including all management clusters and tracked downstream clusters in that run. Cleanup removes tracked downstream clusters and waits for their machines first. Management Terraform destroy is attempted even if downstream cleanup fails. Downstream failures are saved as warnings for manual Linode cleanup. The run slot is removed after management Terraform destroy succeeds.") + labCleanupDescription(labCleanup),
    confirmText: "Start destroy",
    accentText: linodeRun ? "Linode destroy confirmation" : "Downstream-first destroy confirmation",
  });
  if (!confirmed) return;

  const currentRun = recordedTarget();
  if (!currentRun || currentRun.deploymentType !== deploymentType) {
    refreshStatus.value = `Run ${targetRunId} changed or is no longer recorded. Review the run again before starting destroy.`;
    return;
  }
  if (bootPending.value || cleanupStarting.value || runDestroyBlocked(currentRun)) {
    refreshStatus.value = "Destroy was not started because another operation or startup check is now active. Review the run again when it finishes.";
    return;
  }

  selectedCleanupRunId.value = targetRunId;
  dismissedCleanupResultKey.value = "";
  cleanupStarting.value = true;

  try {
    await apiFetch("/api/cleanup", {
      method: "POST",
      body: JSON.stringify({ confirm: CONFIRMATION_TEXT, runId: targetRunId, ...labCleanup }),
    });
    cleanupStarting.value = false;
    refreshStatus.value = "Destroy requested...";
    const modeKey = linodeRun ? "linodeCleanup" : "cleanup";
    state.value = {
      ...(state.value || {}),
      [modeKey]: {
        ...(state.value?.[modeKey] || {}),
        running: true,
        runId: targetRunId,
        finishedAt: null,
        error: "",
        warning: "",
        output: ["[control-panel] Destroy requested..."],
        startedAt: new Date().toISOString(),
      },
    };
    dispatchSetupLifecycleState();
    openCleanupLogs(linodeRun);
    refresh();
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Cleanup request failed.";
    cleanupStarting.value = false;
  }
};

export const runCleanupBatch = async ({ all = false, runIds = selectedCleanupRunIds.value } = {}) => {
  if (bootPending.value || cleanupSelectionLocked.value) return;

  const availableRunIds = cleanupRunIdsInState();
  const requestedRunIds = all
    ? availableRunIds
    : dedupeRunIds(runIds).filter(runId => availableRunIds.some(availableRunId => sameRunKey(availableRunId, runId)));
  if (!requestedRunIds.length) {
    refreshStatus.value = all ? "There are no run slots to destroy." : "Select at least one run before starting destroy.";
    return;
  }

  const preview = requestedRunIds.slice(0, 6).join(", ");
  const remaining = requestedRunIds.length - Math.min(requestedRunIds.length, 6);
  const targetSummary = remaining > 0 ? `${preview}, and ${remaining} more` : preview;
  const labCleanup = snapshotLabCleanup();
  const confirmed = await requestTypedConfirmation({
    title: all
      ? `Destroy all ${requestedRunIds.length} run slots?`
      : `Destroy ${requestedRunIds.length} selected run slot${requestedRunIds.length === 1 ? "" : "s"}?`,
    body: `For each run, cleanup removes tracked downstream clusters first. Management Terraform destroy is attempted even if downstream cleanup fails. If downstream cleanup fails, management destroy continues and a manual Linode cleanup warning is saved. Linode Docker slots use their recorded Linode and Route53 Terraform destroy. Cleanup runs sequentially for this fixed set: ${targetSummary}. Slots whose management Terraform destroy succeeds are removed; Terraform failures stay recorded and the batch continues with the remaining targets.` + labCleanupDescription(labCleanup),
    confirmText: all ? "Destroy all slots" : "Destroy selected slots",
    accentText: all ? "Destroy every recorded slot" : "Bulk destroy confirmation",
  });
  if (!confirmed) return;

  // Re-check the client snapshot after the modal was open. The server performs
  // the authoritative validation and snapshots `all` independently.
  const currentRunIds = cleanupRunIdsInState();
  const currentTargets = requestedRunIds.filter(runId => currentRunIds.some(currentRunId => sameRunKey(currentRunId, runId)));
  const allSnapshotChanged = all && (
    currentRunIds.length !== requestedRunIds.length ||
    currentRunIds.some(runId => !requestedRunIds.some(requestedRunId => sameRunKey(requestedRunId, runId)))
  );
  if (cleanupSelectionLocked.value) {
    refreshStatus.value = "A lifecycle operation started while confirmation was open. Wait for it to finish and try again.";
    return;
  }
  if (currentTargets.length !== requestedRunIds.length || allSnapshotChanged) {
    refreshStatus.value = "Run slots changed while confirmation was open. Review the selection and try again.";
    return;
  }

  selectedCleanupRunIds.value = currentTargets;
  selectedCleanupRunId.value = "";
  dismissedCleanupResultKey.value = "";
  cleanupBatchStarting.value = true;
  refreshStatus.value = all ? "Starting destroy for all run slots..." : "Starting destroy for selected run slots...";

  try {
    const response = await apiFetch("/api/cleanup", {
      method: "POST",
      body: JSON.stringify(all
        ? { all: true, confirm: CONFIRMATION_TEXT, ...labCleanup }
        : { runIds: currentTargets, confirm: CONFIRMATION_TEXT, ...labCleanup }),
    });
    const payload = await response.json();

    const startedAt = new Date().toISOString();
    const acceptedBatch = payload?.cleanupBatch || {};
    state.value = {
      ...(state.value || {}),
      cleanupBatch: {
        ...(state.value?.cleanupBatch || {}),
        ...acceptedBatch,
        running: typeof acceptedBatch.running === "boolean" ? acceptedBatch.running : true,
        currentRunId: acceptedBatch.currentRunId || "",
        runIds: Array.isArray(acceptedBatch.runIds) ? acceptedBatch.runIds : currentTargets,
        completedRunIds: Array.isArray(acceptedBatch.completedRunIds) ? acceptedBatch.completedRunIds : [],
        failures: Array.isArray(acceptedBatch.failures) ? acceptedBatch.failures : [],
        cancelRequested: Boolean(acceptedBatch.cancelRequested),
        startedAt: acceptedBatch.startedAt || startedAt,
        finishedAt: acceptedBatch.finishedAt || null,
        error: acceptedBatch.error || "",
        warning: acceptedBatch.warning || "",
        output: Array.isArray(acceptedBatch.output) && acceptedBatch.output.length
          ? acceptedBatch.output
          : [`[control-panel] Destroy batch accepted for ${currentTargets.length} run slot${currentTargets.length === 1 ? "" : "s"}.`],
      },
    };
    cleanupBatchStarting.value = false;
    refreshStatus.value = `Destroy batch requested for ${currentTargets.length} run slot${currentTargets.length === 1 ? "" : "s"}.`;
    dispatchSetupLifecycleState();
    openCleanupBatchLogs();
    refresh();
  } catch (error) {
    cleanupBatchStarting.value = false;
    refreshStatus.value = error instanceof Error ? error.message : "Bulk cleanup request failed.";
    dispatchSetupLifecycleState();
  }
};

export const quitError = ref("");
export const quitPending = ref(false);
export const stopPanel = async () => {
  if (quitPending.value) return;
  quitError.value = "";
  if (typeof wailsRuntime()?.Quit !== "function" && (lifecycleRunning.value || state.value?.testLab?.running)) {
    quitError.value = "A run is still active. Stop it in its workspace before quitting.";
    return;
  }
  quitPending.value = true;
  try {
    await quitRunway({
      runtime: wailsRuntime(),
      shutdown: () => apiFetch("/api/shutdown", { method: "POST", body: "{}" }),
      closeBrowser: () => {
        refreshStatus.value = "Runway stopped. You can close this browser tab.";
        window.setTimeout(() => window.close(), 250);
      },
    });
  } catch (error) {
    quitError.value = error instanceof Error ? error.message : "Could not quit Runway.";
  } finally {
    quitPending.value = false;
  }
};

export const resetCostLedger = async () => {
  if (costResetting.value) return;
  if (bootPending.value || lifecycleRunning.value) {
    refreshStatus.value = "Wait for operations to finish before resetting cost history.";
    return;
  }

  const confirmed = await requestTypedConfirmation({
    title: "Reset cost history database?",
    body: "This deletes the local SQLite cost ledger and starts a fresh empty one. It does not destroy AWS resources, remove run slots, or change Terraform state.",
    confirmText: "Reset cost DB",
    accentText: "Local data reset",
  });
  if (!confirmed) return;

  costResetting.value = true;
  refreshStatus.value = "Resetting local cost ledger...";

  try {
    const response = await apiFetch("/api/costs/reset", {
      method: "POST",
      body: JSON.stringify({ confirm: CONFIRMATION_TEXT }),
    });
    const payload = await response.json();
    state.value = {
      ...(state.value || {}),
      costs: payload.costs || { entries: [], totals: {} },
    };
    refreshStatus.value = "Cost history reset. A fresh empty SQLite ledger is ready.";
    refresh();
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Reset costs failed.";
  } finally {
    costResetting.value = false;
  }
};

export const cleanLocalArtifacts = async () => {
  if (localArtifactsCleaning.value) return;
  if (bootPending.value || lifecycleRunning.value) return;

  const runCount = Array.isArray(state.value?.workspace?.runs) ? state.value.workspace.runs.length : 0;
  if (runCount > 0) return;

  const confirmed = await requestTypedConfirmation({
    title: "Clean artifacts after destroy?",
    body: "This backup cleanup removes ignored local run residue only after recorded slots are gone. It keeps cost history and will not destroy AWS resources.",
    confirmText: "Clean artifacts",
    accentText: "Local cleanup",
  });
  if (!confirmed) return;

  localArtifactsCleaning.value = true;

  try {
    const response = await apiFetch("/api/local-artifacts/clean", {
      method: "POST",
      body: JSON.stringify({ confirm: CONFIRMATION_TEXT }),
    });
    const payload = await response.json();
    state.value = {
      ...(state.value || {}),
      workspace: payload.workspace || state.value?.workspace,
      costs: payload.costs || state.value?.costs,
    };
    const removed = Array.isArray(payload.removed) ? payload.removed.length : 0;
    refreshStatus.value = removed
      ? `Cleaned ${removed} local artifact${removed === 1 ? "" : "s"}.`
      : "No local artifacts needed cleaning.";
    refresh();
  } catch (error) {
    refreshStatus.value = error instanceof Error ? error.message : "Clean artifacts failed.";
  } finally {
    localArtifactsCleaning.value = false;
  }
};

export const refreshPreflight = async () => {
  if (preflightChecking.value) return;
  preflightChecking.value = true;
  window.rancherControlPanelPreflight = preflight.value;
  window.dispatchEvent(new CustomEvent("rancher-control-panel:preflight", { detail: { preflight: preflight.value, checking: true } }));

  try {
    preflight.value = await readJSON(signal => apiFetch("/api/preflight", { cache: "no-store", signal }), { label: "Preflight check" });
  } catch (error) {
    preflight.value = {
      ready: false,
      summary: "Preflight failed",
      items: [{
        name: "Preflight",
        status: "error",
        detail: error instanceof Error ? error.message : "Preflight failed",
      }],
    };
  } finally {
    preflightChecking.value = false;
    window.rancherControlPanelPreflight = preflight.value;
    window.dispatchEvent(new CustomEvent("rancher-control-panel:preflight", { detail: { preflight: preflight.value, checking: false } }));
  }
};

export const fetchState = async () => {
  return readJSON(signal => apiFetch("/api/state", { cache: "no-store", signal }), { label: "Status check" });
};

const refreshState = async () => {
  refreshInFlight.value = true;

  try {
    const fetched = await fetchState();
    const launchRecorded = pendingSetupRunId.value
      ? (fetched?.workspace?.runs || []).some(run => sameRunKey(run.runId, pendingSetupRunId.value))
      : activeOperations(fetched).some(([name]) => ["setup", "linodeSetup"].includes(name));
    if (launchRecorded || setupLaunchPendingUntil.value <= Date.now()) {
      setupLaunchPendingUntil.value = 0;
      pendingSetupRunId.value = "";
    }

    state.value = fetched;
    refreshedAt.value = new Date().toISOString();
    refreshError.value = "";
    window.rancherControlPanelState = fetched;
    window.dispatchEvent(new CustomEvent("rancher-control-panel:state", {
      detail: {
        state: fetched,
        bootPending: false,
        refreshedAt: refreshedAt.value,
      },
    }));

    dispatchSetupLifecycleState();
    syncCleanupBatchLogModal(fetched);
    syncCleanupLogModal(fetched);
    syncRunLogModal(fetched);
    maybeShowManualLinodeCleanupWarning(fetched);

    if (pendingAbortOperation.value && !operationSnapshot(fetched, pendingAbortOperation.value, pendingAbortRunId.value).running) {
      pendingAbortOperation.value = "";
      pendingAbortRunId.value = "";
    }
    if (cleanupStarting.value && (fetched?.cleanup?.running || fetched?.linodeCleanup?.running)) {
      cleanupStarting.value = false;
    }
    if (cleanupBatchStarting.value && (
      fetched?.cleanupBatch?.running ||
      fetched?.cleanupBatch?.startedAt ||
      fetched?.cleanupBatch?.finishedAt ||
      fetched?.cleanupBatch?.error
    )) {
      cleanupBatchStarting.value = false;
    }
    if (bootPending.value) {
      bootPending.value = false;
    }

    updateLeaderTracking(fetched);
    maybeShowGPUReminder(fetched);

    refreshStatus.value = lastLeaderChangeMessage.value
      ? `${lastLeaderChangeMessage.value} • ${new Date().toLocaleTimeString()}`
      : `Last refreshed at ${new Date().toLocaleTimeString()}`;
  } catch (error) {
    refreshError.value = error instanceof Error ? error.message : "Refresh failed";
    refreshStatus.value = refreshError.value;
  } finally {
    refreshInFlight.value = false;
  }
};

// Reuse a pending poll when a user asks to refresh, without flashing loading
// controls for automatic checks.
export const refresh = () => {
  if (!refreshRequest) {
    refreshRequest = refreshState().finally(() => { refreshRequest = null; });
  }
  return refreshRequest;
};

export const refreshChecks = async () => {
  if (manualRefreshInFlight.value) return;
  manualRefreshInFlight.value = true;
  try {
    dispatchSetupRootEvent("rancher-control-panel-refresh-readiness", {});
    await Promise.all([refresh(), refreshPreflight()]);
  } finally {
    manualRefreshInFlight.value = false;
  }
};

// Initial state updates and DOM synchronizations
watch(bootPending, pending => {
  document.body.dataset.booting = pending ? "true" : "false";
  dispatchSetupRootEvent("rancher-control-panel-booting", {
    booting: pending,
    detail: bootDetail.value,
  });
}, { immediate: true });

watch(activeTab, tab => {
  document.body.dataset.workspace = tab;
  if (resumableTab(tab)) {
    previousWorkspaceTab.value = tab;
    try {
      localStorage.setItem("rancherControlPanelTab", tab);
    } catch (_) {
      // A storage failure must not interrupt navigation in the current session.
    }
  }
}, { immediate: true });

// Setup event listeners
export const initStore = () => {
  setTheme(theme.value, false);
  syncFullscreenButton();
  document.addEventListener("fullscreenchange", syncFullscreenButton);

  window.addEventListener("rancher-setup-started", event => {
    pendingSetupRunId.value = event.detail?.runId || "";
    setupLaunchPendingUntil.value = Date.now() + 15000;
    dispatchSetupLifecycleState();
    refreshStatus.value = "Setup accepted. Waiting for run state to appear...";
    setActivePanelTab("runs");
    refresh();
  });

  window.setInterval(refresh, 5000);
  refreshPreflight();
  refresh();
};

initStore();
