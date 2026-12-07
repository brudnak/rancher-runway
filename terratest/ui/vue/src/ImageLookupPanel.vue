<template>
  <div class="image-workspace il-workspace" :class="{ 'il-focus': detailFocus && detailVisible }">
    <ImageWorkspaceHeader title="Image Lookup" eyebrow="Registry explorer" icon="boxes" description="Find builds and inspect their exact image references." :timestamp="searchedAtLabel"/>


    <form
      class="iw-search-form il-search-form"
      :aria-busy="searchLoading ? 'true' : 'false'"
      @submit.prevent="submitImageSearch"
    >
      <div class="il-search-grid">
        <label class="grid gap-1.5 text-sm font-semibold text-zinc-700 dark:text-zinc-300 xl:col-span-3">
          <span>Registry</span>
          <select
            v-model="registry"
            :disabled="searchLoading || customHasExplicitRegistry"
            class="h-11 w-full rounded-xl border border-zinc-200 bg-white px-3.5 text-sm font-semibold text-zinc-900 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 dark:border-white/10 dark:bg-zinc-900 dark:text-white"
          >
            <option v-for="option in registryOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <span v-if="customHasExplicitRegistry" class="text-xs font-normal leading-5 text-zinc-500 dark:text-zinc-400">The host in the custom repository takes priority.</span>
        </label>

        <label class="grid gap-1.5 text-sm font-semibold text-zinc-700 dark:text-zinc-300 xl:col-span-3">
          <span>Image family</span>
          <select
            v-model="imageFamily"
            :disabled="searchLoading"
            class="h-11 w-full rounded-xl border border-zinc-200 bg-white px-3.5 text-sm font-semibold text-zinc-900 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 dark:border-white/10 dark:bg-zinc-900 dark:text-white"
          >
            <option v-for="option in imageFamilyOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>

        <label class="grid gap-1.5 text-sm font-semibold text-zinc-700 dark:text-zinc-300 xl:col-span-4">
          <span>Find an image <span class="font-normal text-zinc-400">· tag, patch, SHA, or reference</span></span>
          <input
            ref="searchInput"
            v-model.trim="query"
            type="search"
            autocomplete="off"
            :disabled="searchLoading"
            placeholder="2.15.1, v2.15.1-head, SHA, or registry/image:tag"
            class="h-11 w-full rounded-xl border border-zinc-200 bg-white px-3.5 text-sm font-semibold text-zinc-900 outline-none placeholder:font-normal placeholder:text-zinc-400 focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 dark:border-white/10 dark:bg-zinc-900 dark:text-white dark:placeholder:text-zinc-500"
            @input="syncQuickFilterFromQuery($event.target.value)"
          />
        </label>

        <div class="flex items-end gap-2 xl:col-span-2">
          <button
            type="submit"
            :disabled="searchLoading || !searchRepository"
            class="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-xl bg-emerald-500 px-4 text-sm font-bold text-white shadow-md shadow-emerald-500/15 transition-colors hover:bg-emerald-600 disabled:cursor-not-allowed disabled:opacity-55"
          >
            <span v-if="searchLoading" class="spinner !h-4 !w-4 !border-[1.5px]"></span>
            <svg v-else xmlns="http://www.w3.org/2000/svg" class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2.25" aria-hidden="true">
              <path stroke-linecap="round" stroke-linejoin="round" d="m21 21-4.35-4.35m2.1-5.4a7.5 7.5 0 1 1-15 0 7.5 7.5 0 0 1 15 0Z" />
            </svg>
            {{ searchButtonLabel }}
          </button>
          <button v-if="searchLoading" type="button" class="iw-button" @click="cancelSearch">Cancel</button>
          <button
            v-if="searched || searchError"
            type="button"
            :disabled="searchLoading"
            class="inline-flex h-11 items-center justify-center rounded-xl border border-zinc-200 bg-white px-3.5 text-sm font-semibold text-zinc-600 hover:bg-zinc-50 dark:border-white/10 dark:bg-white/[0.05] dark:text-zinc-300 dark:hover:bg-white/[0.08]"
            title="Clear search results"
            aria-label="Clear image search results"
            @click="clearSearch"
          >
            Clear
          </button>
        </div>

        <label
          v-if="imageFamily === 'custom'"
          class="grid gap-1.5 text-sm font-semibold text-zinc-700 dark:text-zinc-300 md:col-span-2 xl:col-span-12"
        >
          <span>Custom full repository</span>
          <input
            v-model.trim="customRepository"
            type="text"
            autocomplete="off"
            spellcheck="false"
            :disabled="searchLoading"
            placeholder="registry.example.com/team/rancher (repository only; put the tag in Tag search)"
            class="h-11 w-full rounded-xl border border-zinc-200 bg-white px-3.5 font-mono text-sm text-zinc-900 outline-none placeholder:font-sans placeholder:text-zinc-400 focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 dark:border-white/10 dark:bg-zinc-900 dark:text-white dark:placeholder:text-zinc-500"
          />
        </label>
      </div>

      <div
        class="mt-4 flex flex-col gap-2 rounded-xl border px-3.5 py-3 text-xs leading-5 sm:flex-row sm:items-center sm:justify-between"
        :class="lookupHintClass"
      >
        <div class="min-w-0">
          <span class="font-bold">{{ lookupHintTitle }}</span>
          <span class="ml-1">{{ lookupHint }}</span>
        </div>
        <button
          v-if="primePatchSuggestion"
          type="button"
          :disabled="searchLoading"
          class="inline-flex h-9 shrink-0 items-center justify-center gap-2 rounded-lg border border-violet-300 bg-white px-3 font-bold text-violet-800 hover:bg-violet-50 disabled:opacity-55 dark:border-violet-500/30 dark:bg-white/[0.05] dark:text-violet-200 dark:hover:bg-violet-500/10"
          @click="findPrimePatchHeads"
        >
          Find {{ primePatchSuggestion }} builds
        </button>
        <button
          v-else-if="directInspectReference"
          type="button"
          :disabled="inspectLoading"
          class="inline-flex h-9 shrink-0 items-center justify-center gap-2 rounded-lg border border-emerald-300 bg-white px-3 font-bold text-emerald-800 hover:bg-emerald-50 disabled:opacity-55 dark:border-emerald-500/30 dark:bg-white/[0.05] dark:text-emerald-200 dark:hover:bg-emerald-500/10"
          @click="inspectExactInput"
        >
          <span v-if="inspectLoading" class="spinner !h-3.5 !w-3.5 !border-[1.5px]"></span>
          Inspect exact reference
        </button>
      </div>

      <div class="mt-4 flex flex-col gap-3 border-t border-zinc-200/70 pt-4 dark:border-white/10 sm:flex-row sm:items-center sm:justify-between">
        <fieldset class="min-w-0">
          <legend class="sr-only">Filter loaded tags by release channel</legend>
          <div class="flex flex-wrap gap-2" aria-label="Release channel filters">
            <button
              v-for="filter in quickFilters"
              :key="filter.id"
              type="button"
              :disabled="searchLoading"
              :aria-pressed="quickFilter === filter.id ? 'true' : 'false'"
              class="rounded-full border px-3 py-1.5 text-xs font-bold transition-colors"
              :class="quickFilter === filter.id
                ? 'border-emerald-500 bg-emerald-500 text-white shadow-sm shadow-emerald-500/15'
                : 'border-zinc-200 bg-white text-zinc-600 hover:border-emerald-300 hover:text-emerald-700 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300 dark:hover:border-emerald-500/40 dark:hover:text-emerald-300'"
              @click="applyQuickFilter(filter.id)"
            >
              {{ filter.label }}
            </button>
          </div>
        </fieldset>
        <div class="flex min-w-0 flex-col gap-2 sm:items-end">
          <div class="flex flex-wrap gap-2">
            <label class="inline-flex items-center gap-2 rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 text-xs font-bold text-zinc-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300">
              Build source
              <select v-model="buildSourceFilter" class="bg-transparent text-xs font-bold" title="Filter loaded tags by the image's declared source repository">
                <option value="">All</option>
                <option value="Community">Community</option>
                <option value="Prime">Prime</option>
                <option value="Unknown">Unknown</option>
              </select>
            </label>
            <label
              class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 text-xs font-bold text-zinc-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300"
              title="Show only unsuffixed base tags, hiding tags such as -linux-amd64 and -linux-arm64."
            >
              <input
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-zinc-300 text-emerald-500 accent-emerald-500"
                :checked="architectureFilter === 'multi'"
                :disabled="searchLoading"
                @change="setBaseTagsOnly($event.target.checked)"
              />
              <span>Base tags only</span>
            </label>
            <label
              class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 text-xs font-bold text-zinc-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300"
              title="Limit results to images with a reliable upload, creation, or verified-pair completion time in the last 30 days. Undated images are excluded."
            >
              <input
                v-model="recentOnly"
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-zinc-300 text-emerald-500 accent-emerald-500"
                :disabled="searchLoading"
                @change="handleRecentOnlyChange($event.target.checked)"
              />
              <span>Last 30 days</span>
            </label>
          </div>
          <p class="text-xs leading-5 text-zinc-500 dark:text-zinc-400">
            <template v-if="recentOnly">Uses known timestamps and may require a complete registry scan; undated images are excluded.</template>
            <template v-else>Advanced filters narrow the registry search.</template>
          </p>
        </div>
      </div>

      <details class="iw-disclosure il-advanced" :open="advancedOpen" @toggle="advancedOpen = $event.target.open"><summary><span><Icon name="sliders"/>Refine the search <span v-if="activeAdvancedFilterCount" class="iw-count">{{ activeAdvancedFilterCount }} active</span></span><span class="iw-caption">Architecture, Prime builds, version &amp; provenance <Icon name="chevron"/></span></summary>
      <div class="mt-4 grid gap-3 border-t border-zinc-200/70 pt-4 dark:border-white/10 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
        <label class="grid gap-1.5 text-xs font-bold text-zinc-600 dark:text-zinc-300">
          <span>Prime scope</span>
          <select v-model="primeHeadFilter" :disabled="searchLoading" class="h-10 rounded-xl border border-zinc-200 bg-white px-3 text-sm font-semibold text-zinc-900 outline-none focus:border-emerald-500 dark:border-white/10 dark:bg-zinc-900 dark:text-white">
            <option value="all">All images</option>
            <option value="only">Prime heads only</option>
            <option value="exclude">Exclude Prime heads</option>
          </select>
        </label>

        <label class="grid gap-1.5 text-xs font-bold text-zinc-600 dark:text-zinc-300">
          <span>Prime head form</span>
          <select v-model="headKindFilter" :disabled="searchLoading || primeHeadFilter === 'exclude'" class="h-10 rounded-xl border border-zinc-200 bg-white px-3 text-sm font-semibold text-zinc-900 outline-none focus:border-emerald-500 disabled:opacity-55 dark:border-white/10 dark:bg-zinc-900 dark:text-white">
            <option value="all">Moving + immutable</option>
            <option value="moving">Moving selectors</option>
            <option value="immutable">Immutable builds</option>
          </select>
        </label>

        <label class="grid gap-1.5 text-xs font-bold text-zinc-600 dark:text-zinc-300">
          <span>Architecture</span>
          <select v-model="architectureFilter" :disabled="searchLoading" class="h-10 rounded-xl border border-zinc-200 bg-white px-3 text-sm font-semibold text-zinc-900 outline-none focus:border-emerald-500 dark:border-white/10 dark:bg-zinc-900 dark:text-white">
            <option v-for="option in architectureOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>

        <label class="grid gap-1.5 text-xs font-bold text-zinc-600 dark:text-zinc-300">
          <span>Release line / patch</span>
          <input v-model.trim="versionLineFilter" type="text" inputmode="decimal" autocomplete="off" spellcheck="false" :disabled="searchLoading" placeholder="2.15 or 2.15.1" class="h-10 rounded-xl border border-zinc-200 bg-white px-3 font-mono text-sm text-zinc-900 outline-none placeholder:font-sans placeholder:text-zinc-400 focus:border-emerald-500 dark:border-white/10 dark:bg-zinc-900 dark:text-white" />
        </label>

        <label class="grid gap-1.5 text-xs font-bold text-zinc-600 dark:text-zinc-300">
          <span>Prime commit SHA</span>
          <input v-model.trim="commitFilter" type="text" autocomplete="off" spellcheck="false" :disabled="searchLoading" placeholder="7–40 hex characters" class="h-10 rounded-xl border border-zinc-200 bg-white px-3 font-mono text-sm text-zinc-900 outline-none placeholder:font-sans placeholder:text-zinc-400 focus:border-emerald-500 dark:border-white/10 dark:bg-zinc-900 dark:text-white" />
        </label>

        <label class="grid gap-1.5 text-xs font-bold text-zinc-600 dark:text-zinc-300">
          <span>Pair evidence</span>
          <select v-model="pairStatusFilter" :disabled="searchLoading" class="h-10 rounded-xl border border-zinc-200 bg-white px-3 text-sm font-semibold text-zinc-900 outline-none focus:border-emerald-500 dark:border-white/10 dark:bg-zinc-900 dark:text-white">
            <option value="all">All candidates</option>
            <option value="verified">Verified complete</option>
            <option value="attention">Needs attention</option>
          </select>
        </label>
      </div>

      <div class="mt-3 flex flex-col gap-2 text-xs leading-5 text-zinc-500 dark:text-zinc-400 sm:flex-row sm:items-center sm:justify-between">
        <span>Filters refine loaded rows immediately; Search applies supported filters at the registry lookup so matches beyond the current 200-tag page can be considered.<template v-if="recentOnly"> Images without reliable dates are excluded.</template></span>
        <button v-if="activeAdvancedFilterCount" type="button" :disabled="searchLoading" class="shrink-0 font-bold text-emerald-700 hover:underline dark:text-emerald-300" @click="resetAdvancedFilters">
          Reset {{ activeAdvancedFilterCount }} filter{{ activeAdvancedFilterCount === 1 ? "" : "s" }}
        </button>
      </div>
      </details>
    </form>

    <div v-if="searchError" role="alert" class="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm leading-6 text-rose-800 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-200">
      <div class="font-bold">Image search failed</div>
      <div class="mt-1 whitespace-pre-wrap break-words">{{ searchError }}</div>
      <AppBuildStamp />
    </div>

    <div v-if="recentInspections.length" class="il-recents"><span class="iw-caption">Recently inspected</span><button v-for="item in recentInspections" :key="item.reference + item.platform" type="button" :title="item.reference" @click="reopenInspection(item)"><Icon name="clock"/><span>{{ compactReference(item.reference) }}</span></button><button type="button" class="iw-text-button" @click="recentInspections = []">Clear</button></div>
    <div v-if="searchCancelled" class="iw-alert" role="status">Search cancelled. Adjust the filters or search again when ready.</div>
    <div class="il-layout" :class="{ 'il-with-details': detailVisible }">
      <section class="il-results grid min-w-0 gap-4">
        <div v-if="searchLoading" class="iw-progress" role="status"><span class="spinner"></span><div><h3>Looking through the registries…</h3><p>Matching tags and checking the requested evidence.</p><span class="iw-caption">{{ searchElapsed }}s elapsed · {{ registryOptions.find(item => item.value === registry)?.label || registry }}</span></div></div>
        <div v-else-if="searchError" class="rounded-2xl border border-dashed border-rose-200 bg-rose-50/50 px-6 py-8 text-center text-sm leading-6 text-rose-700 dark:border-rose-500/20 dark:bg-rose-500/[0.06] dark:text-rose-200">
          No results are being shown for the failed request. Review the error above, adjust the repository or tag, and try again.
        </div>

        <div v-else-if="!searched" class="il-start"><span class="iw-eyebrow">The right image, with context</span><h3>Find your next test build.</h3><p>Browse release tags, resolve a Prime server–agent pair, or go straight to an image’s manifest and build metadata.</p><div class="il-start-options"><button type="button" @click="browseHeads"><Icon name="layers"/><strong>Browse head builds</strong><span>Explore current tags across registries.</span><Icon name="arrow"/></button><button type="button" @click="preparePrimeSearch"><Icon name="diamond"/><strong>Find a Prime pair</strong><span>Start with a patch such as 2.15.1.</span><Icon name="arrow"/></button><button type="button" @click="prepareExactSearch"><Icon name="search"/><strong>Inspect a reference</strong><span>Paste an image tag or a pinned digest.</span><Icon name="arrow"/></button></div></div>
        <template v-else>
          <div class="il-metrics"><div><span>Visible tags</span><strong>{{ visibleTagCount }}</strong><small>of {{ totalMatched }} matching</small></div><div><span>Verified Prime pairs</span><strong>{{ verifiedPairCount }}</strong><small>unique complete pairs in view</small></div><div><span>Sources checked</span><strong>{{ groups.length }}</strong><small>{{ failedGroupCount ? `${failedGroupCount} need attention` : 'Registry / image combinations' }}</small></div></div>
          <div class="flex flex-col gap-3 rounded-xl border border-zinc-200 bg-zinc-50/70 px-4 py-3 dark:border-white/10 dark:bg-white/[0.025] sm:flex-row sm:items-center sm:justify-between">
            <div>
              <div class="text-sm font-bold text-zinc-900 dark:text-zinc-100">{{ resultSummary }}</div>
              <div class="mt-1 text-xs leading-5 text-zinc-500 dark:text-zinc-400">{{ scanSummary }}</div>
            </div>
            <div class="flex flex-wrap items-center gap-2 text-xs font-bold">
              <label class="inline-flex items-center gap-2 rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 text-zinc-500 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-400">
                <span>Sort</span>
                <select
                  v-model="resultSort"
                  class="max-w-[13rem] bg-transparent text-xs font-bold text-zinc-800 outline-none dark:text-zinc-200"
                  aria-label="Sort image tags"
                  @change="handleResultSortChange"
                >
                  <option value="fast">Fast · first matching tags</option>
                  <option value="pair-rank">Verified pair completion rank (when available)</option>
                  <option value="version-desc">Version / tag ↓</option>
                  <option value="version-asc">Version / tag ↑</option>
                  <option value="uploaded-desc">Upload time ↓ (when available)</option>
                  <option value="uploaded-asc">Upload time ↑ (when available)</option>
                  <option value="tag-asc">Tag A–Z</option>
                  <option value="tag-desc">Tag Z–A</option>
                </select>
              </label>
              <span class="rounded-full bg-emerald-100 px-3 py-1 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">{{ visibleTagCount }} pass filters</span>
              <span class="rounded-full bg-zinc-200/70 px-3 py-1 text-zinc-600 dark:bg-white/[0.07] dark:text-zinc-300">{{ totalMatched }} matched</span>
            </div>
          </div>

          <div v-if="buildSourceFilter && sourceCandidates.length" class="flex flex-wrap items-center gap-2 text-xs">
            <span role="status">{{ checkingSources ? 'Checking build sources…' : 'Build sources checked' }} {{ sourceCandidates.length - uncheckedSources.length - failedSources.length }} of {{ sourceCandidates.length }}<template v-if="failedSources.length"> · {{ failedSources.length }} failed</template></span>
            <button v-if="!checkingSources && uncheckedSources.length" type="button" class="iw-button" @click="checkSources(uncheckedSources)">Check next {{ Math.min(sourceBatchSize, uncheckedSources.length) }}</button>
            <button v-if="!checkingSources && failedSources.length" type="button" class="iw-text-button" @click="checkSources(failedSources, failedSources.length)">Retry failed checks</button>
          </div>

          <div v-if="!groups.length" class="rounded-2xl border border-dashed border-zinc-300 bg-zinc-50/60 px-6 py-10 text-center dark:border-white/15 dark:bg-white/[0.02]">
            <h3 class="text-base font-bold text-zinc-900 dark:text-zinc-100">No registry groups returned</h3>
            <p class="mt-2 text-sm leading-6 text-zinc-500 dark:text-zinc-400">Try a broader tag search or another registry and image family.</p>
          </div>

          <div v-else-if="!visibleTagCount" class="rounded-2xl border border-dashed border-zinc-300 bg-zinc-50/60 px-6 py-10 text-center dark:border-white/15 dark:bg-white/[0.02]">
            <h3 class="text-base font-bold text-zinc-900 dark:text-zinc-100">{{ buildSourceFilter && sourceCandidates.length ? 'No checked images match this build source' : 'No candidates pass the active filters' }}</h3>
            <p v-if="!buildSourceFilter || !sourceCandidates.length" class="mt-2 text-sm leading-6 text-zinc-500 dark:text-zinc-400">Try a broader tag search or change the active filters.</p>
          </div>

          <ImageLookupResultGroup
            v-for="group in displayGroups"
            :key="group.key || `${group.registry}/${group.repository}`"
            :group="group"
            :scan-mode="searchResponse?.scanMode"
            :selected-reference="selectedReference"
            :build-sources="buildSources"
            @inspect="inspectTag"
            @copy="copyText($event, 'Image reference copied')"
          />
        </template>
      </section>

      <aside
        v-if="detailVisible"
        ref="detailPanel" tabindex="-1" aria-label="Image details"
        class="il-inspector"
        :aria-busy="inspectLoading ? 'true' : 'false'"
      >
        <ImageInspectionDetails
          v-model:platform="inspectPlatform"
          v-model:focused="detailFocus"
          :selected-reference="selectedReference"
          :inspection="inspection"
          :inspect-loading="inspectLoading"
          :inspect-error="inspectError"
          @inspect="inspectReference"
          @close="closeDetails"
          @copy="copyText"
        />
      </aside>
    </div>

    <footer class="iw-footer"><span>Registry metadata · no Docker daemon needed</span><span>Inspections stay in this session</span></footer>
    <div
      v-if="copyNotice"
      class="pointer-events-none fixed bottom-5 right-5 z-[9999] max-w-sm rounded-xl border border-emerald-200 bg-white px-4 py-3 text-sm font-bold text-emerald-800 shadow-xl dark:border-emerald-500/25 dark:bg-zinc-900 dark:text-emerald-200"
      role="status"
    >
      {{ copyNotice }}<AppBuildStamp />
    </div>
  </div>
