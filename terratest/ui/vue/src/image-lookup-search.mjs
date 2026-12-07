import { apiFetch } from "./store.js";
import { readImageJSON } from "./image-workspace.mjs";
import { primeMovingTagPattern } from "./image-tag-metadata.mjs";
import { parseFullReferenceInput } from "./image-lookup-reference.mjs";

async function requestTags(body, controller) {
  const result = await readImageJSON(signal => apiFetch("/api/images/search", {
    method: "POST",
    signal,
    body: JSON.stringify(body),
  }), controller, "Image search", 40000);
  if (!Array.isArray(result?.groups)) throw new Error("The registry search returned an invalid response. Try again.");
  return result;
}

export async function searchRegistryTags(request, controller) {
  try {
    const result = await requestTags(request, controller);
    return { ...result, legacyRequestFallback: false, aliasFallbackExpanded: false };
  } catch (error) {
    if (!/unknown field/i.test(String(error?.message || ""))) throw error;
  }

  // Older versions accept only the original request fields and don't expand moving patch heads.
  const { registry, repository, query, limit, includeArtifacts } = request;
  const legacyRequest = { registry, repository, query, limit, includeArtifacts };
  let result = await requestTags(legacyRequest, controller);
  const reference = parseFullReferenceInput(query);
  const selector = reference?.selector || query;
  const expandAlias = primeMovingTagPattern.test(selector) &&
    !result.groups.some(group => group?.tags?.length || group?.error);
  if (expandAlias) {
    const prefix = selector.toLowerCase().replace(/head$/, "");
    const expandedQuery = reference
      ? reference.reference.slice(0, -(selector.length + 1)) + ":" + prefix
      : prefix;
    result = await requestTags({ ...legacyRequest, query: expandedQuery }, controller);
  }
  return { ...result, legacyRequestFallback: true, aliasFallbackExpanded: expandAlias };
}
