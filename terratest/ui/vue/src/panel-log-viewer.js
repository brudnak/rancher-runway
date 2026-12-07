import { reactive, ref } from "vue";
import { apiFetch, state } from "./panel-context.js";
import { readJSON } from "./read-json.mjs";
import { createLatestTask, createSingleFlight } from "./local-lab.mjs";
import { lineMatchesLogLevel, operationOutput } from "../../static/control_panel_utils.js";
import { operationSnapshot } from "../../static/control_panel_runs.js";

// Logs State
export const logs = reactive({
  show: false,
  mode: "", // 'live', 'tail', 'docker', 'setup', 'linodeSetup', 'readiness', 'downstream', 'cleanup', 'linodeCleanup', 'cleanupBatch'
  runId: "",
  clusterId: "",
  namespace: "",
  podName: "",
  rawText: "",
  visibleText: "",
  matchCountLabel: "0 lines",
  level: "all", // 'all', 'info', 'debug', 'warning', 'error'
  search: "",
  liveState: "idle", // 'idle', 'connecting', 'live', 'stopped', 'error', and operation specific ones
  statusText: "",
  loading: false,
});

export const activeDockerLogsClusterId = ref("");

// Log viewer helpers
export const logFilename = () => {
  if (logs.mode === "readiness") {
    return `readiness${logs.search ? "-filtered" : ""}.log`;
  }
  if (logs.mode === "downstream") {
    return `downstream${logs.search ? "-filtered" : ""}.log`;
  }
  if (logs.mode === "setup" || logs.mode === "linodeSetup") {
    return `${logs.mode === "linodeSetup" ? "linode-setup" : "setup"}${logs.search ? "-filtered" : ""}.log`;
  }
  if (logs.mode === "cleanup" || logs.mode === "linodeCleanup") {
    return `${logs.mode === "linodeCleanup" ? "linode-cleanup" : "cleanup"}${logs.search ? "-filtered" : ""}.log`;
  }
  if (logs.mode === "cleanupBatch") {
    return `cleanup-batch${logs.search ? "-filtered" : ""}.log`;
  }
  if (logs.mode === "steveLive" || logs.mode === "steveLog") {
    return `steve-${logs.podName || "log"}${logs.search ? "-filtered" : ""}.log`;
  }
  const pod = logs.podName || "pod";
  const safePod = pod.toLowerCase().replace(/[^a-z0-9._-]+/g, "-").replace(/^-+|-+$/g, "") || "pod";
  return `${safePod}-${logs.mode}${logs.search ? "-filtered" : ""}.log`;
};

export const openLogModal = () => {
  logs.show = true;
  document.body.classList.add("overflow-hidden");
  window.setTimeout(() => {
    const logBox = document.getElementById("logBox");
    if (logBox && !logs.search) {
      logBox.scrollTop = logBox.scrollHeight;
    }
  }, 50);
};

export const closeLogModal = () => {
  logs.show = false;
  document.body.classList.remove("overflow-hidden");
  stopStream({ internal: true });
};

export const renderLogViewer = () => {
  const query = logs.search.trim();
  const entries = logs.rawText ? logs.rawText.split("\n").map((line, index) => ({ line, index: index + 1 })) : [];
  const filteredEntries = entries.filter(entry => {
    const queryMatches = query ? entry.line.toLowerCase().includes(query.toLowerCase()) : true;
    return queryMatches && lineMatchesLogLevel(entry.line, logs.level);
  });

  logs.visibleText = filteredEntries.map(entry => entry.line).join("\n");
  const filterLabel = logs.level === "all" ? "" : ` • ${logs.level.toUpperCase()}`;
  logs.matchCountLabel = query || logs.level !== "all"
    ? `${filteredEntries.length} of ${entries.length} lines${filterLabel}`
    : `${entries.length} lines`;

  window.setTimeout(() => {
    const logBox = document.getElementById("logBox");
    if (logBox && !query) {
      logBox.scrollTop = logBox.scrollHeight;
    }
  }, 10);
};

export const setActiveLogContext = (mode, clusterId, namespace, podName) => {
  logs.mode = mode;
  logs.statusText = "";
  logs.runId = "";
  logs.clusterId = clusterId;
  logs.namespace = namespace;
  logs.podName = podName;
};