</template>

<script setup>
import AppBuildStamp from "./AppBuildStamp.vue";
import { computed, nextTick, onMounted, onBeforeUnmount, ref, watch } from "vue";
import { writeTextToClipboard } from "./clipboard.js";
import { apiFetch, activeTab } from "./store.js";
import Icon from './HelmLabIcon.vue';
import ImageInspectionDetails from './ImageInspectionDetails.vue';
import ImageWorkspaceHeader from './ImageWorkspaceHeader.vue';
import { readImageJSON } from './image-workspace.mjs';

import ImageLookupResultGroup from "./ImageLookupResultGroup.vue";
import { primeMovingTagPattern, primeImmutableTagPattern } from "./image-tag-metadata.mjs";
import { parseFullReferenceInput, inspectPlatformFromReference } from "./image-lookup-reference.mjs";
import { useImageBuildSources, sourceBatchSize } from "./use-image-build-sources.mjs";
import { searchRegistryTags } from "./image-lookup-search.mjs";
import { prepareResultGroup } from "./image-lookup-results.mjs";

const registryOptions = [
  { value: "all", label: "All known registries" },
  { value: "stgregistry.suse.com", label: "SUSE staging · Prime heads" },
  { value: "registry.rancher.com", label: "Rancher Prime · released" },
  { value: "registry.suse.com", label: "SUSE registry" },
  { value: "docker.io", label: "Docker Hub" },
];

