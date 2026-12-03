<template>
  <div class="flex items-start justify-between gap-3 border-b border-zinc-200 bg-white px-4 py-4 dark:border-white/10 dark:bg-zinc-900/80">
    <div class="min-w-0">
      <div class="text-[11px] font-bold uppercase tracking-wider text-emerald-700 dark:text-emerald-300">Image details</div>
      <h3 class="mt-1 break-all font-mono text-sm font-bold text-zinc-900 dark:text-zinc-100">{{ selectedReference || "Inspecting image" }}</h3>
    </div>
    <button type="button" class="iw-icon-button" :aria-label="detailFocus ? 'Return to split view' : 'Expand image details'" :title="detailFocus ? 'Return to split view' : 'Expand image details'" @click="detailFocus = !detailFocus"><Icon :name="detailFocus ? 'layers' : 'external'"/></button>
    <button
      type="button"
      class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-zinc-200 bg-white text-zinc-500 hover:bg-zinc-50 hover:text-zinc-800 dark:border-white/10 dark:bg-white/[0.05] dark:text-zinc-400 dark:hover:bg-white/[0.09] dark:hover:text-white"
      aria-label="Close image details"
      title="Close image details"
      @click="emit('close')"
    >
      <svg xmlns="http://www.w3.org/2000/svg" class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2.25" aria-hidden="true">
        <path stroke-linecap="round" stroke-linejoin="round" d="m6 6 12 12M18 6 6 18" />
      </svg>
    </button>
  </div>

  <nav v-if="inspection && !inspectLoading" class="il-inspector-nav" aria-label="Jump to image detail section"><button type="button" @click="jumpToDetail('overview')">Overview</button><button v-if="platforms.length" type="button" @click="jumpToDetail('platforms')">Platforms</button><button v-if="hasConfiguration" type="button" @click="jumpToDetail('config')">Configuration</button><button v-if="buildYamlVisible" type="button" @click="jumpToDetail('build')">build.yaml</button></nav>
  <div class="il-inspector-body">
    <div class="flex flex-col gap-2 sm:flex-row sm:items-end">
      <label class="grid min-w-0 flex-1 gap-1.5 text-xs font-bold text-zinc-600 dark:text-zinc-300">
        <span>Inspect platform</span>
        <input
          v-model="inspectPlatform"
          list="image-lookup-platforms"
          type="text"
          autocomplete="off"
          spellcheck="false"
          :disabled="inspectLoading"
          class="h-10 rounded-xl border border-zinc-200 bg-white px-3 text-sm font-semibold text-zinc-900 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-500/20 dark:border-white/10 dark:bg-zinc-900 dark:text-white"
        />
        <datalist id="image-lookup-platforms">
          <option v-for="option in inspectPlatformOptions" :key="option" :value="option"></option>
        </datalist>
      </label>
      <button
        type="button"
        :disabled="inspectLoading || !selectedReference"
        class="inline-flex h-10 items-center justify-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 text-xs font-bold text-emerald-800 hover:bg-emerald-100 disabled:opacity-55 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-200 dark:hover:bg-emerald-500/15"
        @click="emit('inspect', selectedReference)"
      >
        <span v-if="inspectLoading" class="spinner !h-3.5 !w-3.5 !border-[1.5px]"></span>
        Refresh details
      </button>
    </div>

    <div v-if="inspectLoading" class="py-12 text-center" role="status">
      <span class="spinner text-emerald-500"></span>
      <div class="mt-3 text-sm font-semibold text-zinc-600 dark:text-zinc-300">Reading manifest and image configuration…</div>
    </div>

    <div v-else-if="inspectError" role="alert" class="mt-4 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm leading-6 text-rose-800 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-200">
      <div class="font-bold">Inspection failed</div>
      <div class="mt-1 whitespace-pre-wrap break-words">{{ inspectError }}</div>
      <AppBuildStamp />
    </div>

    <div v-else-if="inspection" class="mt-4 grid gap-4">
      <section id="il-overview" tabindex="-1" class="rounded-xl border border-zinc-200 bg-white p-4 dark:border-white/10 dark:bg-zinc-900/70">
        <div class="flex items-center justify-between gap-3">
          <h4 class="text-sm font-bold text-zinc-900 dark:text-zinc-100">Overview</h4>
          <button type="button" class="text-xs font-bold text-emerald-700 hover:underline dark:text-emerald-300" @click="emit('copy', inspection.reference || selectedReference, 'Image reference copied')">Copy reference</button>
        </div>
        <div v-if="pinnedInspection" class="il-pinned"><div><Icon name="lock"/><span>Keep this exact image</span></div><code>{{ pinnedInspection }}</code><button type="button" class="iw-text-button" @click="emit('copy', pinnedInspection, 'Digest-pinned reference copied')"><Icon name="copy"/>Copy pinned reference</button></div>
        <dl class="mt-3 grid gap-3 sm:grid-cols-2">
          <div
            v-for="item in detailOverview"
            :key="item.label"
            class="min-w-0 rounded-lg px-3 py-2.5"
            :class="item.accent
              ? 'border border-emerald-200 bg-emerald-50 dark:border-emerald-500/25 dark:bg-emerald-500/10'
              : 'bg-zinc-50 dark:bg-white/[0.035]'"
          >
            <dt
              class="text-[10px] font-bold uppercase tracking-wide"
              :class="item.accent ? 'text-emerald-700 dark:text-emerald-300' : 'text-zinc-500 dark:text-zinc-500'"
            >{{ item.label }}</dt>
            <dd
              class="mt-1 break-all text-xs font-semibold"
              :class="[
                item.mono ? 'font-mono' : '',
                item.accent ? 'text-emerald-900 dark:text-emerald-100' : 'text-zinc-800 dark:text-zinc-200',
              ]"
              :title="item.title || item.value"
            >{{ item.value }}</dd>
          </div>
        </dl>
      </section>

      <section id="il-platforms" tabindex="-1" v-if="platforms.length" class="rounded-xl border border-zinc-200 bg-white p-4 dark:border-white/10 dark:bg-zinc-900/70">
        <h4 class="text-sm font-bold text-zinc-900 dark:text-zinc-100">Platforms <span class="ml-1 text-xs font-semibold text-zinc-400">{{ platforms.length }}</span></h4>
        <div class="mt-3 flex flex-wrap gap-2">
          <button
            v-for="(item, index) in platforms"
            :key="`${platformLabel(item)}-${index}`"
            type="button"
            :disabled="inspectLoading || !platformReference(item)"
            class="rounded-lg border border-sky-200 bg-sky-50 px-2.5 py-1.5 font-mono text-xs font-semibold text-sky-800 hover:bg-sky-100 disabled:cursor-default dark:border-sky-500/20 dark:bg-sky-500/10 dark:text-sky-200 dark:hover:bg-sky-500/15"
            :aria-pressed="inspectPlatform === platformReference(item) ? 'true' : 'false'"
            :title="`Inspect ${platformLabel(item)}`"
            @click="inspectPlatformImage(item)"
          >
            {{ platformLabel(item) }}
          </button>
        </div>
      </section>

      <section v-if="warnings.length" class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-amber-900 dark:border-amber-500/25 dark:bg-amber-500/10 dark:text-amber-200">
        <h4 class="text-sm font-bold">Warnings</h4>
        <ul class="mt-2 list-disc space-y-1 pl-5 text-xs leading-5">
          <li v-for="(warning, index) in warnings" :key="`${warning}-${index}`">{{ warning }}</li>
        </ul>
        <AppBuildStamp />
      </section>

      <section id="il-config" tabindex="-1" v-if="hasConfiguration" class="rounded-xl border border-zinc-200 bg-white p-4 dark:border-white/10 dark:bg-zinc-900/70">
        <h4 class="text-sm font-bold text-zinc-900 dark:text-zinc-100">Configuration</h4>
        <dl v-if="configurationSummary.length" class="mt-3 grid gap-2 sm:grid-cols-2">
          <div v-for="item in configurationSummary" :key="item.label" class="rounded-lg bg-zinc-50 px-3 py-2 dark:bg-white/[0.035]">
            <dt class="text-[10px] font-bold uppercase tracking-wide text-zinc-500">{{ item.label }}</dt>
            <dd class="mt-1 break-all font-mono text-xs text-zinc-800 dark:text-zinc-200">{{ item.value }}</dd>
          </div>
        </dl>

        <div v-if="configEntrypoint || configCommand" class="mt-3 grid gap-3">
          <div v-if="configEntrypoint">
            <div class="text-[10px] font-bold uppercase tracking-wide text-zinc-500">Entrypoint</div>
            <code class="mt-1 block break-all rounded-lg bg-zinc-950 px-3 py-2 text-xs leading-5 text-emerald-300">{{ configEntrypoint }}</code>
          </div>
          <div v-if="configCommand">
            <div class="text-[10px] font-bold uppercase tracking-wide text-zinc-500">Command</div>
            <code class="mt-1 block break-all rounded-lg bg-zinc-950 px-3 py-2 text-xs leading-5 text-sky-300">{{ configCommand }}</code>
          </div>
        </div>

        <details v-if="configLabels.length" class="mt-3 rounded-lg border border-zinc-200 bg-zinc-50 open:bg-white dark:border-white/10 dark:bg-white/[0.025] dark:open:bg-white/[0.04]">
          <summary class="cursor-pointer px-3 py-2.5 text-xs font-bold text-zinc-700 dark:text-zinc-300">Labels ({{ configLabels.length }})</summary>
          <dl class="border-t border-zinc-200 px-3 py-2 dark:border-white/10">
            <div v-for="item in configLabels" :key="item.key" class="grid gap-1 border-b border-zinc-200/60 py-2 last:border-0 dark:border-white/5">
              <dt class="break-all font-mono text-[11px] font-bold text-zinc-600 dark:text-zinc-400">{{ item.key }}</dt>
              <dd class="break-all text-xs leading-5 text-zinc-800 dark:text-zinc-200">{{ item.value }}</dd>
            </div>
          </dl>
        </details>

        <details v-if="configEnvironment.length" class="mt-3 rounded-lg border border-zinc-200 bg-zinc-50 open:bg-white dark:border-white/10 dark:bg-white/[0.025] dark:open:bg-white/[0.04]">
          <summary class="cursor-pointer px-3 py-2.5 text-xs font-bold text-zinc-700 dark:text-zinc-300">Environment ({{ configEnvironment.length }})</summary>
          <div class="border-t border-zinc-200 px-3 py-2 dark:border-white/10">
            <code v-for="(item, index) in configEnvironment" :key="`${item}-${index}`" class="block break-all py-1 text-[11px] leading-5 text-zinc-700 dark:text-zinc-300">{{ item }}</code>
          </div>
        </details>
      </section>

      <details v-if="configHistory.length" class="group overflow-hidden rounded-xl border border-zinc-200 bg-white dark:border-white/10 dark:bg-zinc-900/70">
        <summary class="flex cursor-pointer list-none items-center justify-between gap-3 px-4 py-3.5 marker:hidden hover:bg-zinc-50 dark:hover:bg-white/[0.025] [&::-webkit-details-marker]:hidden">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h4 class="text-sm font-bold text-zinc-900 dark:text-zinc-100">Build history</h4>
              <span class="rounded-full border border-zinc-200 bg-zinc-50 px-2 py-0.5 text-[10px] font-bold text-zinc-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300">{{ configHistoryTotal }} steps</span>
              <span v-if="configHistoryEmptyLayers" class="rounded-full border border-violet-200 bg-violet-50 px-2 py-0.5 text-[10px] font-bold text-violet-700 dark:border-violet-500/25 dark:bg-violet-500/10 dark:text-violet-300">{{ configHistoryEmptyLayers }} metadata-only</span>
            </div>
            <p class="mt-1 text-[11px] leading-5 text-zinc-500 dark:text-zinc-400">Commands recorded in the selected image configuration</p>
          </div>
          <svg xmlns="http://www.w3.org/2000/svg" class="h-4 w-4 shrink-0 text-zinc-400 transition-transform group-open:rotate-180" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <path stroke-linecap="round" stroke-linejoin="round" d="m6 9 6 6 6-6" />
          </svg>
        </summary>

        <div class="border-t border-zinc-200 dark:border-white/10">
          <div v-if="configHistoryTruncated" class="border-b border-amber-200 bg-amber-50 px-4 py-2.5 text-xs font-semibold leading-5 text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200">
            Showing the latest {{ configHistory.length }} of {{ configHistoryTotal }} recorded steps.
          </div>
          <ol class="max-h-[30rem] space-y-0 overflow-y-auto px-4 py-2" aria-label="Container image build history">
            <li
              v-for="item in configHistory"
              :key="`${item.step}-${item.created}-${item.createdBy}`"
              class="relative grid min-w-0 grid-cols-[2rem_minmax(0,1fr)] gap-3 border-b border-zinc-200/70 py-3 last:border-0 dark:border-white/[0.07]"
            >
              <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-zinc-100 text-[11px] font-bold text-zinc-600 dark:bg-white/[0.06] dark:text-zinc-300" :aria-label="`Build step ${item.step}`">{{ item.step }}</span>
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <time v-if="item.created" :datetime="item.created" class="text-[10px] font-bold uppercase tracking-wide text-zinc-500 dark:text-zinc-400">{{ formatDate(item.created) }}</time>
                  <span v-else class="text-[10px] font-bold uppercase tracking-wide text-zinc-400">Time unavailable</span>
                  <span v-if="item.emptyLayer" class="rounded-full border border-violet-200 bg-violet-50 px-2 py-0.5 text-[9px] font-bold uppercase tracking-wide text-violet-700 dark:border-violet-500/25 dark:bg-violet-500/10 dark:text-violet-300">Empty layer</span>
                </div>
                <code v-if="item.createdBy" class="mt-1.5 block whitespace-pre-wrap break-all rounded-lg bg-zinc-950 px-3 py-2 font-mono text-[11px] leading-5 text-emerald-300">{{ item.createdBy }}</code>
                <p v-else class="mt-1.5 text-xs italic leading-5 text-zinc-400">No build command recorded.</p>
                <p v-if="item.comment" class="mt-2 whitespace-pre-wrap break-words text-xs leading-5 text-zinc-600 dark:text-zinc-300">
                  <span class="font-bold text-zinc-700 dark:text-zinc-200">Comment:</span> {{ item.comment }}
                </p>
              </div>
            </li>
          </ol>
        </div>
      </details>

      <section v-if="layers.length" class="rounded-xl border border-zinc-200 bg-white p-4 dark:border-white/10 dark:bg-zinc-900/70">
        <div class="flex items-center justify-between gap-3">
          <h4 class="text-sm font-bold text-zinc-900 dark:text-zinc-100">Layers <span class="ml-1 text-xs font-semibold text-zinc-400">{{ layers.length }}</span></h4>
          <span class="text-xs font-bold text-zinc-500 dark:text-zinc-400">{{ layerTotalSize }}</span>
        </div>
        <div class="mt-3 grid gap-2">
          <div v-for="(layer, index) in layers" :key="layer.digest || index" class="grid min-w-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-2 rounded-lg bg-zinc-50 px-3 py-2 dark:bg-white/[0.035]">
            <span class="flex h-6 w-6 items-center justify-center rounded-md bg-zinc-200 text-[10px] font-bold text-zinc-600 dark:bg-white/[0.08] dark:text-zinc-300">{{ index + 1 }}</span>
            <code class="truncate text-[11px] text-zinc-600 dark:text-zinc-300" :title="layer.digest || layer.mediaType || ''">{{ shortDigest(layer.digest) || layer.mediaType || "layer" }}</code>
            <span class="text-[11px] font-bold text-zinc-500">{{ formatBytes(layer.size) }}</span>
          </div>
        </div>
      </section>

      <section id="il-build" tabindex="-1" v-if="buildYamlVisible" class="overflow-hidden rounded-xl border border-zinc-200 bg-white dark:border-white/10 dark:bg-zinc-900/70">
        <div class="flex flex-col gap-3 border-b border-zinc-200 px-4 py-3 dark:border-white/10 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <div class="flex flex-wrap items-center gap-2">
              <h4 class="text-sm font-bold text-zinc-900 dark:text-zinc-100">build.yaml</h4>
              <span class="rounded-full border px-2 py-0.5 text-[10px] font-bold" :class="buildYamlStatusClass">{{ buildYamlStatus }}</span>
              <span class="rounded-full border px-2 py-0.5 text-[10px] font-bold" :class="buildYamlOriginClass">{{ buildYamlOriginLabel }}</span>
            </div>
            <div v-if="usingSourceBuildYaml || buildYaml.path" class="mt-1 break-all font-mono text-[10px] text-zinc-500">{{ usingSourceBuildYaml ? sourceBuildPath : buildYaml.path }}</div>
          </div>
          <div v-if="buildYaml.found" class="inline-flex rounded-lg border border-zinc-200 bg-zinc-50 p-0.5 dark:border-white/10 dark:bg-white/[0.04]" role="group" aria-label="build.yaml view">
            <button type="button" class="rounded-md px-2.5 py-1 text-[11px] font-bold" :class="buildYamlMode === 'structured' ? 'bg-white text-zinc-900 shadow-sm dark:bg-white/[0.1] dark:text-white' : 'text-zinc-500 dark:text-zinc-400'" :aria-pressed="buildYamlMode === 'structured' ? 'true' : 'false'" @click="buildYamlMode = 'structured'">Structured</button>
            <button type="button" class="rounded-md px-2.5 py-1 text-[11px] font-bold" :class="buildYamlMode === 'raw' ? 'bg-white text-zinc-900 shadow-sm dark:bg-white/[0.1] dark:text-white' : 'text-zinc-500 dark:text-zinc-400'" :aria-pressed="buildYamlMode === 'raw' ? 'true' : 'false'" @click="buildYamlMode = 'raw'">Raw</button>
          </div>
        </div>

        <div v-if="usingSourceBuildYaml" class="border-b border-sky-200 bg-sky-50/70 px-4 py-3 text-xs leading-5 text-sky-900 dark:border-sky-500/20 dark:bg-sky-500/10 dark:text-sky-100">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="font-bold">{{ sourceBuildHeading }}</div>
            <a
              v-if="sourceBuildLink"
              :href="sourceBuildLink"
              target="_blank"
              rel="noopener noreferrer"
              class="font-bold text-sky-700 hover:underline dark:text-sky-300"
            >Open build.yaml ↗</a>
          </div>
          <p class="mt-1 text-sky-800 dark:text-sky-200">This is declared source provenance. It is not proof that the file is embedded in the container image.</p>
          <dl class="mt-3 grid gap-2 sm:grid-cols-2">
            <div class="min-w-0 rounded-lg border border-sky-200/80 bg-white/65 px-3 py-2 dark:border-sky-500/20 dark:bg-black/10">
              <dt class="text-[9px] font-bold uppercase tracking-wide text-sky-600 dark:text-sky-400">Repository</dt>
              <dd class="mt-1 break-all font-mono text-[11px]">{{ sourceBuildRepository }}</dd>
            </div>
            <div class="min-w-0 rounded-lg border border-sky-200/80 bg-white/65 px-3 py-2 dark:border-sky-500/20 dark:bg-black/10">
              <dt class="text-[9px] font-bold uppercase tracking-wide text-sky-600 dark:text-sky-400">Revision</dt>
              <dd class="mt-1 break-all font-mono text-[11px]" :title="sourceBuildRevision">{{ sourceBuildRevision }}</dd>
            </div>
            <div class="min-w-0 rounded-lg border border-sky-200/80 bg-white/65 px-3 py-2 dark:border-sky-500/20 dark:bg-black/10 sm:col-span-2">
              <dt class="text-[9px] font-bold uppercase tracking-wide text-sky-600 dark:text-sky-400">Path</dt>
              <dd class="mt-1 break-all font-mono text-[11px]">{{ sourceBuildPath }}</dd>
            </div>
          </dl>
        </div>
        <template v-else>
          <div v-if="buildYaml.skipped" class="bg-amber-50 px-4 py-3 text-xs leading-5 text-amber-800 dark:bg-amber-500/10 dark:text-amber-200">
            <div class="font-bold">Safe scan incomplete</div>
            <div class="mt-1">{{ buildYamlSkippedLabel }}</div>
          </div>
          <div v-else-if="buildYaml.error" class="bg-rose-50 px-4 py-3 text-xs leading-5 text-rose-800 dark:bg-rose-500/10 dark:text-rose-200">{{ buildYaml.error }}</div>
          <div v-else-if="!buildYaml.found" class="px-4 py-4 text-xs leading-5 text-zinc-500 dark:text-zinc-400">No build.yaml was found in the eligible layers that were safely scanned.</div>
        </template>

        <div
          v-if="showDeclaredSourceFetch"
          class="border-t border-sky-200 bg-gradient-to-br from-sky-50 to-white px-4 py-4 dark:border-sky-500/20 dark:from-sky-500/10 dark:to-transparent"
          :aria-busy="sourceBuildLoading ? 'true' : 'false'"
        >
          <div class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <h5 class="text-sm font-bold text-zinc-900 dark:text-zinc-100">Fetch from declared source</h5>
                <span class="rounded-full border border-sky-200 bg-sky-50 px-2 py-0.5 text-[9px] font-bold uppercase tracking-wide text-sky-700 dark:border-sky-500/25 dark:bg-sky-500/10 dark:text-sky-300">Exact revision</span>
              </div>
              <p id="declared-source-fetch-description" class="mt-1 max-w-2xl text-xs leading-5 text-zinc-600 dark:text-zinc-300">
                The image labels identify an exact GitHub repository and commit. Fetching uses the configured GitHub CLI login on this machine; no credential is entered or displayed here. Source retrieval does not prove that build.yaml is embedded in the image.
              </p>
              <dl class="mt-3 grid gap-x-4 gap-y-2 text-[11px] sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                <div class="min-w-0">
                  <dt class="font-bold uppercase tracking-wide text-zinc-400">Repository</dt>
                  <dd class="mt-0.5 break-all font-mono text-zinc-700 dark:text-zinc-200">{{ declaredSource.repositoryUrl }}</dd>
                </div>
                <div class="min-w-0">
                  <dt class="font-bold uppercase tracking-wide text-zinc-400">Revision</dt>
                  <dd class="mt-0.5 break-all font-mono text-zinc-700 dark:text-zinc-200" :title="declaredSource.revision">{{ declaredSource.revision }}</dd>
                </div>
              </dl>
            </div>
            <div class="flex shrink-0 flex-wrap gap-2">
              <button
                type="button"
                :disabled="sourceBuildLoading"
                aria-describedby="declared-source-fetch-description"
                class="inline-flex h-10 items-center justify-center gap-2 rounded-xl bg-sky-600 px-4 text-xs font-bold text-white shadow-sm shadow-sky-600/15 hover:bg-sky-700 disabled:cursor-wait disabled:opacity-60"
                @click="fetchSourceBuildYaml"
              >
                <span v-if="sourceBuildLoading" class="spinner !h-3.5 !w-3.5 !border-[1.5px]" aria-hidden="true"></span>
                {{ sourceBuildLoading ? "Fetching…" : "Fetch from declared source" }}
              </button>
              <button
                v-if="sourceBuildLoading"
                type="button"
                class="inline-flex h-10 items-center justify-center rounded-xl border border-zinc-200 bg-white px-3.5 text-xs font-bold text-zinc-700 hover:bg-zinc-50 dark:border-white/10 dark:bg-white/[0.05] dark:text-zinc-200 dark:hover:bg-white/[0.08]"
                @click="cancelSourceBuildFetch"
              >Cancel</button>
            </div>
          </div>
          <div v-if="sourceBuildLoading" class="mt-3 text-xs font-semibold text-sky-700 dark:text-sky-300" role="status">Fetching build.yaml from the immutable declared revision…</div>
          <div v-else-if="sourceBuildCancelled" class="mt-3 text-xs font-semibold text-zinc-500 dark:text-zinc-400" role="status">Source fetch cancelled. Nothing was changed.</div>
          <div v-else-if="sourceBuildError" class="mt-3 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs leading-5 text-rose-800 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-200" role="alert">
            <div class="font-bold">Declared source fetch failed</div>
            <div class="mt-0.5 whitespace-pre-wrap break-words">{{ sourceBuildError }}</div>
            <AppBuildStamp />
          </div>
        </div>

        <template v-if="buildYaml.found">
          <div v-if="buildYamlMode === 'structured'" class="max-h-[34rem] overflow-auto p-3">
            <dl v-if="structuredBuildEntries.length" class="grid gap-1.5">
              <div v-for="entry in structuredBuildEntries" :key="entry.path" class="grid min-w-0 gap-1 rounded-lg border border-zinc-200/70 bg-zinc-50 px-3 py-2 dark:border-white/10 dark:bg-white/[0.025]">
                <dt class="break-all font-mono text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ entry.path }}</dt>
                <dd class="whitespace-pre-wrap break-all font-mono text-[11px] leading-5" :class="structuredValueClass(entry.value)">{{ formatStructuredValue(entry.value) }}</dd>
              </div>
            </dl>
            <div v-else class="px-2 py-5 text-center text-xs text-zinc-500">Structured build data is empty.</div>
            <div v-if="structuredBuildTruncated" class="mt-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs font-semibold text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200">Showing the first 250 structured values. Use Raw for the complete file.</div>
          </div>
          <div v-else class="relative">
            <button type="button" class="absolute right-3 top-3 rounded-lg border border-white/10 bg-white/10 px-2.5 py-1 text-[11px] font-bold text-zinc-200 hover:bg-white/15" @click="emit('copy', rawBuildYaml, 'Raw build.yaml copied')">Copy raw</button>
            <pre class="max-h-[34rem] overflow-auto whitespace-pre-wrap break-words bg-zinc-950 p-4 pr-20 font-mono text-[11px] leading-5 text-zinc-200">{{ rawBuildYaml || "No raw build.yaml content returned." }}</pre>
          </div>
        </template>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from "vue";
