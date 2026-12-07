import { deriveTagMetadata, normalizedImageRole } from "./image-tag-metadata.mjs";
import { digestReference } from "./image-workspace.mjs";
import { inspectPlatformFromReference, tagReference } from "./image-lookup-reference.mjs";

const tagMatchesQuickFilter = (tag, quickFilter) => {
  if (quickFilter === "all") return true;
  if (quickFilter === "prime-head") return tag.isPrimeHead === true;
  const channel = String(tag?.channel || "").trim().toLowerCase();
  const name = String(tag?.name || "").trim().toLowerCase();
  const combined = `${channel} ${name}`;
  switch (quickFilter) {
  case "head":
    return channel === "head" || name === "head" || /(?:^|[-.])head(?:$|[-.])/.test(name);
  case "devel":
    return ["devel", "development", "dev", "alpha", "beta"].some(value => channel.includes(value)) || /(?:^|[-.])(devel|dev|alpha|beta)[-.]?\d*/.test(name);
  case "alpha":
    return channel.includes("alpha") || /(?:^|[-.])alpha[-.]?\d*/.test(name);
  case "rcs":
    return channel.includes("rcs") || /(?:^|[-.])rcs[-.]?\d*/.test(name);
  case "rc":
    return !combined.includes("rcs") && (channel === "rc" || channel.includes("release-candidate") || /(?:^|[-.])rc[-.]?\d*/.test(name));
  case "stable":
    return ["stable", "release", "ga"].includes(channel) || /^v?\d+\.\d+\.\d+(?:\+[0-9a-z.-]+)?$/i.test(name);
  default:
    return true;
  }
};

const tagArchitectures = tag => {
  const raw = Array.isArray(tag?.architecture) ? tag.architecture : [tag?.architecture];
  return raw
    .flatMap(value => String(value || "").split(/[\s,]+/))
    .map(value => value.trim().toLowerCase())
    .filter(Boolean);
};

const tagMatchesAdvancedFilters = (tag, filters) => {
  if (filters.primeHeadFilter === "only" && !tag.isPrimeHead) return false;
  if (filters.primeHeadFilter === "exclude" && tag.isPrimeHead) return false;
  if (filters.headKindFilter !== "all" && tag.headKind !== filters.headKindFilter) return false;
  if (filters.architectureFilter !== "all" && !tagArchitectures(tag).includes(filters.architectureFilter)) return false;

  const requestedVersion = filters.versionLineFilter.trim().toLowerCase().replace(/^v/, "");
  if (requestedVersion) {
    const searchable = [tag.version, tag.versionLine, tag.selector, tag.name, tag.baseTag]
      .map(value => String(value || "").toLowerCase().replace(/^v/, ""));
    if (!searchable.some(value => value === requestedVersion || value.startsWith(`${requestedVersion}-`) || value.startsWith(`${requestedVersion}.`))) return false;
  }

  const requestedCommit = filters.commitFilter.trim().toLowerCase();
  if (requestedCommit) {
    const searchable = [tag.commit, tag.ossRevision, tag.name, tag.canonicalReference]
      .map(value => String(value || "").toLowerCase());
    if (!searchable.some(value => value.includes(requestedCommit))) return false;
  }

  if (filters.pairStatusFilter === "verified" && !(tag.pairStatus === "verified" && tag.pairComplete)) return false;
  if (filters.pairStatusFilter === "attention" && (!tag.isPrimeHead || (tag.pairStatus === "verified" && tag.pairComplete))) return false;
  return true;
};

const tagSortValue = tag => String(tag?.name || tag?.reference || "");
const compareTagText = (left, right) => tagSortValue(left).localeCompare(tagSortValue(right), undefined, {
  numeric: true,
  sensitivity: "base",
});
const versionTuple = tag => String(tag?.version || tag?.versionLine || "")
  .replace(/^v/i, "")
  .split(".")
  .map(value => Number(value));
