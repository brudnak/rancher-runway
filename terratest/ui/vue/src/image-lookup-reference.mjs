const stripReferenceScheme = value => String(value || "")
  .trim()
  .replace(/^(?:docker|oci):\/\//i, "")
  .replace(/^https:\/\//i, "");

export const parseFullReferenceInput = value => {
  const reference = stripReferenceScheme(value);
  if (!reference || /\s/.test(reference)) return null;
  const lastSlash = reference.lastIndexOf("/");
  if (lastSlash <= 0) return null;
  const digestSeparator = reference.lastIndexOf("@");
  const tagSeparator = reference.lastIndexOf(":");
  const separator = digestSeparator > lastSlash ? digestSeparator : tagSeparator > lastSlash ? tagSeparator : -1;
  if (separator <= lastSlash || separator === reference.length - 1) return null;
  return {
    reference,
    selector: reference.slice(separator + 1),
    digest: reference[separator] === "@",
  };
};

export const tagReference = (group, tag) => {
  if (tag?.reference) return String(tag.reference);
  const repository = String(group?.repository || "").replace(/^\/+|\/+$/g, "");
  const registryHost = String(group?.registry || "").replace(/^https?:\/\//i, "").replace(/\/+$/g, "");
  const groupReference = String(group?.reference || "").trim();
  const base = groupReference || (registryHost && repository
    ? (repository === registryHost || repository.startsWith(`${registryHost}/`) ? repository : `${registryHost}/${repository}`)
    : repository || registryHost);
  return tag?.name && base ? `${base}:${tag.name}` : base;
};

export const inspectPlatformFromReference = reference => {
  const selector = parseFullReferenceInput(reference)?.selector || String(reference || "").trim();
  if (!selector || /^sha256:[0-9a-f]{64}$/i.test(selector)) return "";
  const explicitOS = selector.match(/(?:^|[-_.])(linux|windows)[-_.](amd64|arm64|s390x|ppc64le|386|arm)(?:[-_.](v\d+))?$/i);
  if (explicitOS) {
    return [explicitOS[1].toLowerCase(), explicitOS[2].toLowerCase(), explicitOS[3]?.toLowerCase()].filter(Boolean).join("/");
  }
  const bareArchitecture = selector.match(/(?:^|[-_.])(amd64|arm64|s390x|ppc64le|386|arm)(?:[-_.](v\d+))?$/i);
  if (!bareArchitecture) return "";
  return ["linux", bareArchitecture[1].toLowerCase(), bareArchitecture[2]?.toLowerCase()].filter(Boolean).join("/");
};
