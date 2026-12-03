export const optionalBoolean = value => typeof value === "boolean" ? value : null;
const normalizedHeadKind = value => {
  const normalized = String(value || "").trim().toLowerCase();
  if (["moving", "mutable", "alias", "selector"].includes(normalized)) return "moving";
  if (["immutable", "exact", "commit"].includes(normalized)) return "immutable";
  return "";
};

export const normalizedImageRole = (value, repository = "") => {
  const normalized = String(value || "").trim().toLowerCase();
  if (["server", "rancher", "rancher-server"].includes(normalized)) return "server";
  if (["agent", "rancher-agent"].includes(normalized)) return "agent";
  if (["webhook", "rancher-webhook"].includes(normalized)) return "webhook";
  const path = String(repository || "").toLowerCase().replace(/\/+$/, "");
  if (path.endsWith("/rancher-agent")) return "agent";
  if (path.endsWith("/rancher-webhook")) return "webhook";
  if (path.endsWith("/rancher") || path.endsWith("/rancher-server")) return "server";
  return normalized || "other";
};

export const primeMovingTagPattern = /^v?(\d+)\.(\d+)\.(\d+)-head$/i;
export const primeImmutableTagPattern = /^v?(\d+)\.(\d+)\.(\d+)-([0-9a-f]{7,40})-head$/i;

export const deriveTagMetadata = (tag, group = {}) => {
  const source = tag && typeof tag === "object" ? tag : {};
  const baseName = String(source.baseTag || source.name || "").trim();
  const immutableMatch = baseName.match(primeImmutableTagPattern);
  const movingMatch = baseName.match(primeMovingTagPattern);
  const syntaxIsPrime = Boolean(immutableMatch || movingMatch);
  const explicitPrime = optionalBoolean(source.isPrimeHead);
  const isPrimeHead = explicitPrime == null ? syntaxIsPrime : explicitPrime;
  const inferredKind = movingMatch ? "moving" : immutableMatch ? "immutable" : "";
  const headKind = normalizedHeadKind(source.headKind) || inferredKind;
  const version = String(source.version || (immutableMatch || movingMatch
    ? `${(immutableMatch || movingMatch)[1]}.${(immutableMatch || movingMatch)[2]}.${(immutableMatch || movingMatch)[3]}`
    : "")).replace(/^v/i, "");
  const versionParts = version.split(".");
  const versionLine = String(source.versionLine || (versionParts.length >= 2 ? `${versionParts[0]}.${versionParts[1]}` : "")).replace(/^v/i, "");
  const commit = String(source.commit || immutableMatch?.[4] || "").trim().toLowerCase();
  const pairStatus = String(source.pairStatus || "").trim().toLowerCase()
    || (source.companionVerified === true || source.pairComplete === true ? "verified" : isPrimeHead ? "unverified" : "");
  const rank = Number(source.resolvedRank);
  const imageRole = normalizedImageRole(source.imageRole || group.imageRole, group.repository);
  const primeSourceValid = optionalBoolean(source.primeSource);
  const sourceRepository = typeof source.primeSource === "string"
    ? source.primeSource
    : typeof source.source === "string"
      ? source.source
      : typeof source.sourceUrl === "string"
        ? source.sourceUrl
        : "";

  return {
    ...source,
    isPrimeHead,
    headKind,
    mutable: optionalBoolean(source.mutable) ?? headKind === "moving",
    version,
    versionLine,
    commit,
    selector: String(source.selector || (version ? `v${version}-head` : "")),
    imageRole,
    companionReference: String(source.companionReference || ""),
    companionVerified: source.companionVerified === true,
    pairStatus,
    pairComplete: source.pairComplete === true || pairStatus === "verified",
    pairCompletedAt: source.pairCompletedAt || "",
    pairError: String(source.pairError || ""),
    provenanceValid: optionalBoolean(source.provenanceValid) ?? optionalBoolean(source.consistent),
    primeSourceValid,
    sourceRepository,
    revision: String(source.revision || ""),
    canonicalMatchesRequest: optionalBoolean(source.canonicalMatchesRequest),
    commitMatchesOss: optionalBoolean(source.commitMatchesOss),
    issues: Array.isArray(source.issues) ? source.issues.map(issue => String(issue)).filter(Boolean) : [],
    canonicalReference: String(source.canonicalReference || ""),
    ossRevision: String(source.ossRevision || ""),
    resolvedRank: Number.isFinite(rank) && rank > 0 ? rank : 0,
    artifact: source.artifact === true,
  };
};

export const roleLabel = value => {
  switch (normalizedImageRole(value)) {
  case "server": return "Server";
  case "agent": return "Agent";
  case "webhook": return "Webhook";
  default: return "Image";
  }
};

export const headKindLabel = value => {
  const kind = normalizedHeadKind(value);
  return kind === "moving" ? "Moving selector" : kind === "immutable" ? "Immutable" : "Head";
};
export const pairStatusLabel = tag => {
  if (tag?.headKind === "moving") return "Selector only";
  switch (String(tag?.pairStatus || "").toLowerCase()) {
  case "verified": return tag?.pairComplete ? "Verified complete" : "Verified";
  case "missing": return "Companion missing";
  case "invalid": return "Invalid pair";
  case "error": return "Pair lookup error";
  default: return "Unverified";
  }
};

export const normalizeVersionLabel = value => {
  const normalized = String(value || "").trim();
  return normalized ? (normalized.toLowerCase().startsWith("v") ? normalized : `v${normalized}`) : "";
};

export const shortCommit = value => {
  const normalized = String(value || "").trim();
  return normalized.length > 12 ? `${normalized.slice(0, 12)}…` : normalized;
};

export const formatDate = value => {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString();
};

export const formatBytes = value => {
  if (value == null || value === "") return "—";
  const bytes = Number(value);
  if (!Number.isFinite(bytes)) return String(value);
  if (bytes === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const index = Math.min(Math.floor(Math.log(Math.abs(bytes)) / Math.log(1024)), units.length - 1);
  const amount = bytes / (1024 ** Math.max(index, 0));
  return `${amount >= 10 || index === 0 ? amount.toFixed(0) : amount.toFixed(1)} ${units[Math.max(index, 0)]}`;
};