// Log handlers
const logSnapshot = createLatestTask();
let livePollGeneration = 0;
let streamPollTimer = null;

export const fetchPodLogTail = async (clusterId, namespace, podName, signal) => {
  const params = new URLSearchParams({ cluster: clusterId, namespace, pod: podName });
  const request = requestSignal => apiFetch(`/api/logs?${params.toString()}`, { signal: requestSignal });
  const payload = signal
    ? await (await request(signal)).json()
    : await readJSON(request, { label: "Pod log refresh" });
  return payload.text || "";
};

export const fetchDockerLogs = async (clusterId, signal) => {
  const params = new URLSearchParams({ cluster: clusterId });
  const response = await apiFetch(`/api/docker-logs?${params.toString()}`, { signal });
  const payload = await response.json();
  return payload.text || "";
};

export const stopStream = (options = {}) => {
  if (!options.internal) {
    const resume = logs.liveState === "stopped" || logs.liveState === "error";
    if (logs.mode === "tail" || (logs.mode === "live" && resume)) {
      streamLogs(logs.clusterId, logs.namespace, logs.podName, { preserveLogs: true });
      return;
    }
    if (logs.mode === "steveLog" || (logs.mode === "steveLive" && resume)) {
      streamSteveLogs({ runId: logs.podName }, { preserveLogs: true });
      return;
    }
    if (logs.mode !== "live" && logs.mode !== "steveLive") return;
  }
  if (streamPollTimer) {
    window.clearInterval(streamPollTimer);
    streamPollTimer = null;
  }
  livePollGeneration += 1;
  logSnapshot.cancel();
  logs.loading = false;
  activeDockerLogsClusterId.value = "";

  if (logs.mode === "live" || logs.mode === "steveLive") {
    if (!options.internal) {
      logs.statusText = "Live log refresh stopped.";
      logs.liveState = "stopped";
    }
  }
};

export const streamLogs = (clusterId, namespace, podName, options = {}) => {
  stopStream({ internal: true });
  setActiveLogContext("live", clusterId, namespace, podName);
  logs.liveState = "connecting";
  openLogModal();
  if (!options.preserveLogs) {
    logs.rawText = "";
  }
  renderLogViewer();
  logs.statusText = `Refreshing live logs for ${podName}...`;

  const generation = livePollGeneration;
  const poll = createSingleFlight(async () => {
    if (generation !== livePollGeneration) return;
    try {
      const text = await fetchPodLogTail(clusterId, namespace, podName);
      if (generation !== livePollGeneration || logs.mode !== "live") {
        return;
      }
      logs.rawText = text;
      logs.liveState = "live";
      renderLogViewer();
      logs.statusText = `Live logs auto-refreshing for ${podName}`;
    } catch (error) {
      if (generation !== livePollGeneration || logs.mode !== "live") {
        return;
      }
      const message = error instanceof Error ? error.message : "Failed to refresh live logs";
      logs.liveState = "error";
      logs.rawText = logs.rawText ? `${logs.rawText}\n[error] ${message}` : `[error] ${message}`;
      renderLogViewer();
      logs.statusText = message;
    }
  });

  poll();
  streamPollTimer = window.setInterval(poll, 3000);
};

function loadLogSnapshot(fetchText, loadingStatus, readyStatus) {
  logs.liveState = "idle";
  logs.loading = true;
  logs.rawText = "";
  logs.statusText = loadingStatus;
  openLogModal();
  renderLogViewer();

  const finish = (text, status) => {
    logs.rawText = text;
    logs.statusText = status;
    logs.loading = false;
    activeDockerLogsClusterId.value = "";
    renderLogViewer();
  };
  return logSnapshot.run(fetchText, text => finish(text, readyStatus), error => {
    const message = error instanceof Error ? error.message : "Failed to load logs";
    finish(`[error] ${message}`, message);
  });
}

export const loadLogs = async (clusterId, namespace, podName) => {
  stopStream({ internal: true });
  setActiveLogContext("tail", clusterId, namespace, podName);
  await loadLogSnapshot(
    signal => fetchPodLogTail(clusterId, namespace, podName, signal),
    `Loading logs for ${podName}...`, `Showing recent logs for ${podName}`,
  );
};

