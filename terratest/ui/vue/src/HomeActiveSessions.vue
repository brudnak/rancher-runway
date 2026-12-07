<script setup>
import {computed, ref} from 'vue';
import Icon from './HelmLabIcon.vue';

const props = defineProps({packages: {type: Array, required: true}});
const emit = defineEmits(['resume']);
const expanded = ref(false);
const previewSize = 3;
const purposes = {reproduction: 'Reproduction', validation: 'Validation', exploration: 'Exploration'};
const timeFormat = new Intl.DateTimeFormat(undefined, {
  month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit',
});

const active = computed(() => {
  const rows = [];
  for (const pkg of props.packages) {
    for (const session of pkg.sessions || []) {
      if (session.status !== 'active' || !session.id || !pkg.id) continue;
      const started = Date.parse(session.startedAt);
      rows.push({
        packageId: pkg.id, packageTitle: pkg.title, sessionId: session.id, name: session.name,
        purpose: purposes[session.purpose] || 'QA session',
        started: Number.isFinite(started) ? started : -Infinity,
        startedLabel: Number.isFinite(started) ? timeFormat.format(started) : '',
      });
    }
  }
  return rows.sort((a, b) => b.started - a.started ||
    a.packageId.localeCompare(b.packageId) || a.sessionId.localeCompare(b.sessionId));
});
const visible = computed(() => expanded.value ? active.value : active.value.slice(0, previewSize));
</script>

<template>
  <section v-if="active.length" aria-labelledby="home-active-sessions-title" class="home-sessions">
    <h3 id="home-active-sessions-title">Active QA sessions</h3>
    <ul id="home-active-sessions-list">
      <li v-for="row in visible" :key="row.packageId + '/' + row.sessionId">
        <button type="button" class="session-link"
          :aria-label="`Resume ${row.purpose}: ${row.name} in ${row.packageTitle}`"
          @click="emit('resume', row.packageId, row.sessionId)">
          <span class="session-info">
            <strong>{{ row.name }}</strong>
            <span>{{ row.packageTitle }} · {{ row.purpose }}<template v-if="row.startedLabel"> · Started {{ row.startedLabel }}</template></span>
          </span>
          <span class="session-action">Resume <Icon name="arrow"/></span>
        </button>
      </li>
    </ul>
    <button v-if="active.length > previewSize" type="button" class="session-toggle"
      :aria-expanded="expanded" aria-controls="home-active-sessions-list" @click="expanded = !expanded">
      {{ expanded ? 'Show fewer sessions' : `Show all ${active.length} active sessions` }}
    </button>
  </section>
</template>

<style scoped>
.home-sessions { margin-bottom: 24px; }
.home-sessions h3 { font-size: 14px; font-weight: 650; margin-bottom: 6px; }
.home-sessions ul { list-style: none; padding: 0; margin: 0; }
.home-sessions li { border-bottom: 1px solid var(--runway-border); }
.session-link { display: flex; align-items: center; gap: 12px; width: 100%; padding: 12px 0; text-align: left; }
.session-info { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.session-info strong { display: block; font-size: 13px; font-weight: 550; }
.session-info > span { display: block; color: var(--runway-muted); font-size: 11px; margin-top: 2px; }
.session-action, .session-toggle { color: var(--runway-accent); font-size: 12px; font-weight: 550; }
.session-action { display: inline-flex; align-items: center; gap: 6px; }
.session-action svg { width: 15px; height: 15px; }
.session-toggle { padding: 8px 0; }
.home-sessions button:focus-visible { outline: 2px solid var(--runway-accent); outline-offset: 3px; }
</style>