const imageFamilyOptions = [
  { value: "all", label: "All Rancher images" },
  { value: "rancher/rancher-server", label: "Rancher server" },
  { value: "rancher/rancher", label: "Rancher legacy / Docker" },
  { value: "rancher/rancher-agent", label: "Rancher agent" },
  { value: "rancher/rancher-webhook", label: "Rancher webhook" },
  { value: "custom", label: "Custom repository" },
];

const quickFilters = [
  { id: "prime-head", label: "Prime heads" },
  { id: "head", label: "Head" },
  { id: "devel", label: "Devel" },
  { id: "alpha", label: "Alpha" },
  { id: "rcs", label: "RCS" },
  { id: "rc", label: "RC" },
  { id: "stable", label: "Stable" },
  { id: "all", label: "All" },
];

const registry = ref("all");
const imageFamily = ref("all");
const customRepository = ref("");
const query = ref("head");
const quickFilter = ref("head");
const searched = ref(false);
const searchLoading = ref(false);
const searchError = ref("");
const searchResponse = ref(null);
const primeHeadFilter = ref("all");
const headKindFilter = ref("all");
const architectureFilter = ref("all");
const versionLineFilter = ref("");
const commitFilter = ref("");
const pairStatusFilter = ref("all");
const recentOnly = ref(false);
const resultSort = ref("fast");
const resultSortTouched = ref(false);