export const loadDockerLogs = async cluster => {
  const clusterId = cluster?.id || "";
  if (!clusterId || activeDockerLogsClusterId.value === clusterId) return;

  stopStream({ internal: true });
  activeDockerLogsClusterId.value = clusterId;
  setActiveLogContext("docker", clusterId, "linode", "rancher");
  await loadLogSnapshot(
    signal => fetchDockerLogs(clusterId, signal),
    `Loading Docker logs for ${cluster.name || "Rancher"}...`, "Showing recent Docker logs",
  );
};

export const loadSteveLogs = async run => {
  stopStream({ internal: true });
  setActiveLogContext("steveLog", "local", "steve", run.runId);
  await loadLogSnapshot(async signal => {
    const params = new URLSearchParams({ runId: run.runId });
    const response = await apiFetch(`/api/steve/logs?${params.toString()}`, { signal });
    return (await response.json()).text || "";
  }, `Loading Steve logs for ${run.runId}...`, `Showing logs for Steve ${run.runId}`);
};

export const streamSteveLogs = (run, options = {}) => {
  stopStream({ internal: true });
  setActiveLogContext("steveLive", "local", "steve", run.runId);
  logs.liveState = "connecting";
  openLogModal();
  if (!options.preserveLogs) {
    logs.rawText = "";
  }
  renderLogViewer();
  logs.statusText = `Refreshing live Steve logs for ${run.runId}...`;

  const generation = livePollGeneration;
  const poll = createSingleFlight(async () => {
    if (generation !== livePollGeneration || logs.mode !== "steveLive") return;
    try {
      const params = new URLSearchParams({ runId: run.runId });
      const data = await readJSON(signal => apiFetch(`/api/steve/logs?${params.toString()}`, { signal }), { label: "Steve log refresh" });
      if (generation !== livePollGeneration || logs.mode !== "steveLive") {
        return;
      }
      logs.rawText = data.text || "";
      logs.liveState = "live";
      renderLogViewer();
      logs.statusText = `Live Steve logs auto-refreshing for ${run.runId}`;
    } catch (error) {
      if (generation !== livePollGeneration || logs.mode !== "steveLive") {
        return;
      }
      const message = error instanceof Error ? error.message : "Failed to refresh live Steve logs";
      logs.liveState = "error";
      logs.rawText = logs.rawText ? `${logs.rawText}\n[error] ${message}` : `[error] ${message}`;
      renderLogViewer();
      logs.statusText = message;
    }
  });

  poll();
  streamPollTimer = window.setInterval(poll, 3000);
};

export const openSetupLogs = (linode = false, runId = "") => {
  stopStream({ internal: true });
  setActiveLogContext(linode ? "linodeSetup" : "setup", linode ? "linode" : "local", "terratest", "setup");
  const setup = operationSnapshot(state.value, linode ? "linodeSetup" : "setup", runId);
  logs.runId = runId || setup.runId || "";
  const output = operationOutput(setup);
  logs.rawText = output.join("\n");
  logs.liveState = setup.running ? (linode ? "linodeSetupRunning" : "setupRunning") : setup.error ? "setupError" : setup.finishedAt ? "setupDone" : "idle";
  renderLogViewer();
  openLogModal();
};

export const openReadinessLogs = (runId = "") => {
  stopStream({ internal: true });
  setActiveLogContext("readiness", "local", "terratest", "readiness");
  const readiness = operationSnapshot(state.value, "readiness", runId);
  logs.runId = runId || readiness.runId || "";
  const output = operationOutput(readiness);
  logs.rawText = output.join("\n");
  logs.liveState = readiness.running ? "readinessRunning" : readiness.error ? "readinessError" : readiness.finishedAt ? "readinessDone" : "idle";
  renderLogViewer();
  openLogModal();
};

