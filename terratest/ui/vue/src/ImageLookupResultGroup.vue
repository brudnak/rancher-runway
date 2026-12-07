<template>
  <article
    class="min-w-0 overflow-hidden rounded-2xl border border-zinc-200 bg-white shadow-sm dark:border-white/10 dark:bg-zinc-900/60"
  >
    <div class="flex flex-col gap-3 border-b border-zinc-200/70 bg-zinc-50/75 px-4 py-4 dark:border-white/10 dark:bg-white/[0.025] sm:flex-row sm:items-start sm:justify-between">
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <h3 class="font-bold text-zinc-900 dark:text-zinc-100">{{ group.label || group.registry || "Registry" }}</h3>
          <span v-if="group.imageRole" class="rounded-full border border-zinc-200 bg-white px-2.5 py-0.5 text-[11px] font-bold text-zinc-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300">{{ roleLabel(group.imageRole) }}</span>
          <span class="rounded-full border px-2.5 py-0.5 text-[11px] font-bold" :class="groupStatusClass(group)">
            {{ group.error ? "Lookup error" : `${shownTags.length} of ${group.visibleTags.length} shown` }}
          </span>
          <span v-if="group.truncated" class="rounded-full border border-amber-200 bg-amber-50 px-2.5 py-0.5 text-[11px] font-bold text-amber-700 dark:border-amber-500/25 dark:bg-amber-500/10 dark:text-amber-300">Truncated</span>
          <span v-if="group.primeHeadCount" class="rounded-full border border-violet-200 bg-violet-50 px-2.5 py-0.5 text-[11px] font-bold text-violet-700 dark:border-violet-500/25 dark:bg-violet-500/10 dark:text-violet-300">{{ group.primeHeadCount }} Prime head{{ group.primeHeadCount === 1 ? "" : "s" }}</span>
          <span v-if="group.verifiedPrimeHeadCount" class="rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-bold text-emerald-700 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-300">{{ group.verifiedPrimeHeadCount }} verified</span>
          <span v-if="Number(group.invalidPrimeHeadCount || 0) + Number(group.missingCompanionCount || 0)" class="rounded-full border border-rose-200 bg-rose-50 px-2.5 py-0.5 text-[11px] font-bold text-rose-700 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-300">{{ Number(group.invalidPrimeHeadCount || 0) + Number(group.missingCompanionCount || 0) }} need attention</span>
        </div>
        <div class="mt-1 break-all font-mono text-xs text-zinc-500 dark:text-zinc-400">{{ group.reference || `${group.registry}/${group.repository}` }}</div>
        <div v-if="group.companionRepository" class="mt-1 break-all text-[11px] text-zinc-500 dark:text-zinc-500">Expected pair repository: <span class="font-mono">{{ group.companionRepository }}</span></div>
      </div>
      <div class="shrink-0 text-xs font-semibold text-zinc-500 dark:text-zinc-400">
        {{ Number(group.matched || 0) }} matched · {{ Number(group.scanned || 0) }} scanned
      </div>
    </div>

    <div v-if="group.error" class="border-b border-rose-200 bg-rose-50 px-4 py-3 text-sm leading-6 text-rose-800 dark:border-rose-500/20 dark:bg-rose-500/10 dark:text-rose-200">
      {{ group.error }}
    </div>
    <div v-if="group.truncated" class="border-b border-amber-200 bg-amber-50/70 px-4 py-2.5 text-xs font-semibold leading-5 text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200">
      <template v-if="scanMode === 'bounded'">
        Fast mode returned the first matching registry tags up to the 200-row limit, not a global newest or version order. Recent-date and verified-pair checks may scan farther for correctness. Choose an explicit sort for complete global ordering, or add a patch or SHA to narrow the search.
      </template>
      <template v-else-if="scanMode === 'complete'">
        The selected global sort was applied to all scanned matches, but the registry scan or 200-row result limit truncated this view. Add a release line, patch, or SHA to narrow the result set.
      </template>
      <template v-else>
        Results were truncated by the registry scan or 200-row limit. Add a release line, patch, or SHA to narrow the result set.
      </template>
    </div>

    <div v-if="group.visibleTags.length" class="il-image-list" ref="list" role="list">
      <article v-for="tag in shownTags" :key="tag.reference || tag.name" class="il-image-row" :class="{ 'il-image-selected': selectedReference === tag.reference }" role="listitem">
        <div class="il-image-main">
          <div class="iw-inline"><span class="il-role-mark"><Icon :name="tag.imageRole === 'agent' ? 'pulse' : 'boxes'"/></span><span class="iw-eyebrow">{{ roleLabel(tag.imageRole) }}</span><span v-if="tag.headKind" class="iw-caption">{{ headKindLabel(tag.headKind) }}</span></div>
          <button type="button" class="il-image-title" :title="`Inspect ${tag.reference}`" @click="emit('inspect', tag)">{{ tag.name || tag.reference }}<Icon name="arrow"/></button>
          <div class="il-tag-marks">
            <span class="iw-status" :class="channelClass(tag)">{{ tag.channel || 'unknown' }}</span>
            <span v-if="buildSources.has(tag.sourceKey) && buildSources.get(tag.sourceKey) !== 'Failed'" class="iw-status" title="Declared build source">{{ buildSources.get(tag.sourceKey) }}</span>
            <span v-if="tag.isPrimeHead" class="iw-status il-prime-mark">Prime head format</span>
            <span v-if="tag.isPrimeHead" class="iw-status" :class="pairStatusClass(tag)">{{ pairStatusLabel(tag) }}</span>
            <span v-if="tag.isPrimeHead && tag.resolvedRank" class="iw-caption">Pair rank #{{ tag.resolvedRank }}</span>
          </div>
          <p v-if="tag.pairError" class="il-row-warning">{{ tag.pairError }}</p>
        </div>
        <dl class="il-row-facts">
          <div><dt>Architecture</dt><dd>{{ architectureLabel(tag.architecture) }}</dd></div>
          <div>
            <dt>{{ tag.pairCompletedAt ? 'Pair completed' : tag.uploadedAt ? 'Uploaded' : tag.createdAt ? 'Created' : 'Timestamp' }}</dt>
            <dd>{{ formatDate(tag.pairCompletedAt || tag.uploadedAt || tag.createdAt) || 'Not reported' }}</dd>
          </div>
          <div v-if="tag.commit"><dt>Commit</dt><dd><code :title="tag.commit">{{ shortCommit(tag.commit) }}</code></dd></div>
          <div v-if="tag.size"><dt>Image size</dt><dd>{{ formatBytes(tag.size) }}</dd></div>
        </dl>
        <div class="il-row-actions">
          <button type="button" class="iw-icon-button" :aria-label="`Copy reference for ${tag.name}`"
            title="Copy image reference" @click="emit('copy', tag.reference)">
            <Icon name="copy"/>
          </button>
          <button type="button" class="iw-button" @click="emit('inspect', tag)">Inspect <Icon name="arrow"/></button>
        </div>
        <details v-if="tag.digest || tag.isPrimeHead || tag.baseTag" class="il-row-metadata">
          <summary>Build identity &amp; provenance <Icon name="chevron"/></summary>
          <dl>
            <div v-if="tag.digest"><dt>Observed digest</dt><dd><code>{{ tag.digest }}</code></dd></div>
            <div v-if="tag.baseTag"><dt>Base tag</dt><dd>{{ tag.baseTag }}</dd></div>
            <div v-if="tag.version"><dt>Patch</dt><dd>{{ normalizeVersionLabel(tag.version) }}</dd></div>
            <div v-if="tag.selector"><dt>Moving selector</dt><dd>{{ tag.selector }}</dd></div>
            <div v-if="tag.ossRevision"><dt>OSS revision</dt><dd><code>{{ tag.ossRevision }}</code></dd></div>
            <div v-if="tag.sourceRepository"><dt>Source</dt><dd>{{ tag.sourceRepository }}</dd></div>
            <div v-if="tag.companionReference">
              <dt>{{ tag.companionVerified ? 'Verified companion' : 'Expected companion' }}</dt>
              <dd><code>{{ tag.companionReference }}</code></dd>
            </div>
          </dl>
          <p v-if="tag.primeSourceValid === true">Canonical Prime source</p>
          <p v-if="tag.artifact">Registry artifact</p>
        </details>
      </article>
    </div>
    <div v-else-if="!group.error" class="px-5 py-8 text-center text-sm leading-6 text-zinc-500 dark:text-zinc-400">
      {{ group.tags.length ? "No loaded tags pass the current filters." : "No matching tags were found in this repository." }}
    </div>
    <div v-if="nextPageSize" class="flex justify-center px-4 py-3">
      <button type="button" class="iw-button" :aria-label="`Show ${nextPageSize} more tags for ${group.reference || group.repository}`" @click="showMore">
        Show {{ nextPageSize }} more
      </button>
    </div>
  </article>
