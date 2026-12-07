export const objectEntries = value => {
  if (!value || typeof value !== "object" || Array.isArray(value)) return [];
  return Object.entries(value)
    .map(([key, item]) => ({ key, value: item == null ? "" : typeof item === "string" ? item : JSON.stringify(item) }))
    .sort((left, right) => left.key.localeCompare(right.key));
};

export const environmentEntries = value => {
  if (Array.isArray(value)) return value.map(item => String(item));
  return value == null || value === "" ? [] : [String(value)];
};

const webhookEnvironmentKeys = [
  "CATTLE_RANCHER_WEBHOOK_VERSION",
  "CATTLE_WEBHOOK_VERSION",
  "RANCHER_WEBHOOK_VERSION",
  "WEBHOOK_VERSION",
];

const parseEnvironmentEntry = entry => {
  const rawEntry = String(entry ?? "");
  const separator = rawEntry.indexOf("=");
  if (separator <= 0) return null;
  const key = rawEntry.slice(0, separator).trim();
  if (!key) return null;
  return {
    key,
    rawValue: rawEntry.slice(separator + 1),
  };
};

const normalizeWebhookVersionDisplay = rawValue => {
  const trimmed = String(rawValue ?? "").trim();
  if (trimmed.length >= 2) {
    const first = trimmed[0];
    const last = trimmed[trimmed.length - 1];
    if ((first === "\"" && last === "\"") || (first === "'" && last === "'")) {
      return trimmed.slice(1, -1).trim();
    }
  }
  return trimmed;
};

export function inspectionWebhook(config) {
  const environment = environmentEntries(config?.env)
    .map(parseEnvironmentEntry)
    .filter(Boolean);

  for (const key of webhookEnvironmentKeys) {
    const match = environment.find(entry => entry.key === key);
    const value = normalizeWebhookVersionDisplay(match?.rawValue);
    if (match && value) {
      return {
        value,
        rawValue: match.rawValue,
        sourceKey: match.key,
        sourceType: "environment variable",
      };
    }
  }

  const label = objectEntries(config?.labels)
    .filter(entry => entry.key.toLowerCase().endsWith("webhook.version"))
    .sort((left, right) => left.key.length - right.key.length || left.key.localeCompare(right.key))[0];
  const value = normalizeWebhookVersionDisplay(label?.value);
  return label && value
    ? {
        value,
        rawValue: label.value,
        sourceKey: label.key,
        sourceType: "image label",
      }
    : null;
}

export const platformReference = value => {
  if (!value || typeof value !== "object") return "";
  const os = String(value.os || value.OS || "").trim();
  const architecture = String(value.architecture || value.arch || "").trim();
  const variant = String(value.variant || "").trim();
  if (!os || !architecture) return "";
  return [os, architecture, variant].filter(Boolean).join("/");
};

export function captureImageObservation(inspection, requestedPlatform, observedAt) {
  const config = inspection.config || {};
  const labels = config.labels || {};
  return {
    reference: inspection.reference,
    observedAt,
    requestedPlatform: requestedPlatform.trim() || inspection.platform || "",
    platform: inspection.selectedPlatform || "",
    digest: inspection.digest,
    manifest: inspection.selectedManifestDigest || "",
    configDigest: config.digest,
    source: inspection.primeHead?.source || labels["org.opencontainers.image.source"],
    revision: inspection.primeHead?.revision || labels["org.opencontainers.image.revision"],
    ossRevision: inspection.primeHead?.ossRevision || labels["org.opencontainers.image.oss.revision"],
    webhook: inspectionWebhook(config)?.value,
  };
}

function platformIssue(observation) {
  const requested = observation.requestedPlatform.toLowerCase();
  const actual = observation.platform.toLowerCase();
  if (!actual) return "The selected manifest’s platform could not be confirmed.";
  if (requested && actual !== requested && !actual.startsWith(requested + "/")) {
    return "The selected manifest does not confirm the requested platform.";
  }
  return "";
}

const comparisonFields = [
  ["digest", "Reference digest"],
  ["manifest", "Platform manifest digest"],
  ["configDigest", "Configuration digest"],
  ["source", "Source repository"],
  ["revision", "Source revision"],
  ["ossRevision", "OSS revision"],
  ["webhook", "Webhook version (config)"],
];

export function compareImageObservations(baseline, current) {
  const platformWarning = platformIssue(baseline) || platformIssue(current)
    || (baseline.platform !== current.platform ? "The selected manifests have different platforms." : "");
  const rows = comparisonFields.map(([key, label]) => {
    const before = baseline[key];
    const after = current[key];
    let status;
    if (!before || !after) status = "Unavailable";
    else if (key !== "digest" && platformWarning) status = "Not compared";
    else status = before === after ? "Unchanged" : "Changed";
    return { key, label, before, after, status };
  });
  return { platformWarning, rows };
}