const selectedReference = ref("");
const inspectPlatform = ref("linux/amd64");
const inspectLoading = ref(false);
const inspectError = ref("");
const inspection = ref(null);
const copyNotice = ref("");

let searchController = null;
let inspectController = null;
let copyNoticeTimer = null;

watch([
  registry,
  imageFamily,
  customRepository,
  query,
  primeHeadFilter,
  headKindFilter,
  architectureFilter,
  versionLineFilter,
  commitFilter,
  pairStatusFilter,
  recentOnly,
], () => {
  if (!searchLoading.value) searchError.value = "";
});

watch(primeHeadFilter, value => {
  if (value === "exclude") headKindFilter.value = "all";
  if (value !== "only" && quickFilter.value === "prime-head") quickFilter.value = "head";
  if (value === "only" && imageFamily.value !== "custom") {
    registry.value = "stgregistry.suse.com";
    if (imageFamily.value === "rancher/rancher-webhook") imageFamily.value = "all";
  }
});

watch(headKindFilter, value => {
  if (value !== "all") primeHeadFilter.value = "only";
});

watch([commitFilter, pairStatusFilter], ([commit, pairStatus]) => {
  if (commit.trim() || pairStatus !== "all") primeHeadFilter.value = "only";
});

const searchRepository = computed(() => (
  imageFamily.value === "custom" ? customRepository.value.trim() : imageFamily.value
));
const customHasExplicitRegistry = computed(() => {
  if (imageFamily.value !== "custom") return false;
  const normalized = normalizeCustomRepository(customRepository.value);
  const first = normalized.split("/", 1)[0].toLowerCase();
  return normalized.includes("/") && (first.includes(".") || first.includes(":") || first === "localhost");
});