import AppBuildStamp from "./AppBuildStamp.vue";
import Icon from "./HelmLabIcon.vue";
import { apiFetch } from "./store.js";
import { digestReference, rancherBuildSource, readImageJSON } from "./image-workspace.mjs";
import {
  optionalBoolean,
  deriveTagMetadata,
  roleLabel,
  headKindLabel,
  pairStatusLabel,
  normalizeVersionLabel,
  shortCommit,
  formatDate,
  formatBytes,
} from "./image-tag-metadata.mjs";

const props = defineProps({
  selectedReference: { type: String, required: true },
  inspection: { type: Object, default: null },
  inspectLoading: Boolean,
  inspectError: { type: String, default: "" },
});
const emit = defineEmits(["inspect", "close", "copy"]);
const inspectPlatform = defineModel("platform", { type: String, required: true });
const detailFocus = defineModel("focused", { type: Boolean, required: true });
let sourceBuildController = null;
const buildYamlMode = ref("structured");
const sourceBuildYaml = ref(null);
const sourceBuildLoading = ref(false);
const sourceBuildError = ref("");
const sourceBuildCancelled = ref(false);

const pinnedInspection = computed(() => digestReference(props.inspection?.reference || props.selectedReference, props.inspection?.digest));
const platforms = computed(() => Array.isArray(props.inspection?.platforms) ? props.inspection.platforms : []);
const platformReference = value => {
  if (!value || typeof value !== "object") return "";
  const os = String(value.os || value.OS || "").trim();
  const architecture = String(value.architecture || value.arch || "").trim();
  const variant = String(value.variant || "").trim();
  if (!os || !architecture) return "";
  return [os, architecture, variant].filter(Boolean).join("/");
};
const inspectPlatformOptions = computed(() => [...new Set([
  "linux/amd64",
  "linux/arm64",
  "linux/s390x",
  "linux/ppc64le",
  ...platforms.value.map(platformReference).filter(Boolean),
])]);
const warnings = computed(() => {
  const values = Array.isArray(props.inspection?.warnings) ? props.inspection.warnings.filter(Boolean) : [];
  const primeIssues = Array.isArray(props.inspection?.primeHead?.issues)
    ? props.inspection.primeHead.issues.filter(Boolean).map(issue => `Prime provenance: ${issue}`)
    : [];
  return [...values, ...primeIssues];
});
const imageConfig = computed(() => props.inspection?.config && typeof props.inspection.config === "object" ? props.inspection.config : {});
const layers = computed(() => Array.isArray(props.inspection?.layers) ? props.inspection.layers : []);
const embeddedBuildYaml = computed(() => props.inspection?.buildYaml && typeof props.inspection.buildYaml === "object" ? props.inspection.buildYaml : {});
const buildYaml = computed(() => sourceBuildYaml.value?.found ? sourceBuildYaml.value : embeddedBuildYaml.value);

