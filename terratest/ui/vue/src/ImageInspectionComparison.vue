<script setup>
import { computed } from "vue";
import { compareImageObservations } from "./image-inspection-evidence.mjs";

const props = defineProps({ current: { type: Object, required: true } });
const baseline = defineModel({ type: Object, default: null });
const comparing = computed(() => baseline.value && baseline.value !== props.current);
const comparison = computed(() => comparing.value && compareImageObservations(baseline.value, props.current));
const observations = computed(() => [
  { label: "Pinned", value: baseline.value },
  { label: "Current", value: props.current },
]);
function timeLabel(value) {
  return new Date(value).toLocaleString();
}
</script>

<template>
  <section aria-label="Compare inspections" class="rounded-xl border border-zinc-200 bg-white p-4 dark:border-white/10 dark:bg-zinc-900/70">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-sm font-bold">Compare inspections</h4>
      <button v-if="!baseline" type="button" class="iw-text-button" @click="baseline = current">Pin this inspection</button>
      <template v-else>
        <button v-if="comparing" type="button" class="iw-text-button" @click="baseline = current">Pin current instead</button>
        <button type="button" class="iw-text-button" @click="baseline = null">Clear pin</button>
      </template>
    </div>
    <p v-if="!comparing" class="mt-1 text-xs text-zinc-600 dark:text-zinc-400" role="status">
      {{ baseline ? "Inspection pinned. Refresh details or inspect another image to compare." : "Keep this observation to compare it with the next inspection." }}
    </p>
    <template v-else>
      <dl class="mt-3 grid gap-2 text-xs">
        <div v-for="item in observations" :key="item.label">
          <dt class="font-bold">{{ item.label }} · <time :datetime="item.value.observedAt">{{ timeLabel(item.value.observedAt) }}</time></dt>
          <dd class="break-all font-mono">{{ item.value.reference }}</dd>
          <dd>Requested {{ item.value.requestedPlatform || "unknown" }} · Observed {{ item.value.platform || "unknown" }}</dd>
        </div>
      </dl>
      <p v-if="comparison.platformWarning" class="mt-3 text-xs text-amber-800 dark:text-amber-300" role="status">
        {{ comparison.platformWarning }} Only reference digests can be compared.
      </p>
      <table class="mt-3 w-full table-fixed text-left text-xs">
        <caption class="sr-only">Pinned and current image evidence</caption>
        <thead><tr><th scope="col">Evidence</th><th scope="col">Pinned</th><th scope="col">Current</th></tr></thead>
        <tbody>
          <tr v-for="row in comparison.rows" :key="row.key" class="border-t border-zinc-200 align-top dark:border-white/10">
            <th scope="row" class="py-2 pr-2 font-semibold">
              {{ row.label }}
              <span class="block text-[11px]" :class="row.status === 'Changed' ? 'text-amber-800 dark:text-amber-300' : 'font-normal text-zinc-500'">{{ row.status }}</span>
            </th>
            <td class="break-all py-2 pr-2 font-mono">{{ row.before || "Unavailable" }}</td>
            <td class="break-all py-2 font-mono">{{ row.after || "Unavailable" }}</td>
          </tr>
        </tbody>
      </table>
    </template>
  </section>
</template>