</template>

<script setup>
import { computed, nextTick, ref } from "vue";
import Icon from "./HelmLabIcon.vue";
import {
  roleLabel, headKindLabel, pairStatusLabel, normalizeVersionLabel,
  shortCommit, formatDate, formatBytes,
} from "./image-tag-metadata.mjs";

const props = defineProps({
  group: { type: Object, required: true },
  scanMode: String,
  selectedReference: String,
  buildSources: { type: Map, required: true },
});
const emit = defineEmits(["inspect", "copy"]);

const pageSize = 20;
const limit = ref(pageSize);
const list = ref(null);
const shownTags = computed(() => props.group.visibleTags.slice(0, limit.value));
const nextPageSize = computed(() => Math.min(pageSize, props.group.visibleTags.length - shownTags.value.length));

async function showMore() {
  const firstNewIndex = shownTags.value.length;
  limit.value += pageSize;
  await nextTick();
  list.value?.children[firstNewIndex]?.querySelector(".il-image-title")?.focus();
}

const groupStatusClass = group => group?.error
  ? "border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-300"
  : group?.visibleTags?.length
    ? "border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-300"
    : "border-zinc-200 bg-white text-zinc-500 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-400";

const pairStatusClass = tag => {
  if (tag?.headKind === "moving") {
    return "border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-500/25 dark:bg-amber-500/10 dark:text-amber-300";
  }
  if (tag?.pairStatus === "verified" && tag?.pairComplete) {
    return "border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-300";
  }
  if (["missing", "invalid", "error"].includes(String(tag?.pairStatus || "").toLowerCase()) || tag?.pairError) {
    return "border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-300";
  }
  return "border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-500/25 dark:bg-amber-500/10 dark:text-amber-300";
};

const channelClass = tag => {
  const value = `${String(tag?.channel || "")} ${String(tag?.name || "")}`.toLowerCase();
  if (value.includes("head") || value.includes("devel") || value.includes("alpha") || value.includes("beta")) {
    return "border-violet-200 bg-violet-50 text-violet-700 dark:border-violet-500/25 dark:bg-violet-500/10 dark:text-violet-300";
  }
  if (value.includes("rcs")) {
    return "border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-500/25 dark:bg-sky-500/10 dark:text-sky-300";
  }
  if (/(?:^|[-.\s])rc(?:$|[-.\s\d])/.test(value)) {
    return "border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-500/25 dark:bg-amber-500/10 dark:text-amber-300";
  }
  if (value.includes("stable") || value.includes("release") || /^v?\d+\.\d+\.\d+$/.test(String(tag?.name || ""))) {
    return "border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-300";
  }
  return "border-zinc-200 bg-zinc-50 text-zinc-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300";
};

const architectureLabel = value => {
  const displayValue = item => String(item || "").toLowerCase() === "multi" ? "Unsuffixed / base tag" : String(item || "");
  if (Array.isArray(value)) return value.filter(Boolean).map(displayValue).join(", ") || "—";
  return displayValue(value) || "—";
};
</script>