export const openDownstreamLogs = (runId = "") => {
  stopStream({ internal: true });
  setActiveLogContext("downstream", "local", "terratest", "downstream");
  const downstream = operationSnapshot(state.value, "downstream", runId);
  logs.runId = runId || downstream.runId || "";
  logs.rawText = operationOutput(downstream).join("\n");
  logs.liveState = downstream.running ? "downstreamRunning" : downstream.error ? "downstreamError" : downstream.finishedAt ? "downstreamDone" : "idle";
  renderLogViewer();
  openLogModal();
};

export const openCleanupLogs = (linode = false) => {
  stopStream({ internal: true });
  setActiveLogContext(linode ? "linodeCleanup" : "cleanup", linode ? "linode" : "local", "terratest", "cleanup");
  const cleanup = linode ? state.value?.linodeCleanup || {} : state.value?.cleanup || {};
  const output = operationOutput(cleanup);
  logs.rawText = output.join("\n");
  logs.liveState = cleanup.running
    ? (linode ? "linodeCleanupRunning" : "cleanupRunning")
    : cleanup.error
      ? (linode ? "linodeCleanupError" : "cleanupError")
      : cleanup.warning && cleanup.finishedAt
        ? "cleanupWarning"
        : cleanup.finishedAt
          ? (linode ? "linodeCleanupDone" : "cleanupDone")
          : "idle";
  renderLogViewer();
  openLogModal();
};

const cleanupBatchLiveState = cleanupBatch => {
  if (cleanupBatch?.running) return cleanupBatch.cancelRequested ? "cleanupBatchCanceling" : "cleanupBatchRunning";
  if (cleanupBatch?.error || (Array.isArray(cleanupBatch?.failures) && cleanupBatch.failures.length)) return "cleanupBatchError";
  if (cleanupBatch?.warning && cleanupBatch?.finishedAt) return "cleanupBatchWarning";
  if (cleanupBatch?.finishedAt) return "cleanupBatchDone";
  return "idle";
};

export const openCleanupBatchLogs = () => {
  stopStream({ internal: true });
  setActiveLogContext("cleanupBatch", "local", "terratest", "cleanup-batch");
  const cleanupBatch = state.value?.cleanupBatch || {};
  logs.rawText = operationOutput(cleanupBatch).join("\n");
  logs.liveState = cleanupBatchLiveState(cleanupBatch);
  renderLogViewer();
  openLogModal();
};

export const syncCleanupBatchLogModal = currentState => {
  if (!logs.show || logs.mode !== "cleanupBatch") return;
  const cleanupBatch = currentState?.cleanupBatch || {};
  logs.rawText = operationOutput(cleanupBatch).join("\n");
  logs.liveState = cleanupBatchLiveState(cleanupBatch);
  renderLogViewer();
};

export const syncCleanupLogModal = currentState => {
  if (!logs.show || !["cleanup", "linodeCleanup"].includes(logs.mode)) return;
  const linode = logs.mode === "linodeCleanup";
  const cleanup = linode ? currentState?.linodeCleanup || {} : currentState?.cleanup || {};
  logs.rawText = operationOutput(cleanup).join("\n");
  logs.liveState = cleanup.running
    ? (linode ? "linodeCleanupRunning" : "cleanupRunning")
    : cleanup.error
      ? (linode ? "linodeCleanupError" : "cleanupError")
      : cleanup.warning && cleanup.finishedAt
        ? "cleanupWarning"
        : cleanup.finishedAt
          ? (linode ? "linodeCleanupDone" : "cleanupDone")
          : "idle";
  renderLogViewer();
};

export const syncRunLogModal = currentState => {
  if (!logs.show || !["setup", "linodeSetup", "readiness", "downstream"].includes(logs.mode)) return;
  const operation = operationSnapshot(currentState, logs.mode, logs.runId);
  logs.rawText = operationOutput(operation).join("\n");
  logs.liveState = operation.running ? `${logs.mode}Running` : operation.error ? `${logs.mode}Error` : operation.finishedAt ? `${logs.mode}Done` : "idle";
  renderLogViewer();
};

export const downloadLogs = () => {
  const text = logs.visibleText || logs.rawText;
  if (!text) {
    logs.statusText = "No logs to download yet.";
    return;
  }
  const blob = new Blob([text], { type: "text/plain;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = logFilename();
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
  logs.statusText = `Downloaded ${link.download}`;
};