const channelQueryIDs = new Set(["head", "devel", "alpha", "rcs", "rc", "stable", "all"]);
const quickFilterIDs = new Set(quickFilters.map(filter => filter.id));

const syncQuickFilterFromQuery = value => {
  const normalized = String(value || "").trim().toLowerCase();
  if (normalized === "prime-head" || normalized === "primehead") {
    quickFilter.value = "prime-head";
    primeHeadFilter.value = "only";
    registry.value = "stgregistry.suse.com";
    if (imageFamily.value === "rancher/rancher-webhook") imageFamily.value = "all";
    return;
  }
  quickFilter.value = normalized && channelQueryIDs.has(normalized) ? normalized : "all";
};

const applyQuickFilter = filter => {
  quickFilter.value = quickFilterIDs.has(filter) ? filter : "all";
  if (quickFilter.value === "prime-head") {
    query.value = "head";
    primeHeadFilter.value = "only";
    headKindFilter.value = "all";
    registry.value = "stgregistry.suse.com";
    if (imageFamily.value === "rancher/rancher-webhook") imageFamily.value = "all";
  } else {
    query.value = quickFilter.value === "all" ? "" : quickFilter.value;
  }
  if (searched.value && !searchLoading.value) {
    void searchImages();
  }
};

const rerunCompletedSearch = () => {
  if (searched.value && !searchLoading.value && searchResponse.value) void searchImages();
};

const setBaseTagsOnly = checked => {
  architectureFilter.value = checked ? "multi" : "all";
  rerunCompletedSearch();
};

const handleRecentOnlyChange = checked => {
  recentOnly.value = checked === true;
  rerunCompletedSearch();
};

const resetAdvancedFilters = () => {
  primeHeadFilter.value = "all";
  headKindFilter.value = "all";
  architectureFilter.value = "all";
  versionLineFilter.value = "";
  commitFilter.value = "";
  pairStatusFilter.value = "all";
  recentOnly.value = false;
  if (quickFilter.value === "prime-head") {
    quickFilter.value = "head";
    query.value = "head";
  }
  rerunCompletedSearch();
};

const activeAdvancedFilterCount = computed(() => [
  primeHeadFilter.value !== "all",
  headKindFilter.value !== "all",
  architectureFilter.value !== "all",
  Boolean(versionLineFilter.value.trim()),
  Boolean(commitFilter.value.trim()),
  pairStatusFilter.value !== "all",
  recentOnly.value,
].filter(Boolean).length);

const queryReferenceDetails = computed(() => parseFullReferenceInput(query.value));
const querySelector = computed(() => String(queryReferenceDetails.value?.selector || query.value || "").trim());
const primePatchSuggestion = computed(() => {
  if (queryReferenceDetails.value) return "";
  const queryMatch = querySelector.value.match(/^v?(\d+\.\d+\.\d+)$/i);
  const versionMatch = (quickFilter.value === "prime-head" || primeHeadFilter.value === "only")
    ? versionLineFilter.value.trim().match(/^v?(\d+\.\d+\.\d+)$/i)
    : null;
  const patch = queryMatch?.[1] || versionMatch?.[1] || "";
  return patch ? `v${patch}-head` : "";
});
const isPrimeMovingSelectorInput = computed(() => primeMovingTagPattern.test(querySelector.value));
const isImmutablePrimeHeadInput = computed(() => primeImmutableTagPattern.test(querySelector.value));
const selectedLookupBase = computed(() => {
  const repository = imageFamily.value === "custom"
    ? normalizeCustomRepository(customRepository.value)
    : imageFamily.value;
  if (!repository || repository === "all" || repository === "custom" || parseFullReferenceInput(repository)) return "";
  if (customHasExplicitRegistry.value) return repository;
  return registry.value !== "all" ? `${registry.value}/${repository.replace(/^\/+/, "")}` : "";
});
const directInspectReference = computed(() => {
  const details = queryReferenceDetails.value;
  if (isPrimeMovingSelectorInput.value) return "";
  if (details) return details.reference;
  const selector = querySelector.value;
  if (!selectedLookupBase.value || !selector || channelQueryIDs.has(selector.toLowerCase()) || ["prime-head", "primehead"].includes(selector.toLowerCase())) return "";
  if (/^sha256:[0-9a-f]{64}$/i.test(selector)) return `${selectedLookupBase.value}@${selector}`;
  return /^[0-9A-Za-z_][0-9A-Za-z_.-]{0,127}$/.test(selector) ? `${selectedLookupBase.value}:${selector}` : "";
});
const searchButtonLabel = computed(() => searchLoading.value
  ? "Searching"
  : primePatchSuggestion.value
    ? "Find Prime builds"
    : isPrimeMovingSelectorInput.value
      ? "Discover candidates"
      : "Search"
);
const lookupHintTitle = computed(() => primePatchSuggestion.value
  ? "Patch version detected."
  : isPrimeMovingSelectorInput.value
    ? "Moving Prime selector detected."
    : directInspectReference.value
      ? "Exact reference detected."
      : "Direct lookup supported."
);
const lookupHint = computed(() => {
  if (primePatchSuggestion.value) {
    return `Use ${primePatchSuggestion.value} to discover and rank its immutable staging server/agent pairs instead of scanning every head tag.`;
  }
  if (isPrimeMovingSelectorInput.value) {
    return "A patch alias often has no literal manifest. Discovery expands it to immutable staging tags and, when available, ranks verified server/agent pairs by pair completion time.";
  }
  if (directInspectReference.value) {
    return "Search looks up the exact repository tag or digest; Inspect reads that reference immediately without depending on a tag-list result.";
  }
  return "Enter a patch such as 2.15.1 for a one-click Prime lookup, or paste a full image:tag or image@sha256 reference to inspect it directly.";
});
const lookupHintClass = computed(() => primePatchSuggestion.value || isPrimeMovingSelectorInput.value
  ? "border-violet-200 bg-violet-50/70 text-violet-800 dark:border-violet-500/25 dark:bg-violet-500/10 dark:text-violet-200"
  : directInspectReference.value
    ? "border-emerald-200 bg-emerald-50/70 text-emerald-800 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-200"
    : "border-zinc-200 bg-white text-zinc-600 dark:border-white/10 dark:bg-white/[0.025] dark:text-zinc-300"
);