const compareVersion = (left, right, direction) => {
  const leftVersion = versionTuple(left);
  const rightVersion = versionTuple(right);
  const leftValid = leftVersion.length >= 2 && leftVersion.every(Number.isFinite);
  const rightValid = rightVersion.length >= 2 && rightVersion.every(Number.isFinite);
  if (leftValid !== rightValid) return leftValid ? -1 : 1;
  if (!leftValid) return compareTagText(left, right) * direction;
  for (let index = 0; index < Math.max(leftVersion.length, rightVersion.length); index += 1) {
    const compared = (leftVersion[index] || 0) - (rightVersion[index] || 0);
    if (compared) return compared * direction;
  }
  return compareTagText(left, right) * direction;
};
const sortableTime = value => {
  const timestamp = new Date(value || "").getTime();
  return Number.isFinite(timestamp) ? timestamp : null;
};
const compareOptionalTime = (left, right, direction) => {
  const leftTime = sortableTime(left);
  const rightTime = sortableTime(right);
  if ((leftTime == null) !== (rightTime == null)) return leftTime == null ? 1 : -1;
  if (leftTime == null) return 0;
  return (leftTime - rightTime) * direction;
};

const sortVisibleTags = (tags, filters) => {
  const visible = tags.filter(tag => tagMatchesQuickFilter(tag, filters.quickFilter) && tagMatchesAdvancedFilters(tag, filters));
  if (filters.sort === "fast") return visible;
  return visible
    .map((tag, index) => ({ tag, index }))
    .sort((left, right) => {
      let compared = 0;
      switch (filters.sort) {
      case "pair-rank": {
        const leftRank = left.tag.resolvedRank || Number.POSITIVE_INFINITY;
        const rightRank = right.tag.resolvedRank || Number.POSITIVE_INFINITY;
        compared = leftRank - rightRank;
        if (!compared) compared = compareOptionalTime(left.tag.pairCompletedAt, right.tag.pairCompletedAt, -1);
        break;
      }
      case "uploaded-desc":
        compared = compareOptionalTime(left.tag.uploadedAt, right.tag.uploadedAt, -1);
        break;
      case "uploaded-asc":
        compared = compareOptionalTime(left.tag.uploadedAt, right.tag.uploadedAt, 1);
        break;
      case "version-desc":
        compared = compareVersion(left.tag, right.tag, -1);
        break;
      case "version-asc":
        compared = compareVersion(left.tag, right.tag, 1);
        break;
      case "tag-desc":
        compared = compareTagText(left.tag, right.tag) * -1;
        break;
      default:
        compared = compareTagText(left.tag, right.tag);
      }
      return compared === 0 ? left.index - right.index : compared;
    })
    .map(item => item.tag);
};

export function prepareResultGroup(group, filters) {
  const tags = Array.isArray(group?.tags) ? group.tags : [];
  const decoratedTags = tags.map(tag => deriveTagMetadata(tag, group));
  const primeHeadCount = Number(group?.primeHeadCount);
  const movingPrimeHeadCount = Number(group?.movingPrimeHeadCount);
  const immutablePrimeHeadCount = Number(group?.immutablePrimeHeadCount);
  return {
    ...group,
    tags,
    imageRole: normalizedImageRole(group?.imageRole, group?.repository),
    companionRepository: String(group?.companionRepository || ""),
    primeHeadCount: Number.isFinite(primeHeadCount) ? primeHeadCount : decoratedTags.filter(tag => tag.isPrimeHead).length,
    movingPrimeHeadCount: Number.isFinite(movingPrimeHeadCount) ? movingPrimeHeadCount : decoratedTags.filter(tag => tag.isPrimeHead && tag.headKind === "moving").length,
    immutablePrimeHeadCount: Number.isFinite(immutablePrimeHeadCount) ? immutablePrimeHeadCount : decoratedTags.filter(tag => tag.isPrimeHead && tag.headKind === "immutable").length,
    visibleTags: sortVisibleTags(decoratedTags, filters).map(tag => {
      const reference = tagReference(group, tag);
      const sourceReference = digestReference(reference, tag.digest) || reference;
      const platform = inspectPlatformFromReference(reference) || "linux/amd64";
      return { ...tag, reference, sourceReference, platform, sourceKey: platform + " " + sourceReference };
    }),
  };
}