const canonicalGitHubRepository = value => {
  value = String(value || "");
  if (!value) return "";
  const match = value.match(/^https:\/\/github\.com\/([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)$/);
  if (!match) return "";
  const validComponent = component => (
    component.length > 0
    && component.length <= 100
    && component !== "."
    && component !== ".."
  );
  const owner = match[1];
  let repository = match[2];
  if (repository.endsWith(".git")) {
    repository = repository.slice(0, -4);
    if (!repository || repository.endsWith(".git")) return "";
  } else if (repository.length >= 4 && repository.slice(-4).toLowerCase() === ".git") {
    return "";
  }
  return validComponent(owner) && validComponent(repository)
    ? `https://github.com/${owner}/${repository}`
    : "";
};

const findConfigLabel = keys => {
  const labels = imageConfig.value.labels;
  if (!labels || typeof labels !== "object" || Array.isArray(labels)) return null;
  for (const key of keys) {
    const value = String(labels[key] || "");
    if (value) return { key, value };
  }
  return null;
};

const declaredSource = computed(() => {
  const source = findConfigLabel(["org.opencontainers.image.source"]);
  const revision = findConfigLabel(["org.opencontainers.image.revision"]);
  const repositoryUrl = canonicalGitHubRepository(source?.value);
  const exactRevision = String(revision?.value || "");
  if (!repositoryUrl || !/^[0-9a-f]{40}$/i.test(exactRevision)) return null;
  return {
    repositoryUrl,
    revision: exactRevision,
    path: "build.yaml",
    sourceLabel: source.key,
    revisionLabel: revision.key,
  };
});

const sourceBuildProvenance = computed(() => {
  const value = sourceBuildYaml.value?.provenance;
  return value && typeof value === "object" && !Array.isArray(value) ? value : {};
});
const sourceBuildRepository = computed(() => (
  canonicalGitHubRepository(sourceBuildProvenance.value.repositoryUrl) || declaredSource.value?.repositoryUrl || ""
));
const sourceBuildRevision = computed(() => {
  const revision = String(sourceBuildProvenance.value.revision || declaredSource.value?.revision || "").trim();
  return /^[0-9a-f]{40}$/i.test(revision) ? revision : "";
});
const sourceBuildPath = computed(() => {
  const path = String(sourceBuildProvenance.value.path || declaredSource.value?.path || "build.yaml")
    .trim()
    .replace(/^\/+/, "");
  if (!path || path.split("/").some(part => !part || part === "." || part === "..")) return "build.yaml";
  return path;
});
const sourceBuildLink = computed(() => {
  if (!sourceBuildRepository.value || !sourceBuildRevision.value || !sourceBuildPath.value) return "";
  const encodedPath = sourceBuildPath.value.split("/").map(part => encodeURIComponent(part)).join("/");
  return `${sourceBuildRepository.value}/blob/${encodeURIComponent(sourceBuildRevision.value)}/${encodedPath}`;
});
const sourceFetchAvailable = computed(() => Boolean(
  props.inspection
  && !embeddedBuildYaml.value.found
  && declaredSource.value
  && String(props.inspection.digest || "").trim()
));
const showDeclaredSourceFetch = computed(() => sourceFetchAvailable.value && !sourceBuildYaml.value?.found);
const usingSourceBuildYaml = computed(() => Boolean(sourceBuildYaml.value?.found));
const usingDeclaredOSSSource = computed(() => (
  usingSourceBuildYaml.value && sourceBuildYaml.value?.origin === "declared-oss-source"
));
const sourceBuildHeading = computed(() => usingDeclaredOSSSource.value
  ? "Fetched from the image-declared OSS revision"
  : "Fetched from the exact image-declared source revision"
);

const configHistoryTotal = computed(() => Array.isArray(imageConfig.value.history) ? imageConfig.value.history.length : 0);
const configHistory = computed(() => {
  const history = Array.isArray(imageConfig.value.history) ? imageConfig.value.history : [];
  const offset = Math.max(history.length - 200, 0);
  return history.slice(offset).map((item, index) => ({
    step: offset + index + 1,
    created: item?.created == null ? "" : String(item.created),
    createdBy: item?.createdBy == null ? "" : String(item.createdBy),
    comment: item?.comment == null ? "" : String(item.comment),
    emptyLayer: Boolean(item?.emptyLayer),
  }));
});
const configHistoryEmptyLayers = computed(() => (
  Array.isArray(imageConfig.value.history)
    ? imageConfig.value.history.reduce((total, item) => total + (item?.emptyLayer ? 1 : 0), 0)
    : 0
));
const configHistoryTruncated = computed(() => configHistoryTotal.value > configHistory.value.length);

const inspectionPrimeHead = computed(() => {
  const raw = props.inspection?.primeHead;
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return null;
  return deriveTagMetadata({
    ...raw,
    isPrimeHead: optionalBoolean(raw.isPrimeHead) ?? true,
    name: raw.tag || props.inspection?.tag || "",
  }, {
    registry: props.inspection?.registry,
    repository: props.inspection?.repository,
    imageRole: raw.imageRole,
  });
});

const detailOverview = computed(() => {
  if (!props.inspection) return [];
  const values = [
    { label: "Registry", value: props.inspection.registry },
    { label: "Repository", value: props.inspection.repository, mono: true },
    { label: "Build source", value: rancherBuildSource(props.inspection.primeHead?.source), title: props.inspection.primeHead?.source },
    { label: "Tag", value: props.inspection.tag, mono: true },
    { label: "Selected platform", value: platformLabel(props.inspection.platform) || inspectPlatform.value, mono: true },
    {
      label: "Webhook version",
      value: webhookVersion.value?.value,
      title: webhookVersion.value
        ? `${webhookVersion.value.sourceKey} (${webhookVersion.value.sourceType}) · raw value: ${webhookVersion.value.rawValue}`
        : "",
      mono: true,
      accent: true,
    },
    { label: "Reference digest", value: shortDigest(props.inspection.digest), title: props.inspection.digest, mono: true },
    { label: "Reference media type", value: props.inspection.mediaType, mono: true },
    { label: "Created", value: formatDate(props.inspection.createdAt) },
    { label: "Uploaded", value: formatDate(props.inspection.uploadedAt) },
    { label: "Selected image size", value: formatBytes(props.inspection.size) },
  ];
  const primeHead = inspectionPrimeHead.value;
  if (primeHead?.isPrimeHead) {
    values.push(
      { label: "Prime head form", value: headKindLabel(primeHead.headKind), accent: true },
      { label: "Prime patch", value: normalizeVersionLabel(primeHead.version), mono: true, accent: true },
      { label: "Moving selector", value: primeHead.selector, mono: true },
      { label: "Tag commit", value: shortCommit(primeHead.commit), title: primeHead.commit, mono: true },
      { label: "Image role", value: roleLabel(primeHead.imageRole) },
      { label: "Pair evidence", value: pairStatusLabel(primeHead), title: primeHead.pairError },
      { label: "Companion image", value: primeHead.companionReference, mono: true },
      { label: "Pair completed", value: formatDate(primeHead.pairCompletedAt) },
      { label: "Resolved rank", value: primeHead.resolvedRank ? `#${primeHead.resolvedRank}` : "" },
      { label: "Canonical image", value: primeHead.canonicalReference, mono: true },
      { label: "Prime source", value: primeHead.sourceRepository, mono: true },
      { label: "Source revision", value: shortCommit(primeHead.revision), title: primeHead.revision, mono: true },
      { label: "OSS revision", value: shortCommit(primeHead.ossRevision), title: primeHead.ossRevision, mono: true },
      { label: "Canonical tag matches", value: primeHead.canonicalMatchesRequest == null ? "" : primeHead.canonicalMatchesRequest ? "Yes" : "No" },
      {
        label: "Tag commit matches OSS",
        value: primeHead.imageRole !== "server" || primeHead.commitMatchesOss == null
          ? ""
          : primeHead.commitMatchesOss ? "Yes" : "No",
      },
      {
        label: "Prime provenance",
        value: primeHead.provenanceValid === true && (primeHead.imageRole !== "server" || primeHead.primeSourceValid !== false)
          ? "Validated"
          : primeHead.provenanceValid === false || (primeHead.imageRole === "server" && primeHead.primeSourceValid === false)
            ? "Needs attention"
            : "Unverified",
      },
    );
  }
  return values.filter(item => item.value && item.value !== "—");
});

const configurationSummary = computed(() => [
  { label: "OS", value: imageConfig.value.os },
  { label: "Architecture", value: imageConfig.value.architecture },
  { label: "Variant", value: imageConfig.value.variant },
  { label: "Created", value: formatDate(imageConfig.value.createdAt) },
  { label: "Config digest", value: shortDigest(imageConfig.value.digest) },
  { label: "Config size", value: formatBytes(imageConfig.value.size) },
].filter(item => item.value && item.value !== "—"));

const objectEntries = value => {
  if (!value || typeof value !== "object" || Array.isArray(value)) return [];
  return Object.entries(value)
    .map(([key, item]) => ({ key, value: item == null ? "" : typeof item === "string" ? item : JSON.stringify(item) }))
    .sort((left, right) => left.key.localeCompare(right.key));
};

const configLabels = computed(() => objectEntries(imageConfig.value.labels));
const configEnvironment = computed(() => {
  const value = imageConfig.value.env;
  if (Array.isArray(value)) return value.map(item => String(item));
  return value == null || value === "" ? [] : [String(value)];
});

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

const webhookVersion = computed(() => {
  const environment = configEnvironment.value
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

  const label = configLabels.value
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
});

const commandLabel = value => Array.isArray(value) ? value.map(item => String(item)).join(" ") : value == null ? "" : String(value);
const configEntrypoint = computed(() => commandLabel(imageConfig.value.entrypoint));
const configCommand = computed(() => commandLabel(imageConfig.value.cmd));
const hasConfiguration = computed(() => Boolean(
  configurationSummary.value.length || configLabels.value.length || configEnvironment.value.length || configEntrypoint.value || configCommand.value
));

const layerTotalSize = computed(() => formatBytes(layers.value.reduce((total, layer) => {
  const size = Number(layer?.size);
  return total + (Number.isFinite(size) ? size : 0);
}, 0)));

const buildYamlVisible = computed(() => Boolean(
  props.inspection && (
    Object.prototype.hasOwnProperty.call(props.inspection, "buildYaml")
    || declaredSource.value
    || sourceBuildYaml.value
  )
));
const buildYamlStatus = computed(() => {
  if (buildYaml.value.found) return "Found";
  if (buildYaml.value.skipped) return "Skipped";
  return buildYaml.value.error ? "Error" : "Not found";
});
const buildYamlStatusClass = computed(() => {
  if (buildYaml.value.found) return "border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-300";
  if (buildYaml.value.skipped) return "border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-500/25 dark:bg-amber-500/10 dark:text-amber-300";
  if (buildYaml.value.error) return "border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-300";
  return "border-zinc-200 bg-zinc-50 text-zinc-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-300";
});
const buildYamlOriginLabel = computed(() => {
  if (usingDeclaredOSSSource.value) return "Declared OSS source";
  if (usingSourceBuildYaml.value) return "Declared source";
  return embeddedBuildYaml.value.found ? "Embedded image" : "Embedded scan";
});
const buildYamlOriginClass = computed(() => usingSourceBuildYaml.value
  ? "border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-500/25 dark:bg-sky-500/10 dark:text-sky-300"
  : "border-violet-200 bg-violet-50 text-violet-700 dark:border-violet-500/25 dark:bg-violet-500/10 dark:text-violet-300"
);
const buildYamlSkippedLabel = computed(() => {
  const reason = typeof buildYaml.value.reason === "string" && buildYaml.value.reason.trim()
    ? buildYaml.value.reason.trim()
    : typeof buildYaml.value.skipped === "string" && buildYaml.value.skipped.trim()
      ? buildYaml.value.skipped.trim()
      : typeof buildYaml.value.error === "string" && buildYaml.value.error.trim()
        ? buildYaml.value.error.trim()
        : "The bounded scan stopped before every eligible layer could be checked.";
  return `No build.yaml was found in the eligible layers scanned safely. ${reason} The file may still exist elsewhere in the image.`;
});
const rawBuildYaml = computed(() => {
  if (typeof buildYaml.value.raw === "string") return buildYaml.value.raw;
  if (buildYaml.value.data == null) return "";
  try {
    return JSON.stringify(buildYaml.value.data, null, 2);
  } catch (_) {
    return String(buildYaml.value.data);
  }
});

const flattenStructuredData = (value, path = "root", entries = []) => {
  if (entries.length >= 251) return entries;
  if (Array.isArray(value)) {
    if (!value.length) entries.push({ path, value: [] });
    value.forEach((item, index) => flattenStructuredData(item, `${path}[${index}]`, entries));
    return entries;
  }
  if (value && typeof value === "object") {
    const items = Object.entries(value).sort(([left], [right]) => left.localeCompare(right));
    if (!items.length) entries.push({ path, value: {} });
    items.forEach(([key, item]) => flattenStructuredData(item, path === "root" ? key : `${path}.${key}`, entries));
    return entries;
  }
  entries.push({ path, value });
  return entries;
};

const allStructuredBuildEntries = computed(() => (
  buildYaml.value.data == null ? [] : flattenStructuredData(buildYaml.value.data)
));
const structuredBuildEntries = computed(() => allStructuredBuildEntries.value.slice(0, 250));
const structuredBuildTruncated = computed(() => allStructuredBuildEntries.value.length > 250);

const inspectPlatformImage = item => {
  const platform = platformReference(item);
  if (!platform || !props.selectedReference) return;
  inspectPlatform.value = platform;
  emit('inspect', props.selectedReference);
};

const cancelSourceBuildFetch = () => {
  if (!sourceBuildController) return;
  sourceBuildController.abort();
  sourceBuildController = null;
  sourceBuildLoading.value = false;
  sourceBuildError.value = "";
  sourceBuildCancelled.value = true;
};

const resetSourceBuildState = () => {
  sourceBuildController?.abort();
  sourceBuildController = null;
  sourceBuildYaml.value = null;
  sourceBuildLoading.value = false;
  sourceBuildError.value = "";
  sourceBuildCancelled.value = false;
};

const fetchSourceBuildYaml = async () => {
  if (!sourceFetchAvailable.value || sourceBuildLoading.value) return;

  sourceBuildController?.abort();
  const controller = new AbortController();
  sourceBuildController = controller;
  sourceBuildLoading.value = true;
  sourceBuildError.value = "";
  sourceBuildCancelled.value = false;

  const selectedPlatform = platformReference(props.inspection?.platform)
    || platformLabel(props.inspection?.platform)
    || inspectPlatform.value;

  try {
    const payload = await readImageJSON(signal => apiFetch("/api/images/build-yaml/source", {
      method: "POST",
      signal,
      body: JSON.stringify({
        reference: props.inspection?.reference || props.selectedReference,
        platform: selectedPlatform,
        expectedDigest: props.inspection?.digest,
      }),
    }), controller, "Source build metadata", 55000);
    if (sourceBuildController !== controller || controller.signal.aborted) return;
    const result = payload?.buildYaml && typeof payload.buildYaml === "object" ? payload.buildYaml : payload;
    if (!result || typeof result !== "object" || Array.isArray(result)) throw new Error("The source metadata returned an invalid response. Try again.");
    sourceBuildYaml.value = {
      ...result,
      origin: result?.origin || "declared-source",
      provenance: result?.provenance && typeof result.provenance === "object" ? result.provenance : {},
      found: result?.found !== false,
      skipped: false,
      error: "",
    };
    buildYamlMode.value = "structured";
  } catch (error) {
    if (sourceBuildController === controller && error?.name !== "AbortError") {
      sourceBuildError.value = error instanceof Error ? error.message : "Could not fetch build.yaml from the declared source.";
    }
  } finally {
    if (sourceBuildController === controller) {
      sourceBuildController = null;
      sourceBuildLoading.value = false;
    }
  }
};

const platformLabel = value => {
  if (!value) return "";
  if (typeof value === "string") return value;
  if (typeof value !== "object") return String(value);
  const os = value.os || value.OS || "";
  const architecture = value.architecture || value.arch || "";
  const variant = value.variant || "";
  const label = [os, architecture].filter(Boolean).join("/");
  return variant ? `${label || "platform"}/${variant}` : label || value.digest || "platform";
};

const shortDigest = value => {
  value = String(value || "");
  if (!value) return "—";
  const [algorithm, digest = ""] = value.includes(":") ? value.split(":", 2) : ["", value];
  const shortened = digest.length > 14 ? `${digest.slice(0, 14)}…` : digest;
  return algorithm ? `${algorithm}:${shortened}` : shortened;
};

const formatStructuredValue = value => {
  if (value === null) return "null";
  if (value === undefined) return "undefined";
  if (typeof value === "string") return value;
  try {
    return JSON.stringify(value);
  } catch (_) {
    return String(value);
  }
};

const structuredValueClass = value => {
  if (value === null || value === undefined) return "text-zinc-400";
  if (typeof value === "boolean") return "text-violet-700 dark:text-violet-300";
  if (typeof value === "number") return "text-sky-700 dark:text-sky-300";
  return "text-zinc-800 dark:text-zinc-200";
};

function jumpToDetail(section) {
  const element = document.getElementById('il-' + section);
  element?.scrollIntoView({ block: 'nearest' });
  element?.focus({ preventScroll: true });
}

watch(() => props.inspection, inspection => {
  resetSourceBuildState();
  buildYamlMode.value = inspection?.buildYaml?.error && inspection.buildYaml.raw ? "raw" : "structured";
}, { immediate: true });

onBeforeUnmount(() => sourceBuildController?.abort());
</script>