const inspectExactInput = () => {
  if (!directInspectReference.value) return;
  const inferredPlatform = inspectPlatformFromReference(directInspectReference.value);
  if (inferredPlatform) inspectPlatform.value = inferredPlatform;
  void inspectReference(directInspectReference.value);
};

const findPrimePatchHeads = () => {
  if (!primePatchSuggestion.value) return;
  query.value = primePatchSuggestion.value;
  quickFilter.value = "prime-head";
  primeHeadFilter.value = "only";
  headKindFilter.value = "all";
  registry.value = "stgregistry.suse.com";
  if (imageFamily.value === "rancher/rancher-webhook") imageFamily.value = "all";
  void searchImages();
};

const submitImageSearch = () => {
  if (primePatchSuggestion.value) {
    findPrimePatchHeads();
    return;
  }
  void searchImages();
};

const groups = computed(() => (
  Array.isArray(searchResponse.value?.groups) ? searchResponse.value.groups : []
));

const architectureOptions = computed(() => {
  const architectures = new Set(["multi", "amd64", "arm64", "s390x", "ppc64le", "386", "arm"]);
  groups.value.forEach(group => {
    (Array.isArray(group?.tags) ? group.tags : []).forEach(tag => {
      const values = Array.isArray(tag?.architecture) ? tag.architecture : [tag?.architecture];
      values.flatMap(value => String(value || "").split(/[\s,]+/)).forEach(value => {
        const normalized = value.trim().toLowerCase();
        if (normalized) architectures.add(normalized);
      });
    });
  });
  return [
    { value: "all", label: "All architectures" },
    ...[...architectures].sort((left, right) => left.localeCompare(right)).map(value => ({
      value,
      label: value === "multi" ? "Unsuffixed / base tag" : value,
    })),
  ];
});

const quickFilterLabel = computed(() => (
  quickFilters.find(filter => filter.id === quickFilter.value)?.label || "All"
));

const resultFilters = computed(() => ({
  quickFilter: quickFilter.value,
  primeHeadFilter: primeHeadFilter.value,
  headKindFilter: headKindFilter.value,
  architectureFilter: architectureFilter.value,
  versionLineFilter: versionLineFilter.value,
  commitFilter: commitFilter.value,
  pairStatusFilter: pairStatusFilter.value,
  sort: resultSort.value,
}));
const candidateGroups = computed(() => groups.value
  .map(group => prepareResultGroup(group, resultFilters.value))
  .filter(group => group.visibleTags.length || group.error || activeAdvancedFilterCount.value === 0));

const {
  buildSourceFilter, buildSources, checkingSources, sourceCandidates,
  uncheckedSources, failedSources, checkSources, displayGroups, recordInspection,
} = useImageBuildSources(candidateGroups, searchResponse);

const visibleTagCount = computed(() => displayGroups.value.reduce((total, group) => total + group.visibleTags.length, 0));
const totalMatched = computed(() => groups.value.reduce((total, group) => total + Number(group?.matched || 0), 0));
const totalScanned = computed(() => groups.value.reduce((total, group) => total + Number(group?.scanned || 0), 0));
const totalRecentExcluded = computed(() => groups.value.reduce((total, group) => total + Number(group?.recentExcludedCount || 0), 0));
const totalUnknownTimestamps = computed(() => groups.value.reduce((total, group) => total + Number(group?.unknownTimestampCount || 0), 0));
const failedGroupCount = computed(() => groups.value.filter(group => group?.error).length);
const visiblePrimeHeadCount = computed(() => displayGroups.value.reduce((total, group) => (
  total + group.visibleTags.filter(tag => tag.isPrimeHead).length
), 0));
const verifiedPairCount = computed(() => {
  const exactPairs = new Set();
  displayGroups.value.forEach(group => {
    group.visibleTags.forEach(tag => {
      if (!tag.isPrimeHead || tag.pairStatus !== "verified" || !tag.pairComplete) return;
      const registryHost = String(group.registry || "").trim().toLowerCase();
      const exactTag = String(tag.name || "").trim().toLowerCase();
      if (registryHost && exactTag) exactPairs.add(`${registryHost}:${exactTag}`);
    });
  });
  return exactPairs.size;
});

const resultSummary = computed(() => {
  const sourceCount = groups.value.length;
  const sourceLabel = `${sourceCount} source group${sourceCount === 1 ? "" : "s"}`;
  const queryLabel = quickFilter.value === "prime-head"
    ? "Prime heads"
    : String(searchResponse.value?.requestedQuery || searchResponse.value?.query || query.value || "").trim();
  return queryLabel
    ? `${totalMatched.value} matching tag${totalMatched.value === 1 ? "" : "s"} for “${queryLabel}” across ${sourceLabel}.`
    : `${totalMatched.value} tag${totalMatched.value === 1 ? "" : "s"} returned across ${sourceLabel}.`;
});

const scanSummary = computed(() => {
  const pieces = [`${totalScanned.value} tag${totalScanned.value === 1 ? "" : "s"} scanned`];
  if (recentOnly.value) pieces.push("complete date-evidence scan");
  else if (searchResponse.value?.scanMode === "bounded") pieces.push("fast bounded registry order");
  if (searchResponse.value?.scanMode === "complete") pieces.push("complete global ordering");
  if (quickFilter.value !== "all") pieces.push(`${quickFilterLabel.value} filter active`);
  if (activeAdvancedFilterCount.value) pieces.push(`${activeAdvancedFilterCount.value} detailed filter${activeAdvancedFilterCount.value === 1 ? "" : "s"}`);
  if (recentOnly.value) {
    const cutoff = String(searchResponse.value?.recentCutoff || "").trim();
    const cutoffDate = cutoff ? new Date(cutoff) : null;
    const cutoffLabel = cutoffDate && !Number.isNaN(cutoffDate.getTime()) ? cutoffDate.toLocaleString() : cutoff;
    pieces.push(cutoffLabel ? `30-day cutoff ${cutoffLabel}` : "last 30 days");
    if (totalRecentExcluded.value) pieces.push(`${totalRecentExcluded.value} older excluded`);
    if (totalUnknownTimestamps.value) pieces.push(`${totalUnknownTimestamps.value} undated excluded`);
  }
  if (searchResponse.value?.aliasFallbackExpanded) pieces.push("selector expanded with compatibility fallback");
  if (searchResponse.value?.legacyRequestFallback) pieces.push("legacy API compatibility mode");
  if (visiblePrimeHeadCount.value) pieces.push(`${visiblePrimeHeadCount.value} Prime-head candidate${visiblePrimeHeadCount.value === 1 ? "" : "s"}`);
  if (verifiedPairCount.value) pieces.push(`${verifiedPairCount.value} verified complete pair${verifiedPairCount.value === 1 ? "" : "s"}`);
  if (failedGroupCount.value) pieces.push(`${failedGroupCount.value} registry error${failedGroupCount.value === 1 ? "" : "s"}`);
  return pieces.join(" · ");
});

const searchedAtLabel = computed(() => {
  const value = searchResponse.value?.searchedAt;
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? String(value) : `Searched ${date.toLocaleTimeString()}`;
});

const detailVisible = computed(() => Boolean(selectedReference.value || inspectLoading.value || inspectError.value || inspection.value));
const normalizeCustomRepository = value => String(value || "")
  .trim()
  .replace(/^docker:\/\//i, "")
  .replace(/^https?:\/\//i, "")
  .replace(/\/+$/, "");

const resultSortRequest = pairLookupEligible => {
  switch (resultSort.value) {
  case "fast": return { scanMode: "bounded", sortBy: "natural", sortOrder: "desc" };
  case "pair-rank": return pairLookupEligible
    ? { scanMode: "complete", sortBy: "pair-completed", sortOrder: "desc" }
    : { scanMode: "complete", sortBy: "natural", sortOrder: "desc" };
  case "uploaded-desc": return { scanMode: "complete", sortBy: "uploaded", sortOrder: "desc" };
  case "uploaded-asc": return { scanMode: "complete", sortBy: "uploaded", sortOrder: "asc" };
  case "version-asc": return { scanMode: "complete", sortBy: "version", sortOrder: "asc" };
  case "version-desc": return { scanMode: "complete", sortBy: "version", sortOrder: "desc" };
  case "tag-desc": return { scanMode: "complete", sortBy: "tag", sortOrder: "desc" };
  case "tag-asc": return { scanMode: "complete", sortBy: "tag", sortOrder: "asc" };
  default: return { scanMode: "bounded", sortBy: "natural", sortOrder: "desc" };
  }
};

const searchImages = async () => {
  if (searchLoading.value) return;
  searchCancelled.value = false;
  if (!resultSortTouched.value) {
    resultSort.value = isPrimeMovingSelectorInput.value ? "pair-rank" : "fast";
  }
  if ((isPrimeMovingSelectorInput.value || isImmutablePrimeHeadInput.value)
    && !queryReferenceDetails.value
    && imageFamily.value !== "custom") {
    registry.value = "stgregistry.suse.com";
    if (imageFamily.value === "rancher/rancher-webhook") imageFamily.value = "all";
  }

  const normalizedVersionLine = versionLineFilter.value.trim().replace(/^v/i, "");
  if (normalizedVersionLine && !/^\d+\.\d+(?:\.\d+)?$/.test(normalizedVersionLine)) {
    searchResponse.value = null;
    searched.value = false;
    searchError.value = "Release line / patch must look like 2.15 or 2.15.1.";
    return;
  }
  const normalizedCommit = commitFilter.value.trim().toLowerCase();
  if (normalizedCommit && !/^[0-9a-f]{7,40}$/.test(normalizedCommit)) {
    searchResponse.value = null;
    searched.value = false;
    searchError.value = "Commit SHA must contain 7–40 hexadecimal characters.";
    return;
  }

  const repository = imageFamily.value === "custom"
    ? normalizeCustomRepository(customRepository.value)
    : imageFamily.value;
  if (!repository) {
    searchResponse.value = null;
    searched.value = false;
    closeDetails();
    searchError.value = "Enter a full custom repository before searching.";
    return;
  }
  if (repository !== "all" && !repository.includes("/")) {
    searchResponse.value = null;
    searched.value = false;
    closeDetails();
    searchError.value = "Repository must include an image path, such as rancher/rancher or registry.example.com/team/image.";
    return;
  }

  searchController?.abort();
  const controller = new AbortController();
  searchController = controller;
  searchLoading.value = true;
  searchError.value = "";
  searched.value = false;
  searchResponse.value = null;
  closeDetails();

  try {
    const normalizedQuery = query.value.trim();
    const requestQuery = ["prime-head", "primehead"].includes(normalizedQuery.toLowerCase()) ? "head" : normalizedQuery;
    const queryReference = queryReferenceDetails.value?.reference || "";
    const referenceSelectorOffset = queryReferenceDetails.value?.digest
      ? queryReference.lastIndexOf("@")
      : queryReference.lastIndexOf(":");
    const referenceBase = queryReference
      ? queryReference.slice(0, referenceSelectorOffset)
      : "";
    const referenceParts = referenceBase.split("/");
    const effectiveRegistry = queryReference ? referenceParts[0]?.toLowerCase() : registry.value;
    const effectiveRepository = queryReference ? referenceParts.slice(1).join("/") : repository.replace(/^stgregistry\.suse\.com\//i, "");
    const primePairSelector = isPrimeMovingSelectorInput.value
      || isImmutablePrimeHeadInput.value
      || ((quickFilter.value === "prime-head" || primeHeadFilter.value === "only") && /^\d+\.\d+\.\d+$/.test(normalizedVersionLine));
    const pairLookupEligible = primePairSelector
      && (effectiveRegistry === "all" || effectiveRegistry === "stgregistry.suse.com")
      && ["all", "rancher/rancher-server", "rancher/rancher", "rancher/rancher-agent"].includes(effectiveRepository);
    const sortRequest = resultSortRequest(pairLookupEligible);
    const supportedArchitectures = new Set(["all", "multi", "amd64", "arm64", "s390x", "ppc64le", "386", "arm"]);
    const requestedChannel = quickFilter.value === "prime-head"
      ? "head"
      : channelQueryIDs.has(quickFilter.value) && quickFilter.value !== "all"
        ? quickFilter.value
        : "all";
    const requestBody = {
      registry: registry.value,
      repository,
      query: requestQuery,
      limit: 200,
      includeArtifacts: false,
      channel: requestedChannel,
      architecture: supportedArchitectures.has(architectureFilter.value) ? architectureFilter.value : "all",
      primeHead: quickFilter.value === "prime-head" ? "only" : primeHeadFilter.value,
      headKind: primeHeadFilter.value === "exclude" ? "all" : headKindFilter.value,
      versionLine: normalizedVersionLine,
      commit: normalizedCommit,
      pairStatus: pairLookupEligible && pairStatusFilter.value === "verified" ? "verified" : "all",
      recentDays: recentOnly.value ? 30 : 0,
      scanMode: sortRequest.scanMode,
      sortBy: sortRequest.sortBy,
      sortOrder: sortRequest.sortOrder,
    };
    const payload = await searchRegistryTags(requestBody, controller);
    if (disposed || searchController !== controller || controller.signal.aborted) return;
    searchResponse.value = { ...payload, requestedQuery: normalizedQuery };
    searched.value = true;
  } catch (error) {
    if (!disposed && searchController === controller && error?.name !== "AbortError") {
      searchError.value = error instanceof Error ? error.message : "Image search failed.";
    }
  } finally {
    if (searchController === controller) {
      searchLoading.value = false;
    }
  }
};

const handleResultSortChange = async () => {
  resultSortTouched.value = true;
  if (!searched.value || searchLoading.value || !searchResponse.value) return;
  await searchImages();
};

const clearSearch = () => {
  searchController?.abort();
  searchController = null; searchCancelled.value = false;
  searchLoading.value = false;
  searchError.value = "";
  searchResponse.value = null;
  searched.value = false;
  closeDetails();
};

const inspectTag = tag => {
  const reference = tag.reference;
  if (!reference) return;
  const inferredPlatform = buildSourceFilter.value ? tag.platform : inspectPlatformFromReference(tag?.name) || inspectPlatformFromReference(reference);
  if (inferredPlatform) inspectPlatform.value = inferredPlatform;
  inspectReference(reference);
};

const inspectReference = async reference => {
  reference = String(reference || "").trim();
  if (!reference) return;

  if (!detailVisible.value) inspectTrigger = document.activeElement;
  if (!searched.value && !searchLoading.value) detailFocus.value = true;
  inspectController?.abort();
  const controller = new AbortController();
  inspectController = controller;
  const platform = inspectPlatform.value;
  selectedReference.value = reference;
  inspectLoading.value = true;
  inspectError.value = "";
  inspection.value = null;
  await nextTick();
  detailPanel.value?.focus({preventScroll:true});
  if (window.innerWidth < 1100) detailPanel.value?.scrollIntoView({block:"start"});

  try {
    const payload = await readImageJSON(signal => apiFetch("/api/images/inspect", {
      method: "POST",
      signal,
      body: JSON.stringify({
        reference,
        platform,
        includeBuildYaml: true,
      }),
    }), controller, "Image inspection", 100000);
    if (disposed || inspectController !== controller || controller.signal.aborted) return;
    if (!payload || typeof payload !== "object" || Array.isArray(payload) || !payload.digest) throw new Error("The image inspection returned an invalid response. Try again.");
    inspection.value = { ...payload, reference: payload.reference || reference };
    recordInspection(reference, platform, payload);
    recentInspections.value = [{reference, platform}, ...recentInspections.value.filter(item => item.reference !== reference || item.platform !== platform)].slice(0,5);
  } catch (error) {
    if (!disposed && inspectController === controller && error?.name !== "AbortError") {
      inspectError.value = error instanceof Error ? error.message : "Image inspection failed.";
    }
  } finally {
    if (inspectController === controller) {
      inspectLoading.value = false;
    }
  }
};

const closeDetails = () => {
  inspectController?.abort();
  inspectController = null; detailFocus.value = false;
  if (inspectTrigger?.isConnected && activeTab.value === "images") inspectTrigger.focus({preventScroll:true});
  inspectTrigger = null;
  inspectLoading.value = false;
  inspectError.value = "";
  inspection.value = null;
  selectedReference.value = "";
};

const copyText = async (value, successMessage) => {
  value = String(value || "");
  if (!value) return;
  try {
    await writeTextToClipboard(value);
    if (disposed) return;
    copyNotice.value = successMessage;
  } catch (_) {
    if (disposed) return;
    copyNotice.value = "Clipboard access is unavailable.";
  }
  window.clearTimeout(copyNoticeTimer);
  copyNoticeTimer = window.setTimeout(() => {
    copyNotice.value = "";
  }, 2600);
};

const advancedOpen = ref(false), detailFocus = ref(false), searchInput = ref(null), detailPanel = ref(null), recentInspections = ref([]), searchCancelled = ref(false), searchElapsed = ref(0);
let disposed = false, inspectTrigger = null, searchTimer;
watch(searchLoading, value => { clearInterval(searchTimer); searchElapsed.value=0; if(value) { const start=Date.now(); searchTimer=setInterval(()=>{searchElapsed.value=Math.floor((Date.now()-start)/1000);},1000); } });
function cancelSearch() { searchController?.abort(); searchController=null; searchLoading.value=false; searchCancelled.value=true; }
function compactReference(value) { const last=value.split('/').pop(); return last.length > 55 ? last.slice(0,52)+'…' : last; }
function reopenInspection(item) { inspectPlatform.value=item.platform; inspectReference(item.reference); }
function browseHeads() { applyQuickFilter('head'); if(!searched.value && !searchLoading.value) searchImages(); }
async function preparePrimeSearch() { applyQuickFilter('prime-head'); query.value=''; await nextTick(); searchInput.value?.focus(); }
async function prepareExactSearch() { query.value=''; quickFilter.value='all'; await nextTick(); searchInput.value?.focus(); }
function receiveInspection(event) { const detail=event.detail; if(!detail || typeof detail.reference !== 'string' || !detail.reference.includes('@sha256:')) return; inspectPlatform.value=detail.platform || 'linux/amd64'; inspectReference(detail.reference); }
function lookupShortcut(event) { if(activeTab.value !== 'images' || event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey || event.target.closest?.('input,textarea,select,[contenteditable="true"]')) return; event.preventDefault(); searchInput.value?.focus(); }
onMounted(()=>{window.addEventListener('rancher-control-panel:inspect-image',receiveInspection);window.addEventListener('keydown',lookupShortcut);});

onBeforeUnmount(() => {
  disposed=true; clearInterval(searchTimer);
  window.removeEventListener("rancher-control-panel:inspect-image",receiveInspection); window.removeEventListener("keydown",lookupShortcut);
  searchController?.abort();
  inspectController?.abort();
  window.clearTimeout(copyNoticeTimer);
});
</script>
