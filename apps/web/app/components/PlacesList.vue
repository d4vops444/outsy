<script setup lang="ts">
import type { Place, SearchStatus } from '../composables/usePlacesSearch'

const props = defineProps<{ status: SearchStatus; places: Place[]; errorKey: string | null; selectedId: number | null }>()
const emit = defineEmits<{ retry: []; select: [place: Place] }>()

const { t, locale } = useI18n()
const km = SEARCH_RADIUS_M / 1000
const title = useTemplateRef<HTMLElement>('title')

// The Try again button disappears when the search restarts: move focus to the title first, or it falls to <body> (WCAG 2.4.3).
function retry() {
  title.value?.focus()
  emit('retry')
}

// A place picked on the map: bring its row into view (nearest = no jump if it is already visible).
watch(
  () => props.selectedId,
  (id) => id !== null && document.getElementById(`place-${id}`)?.scrollIntoView({ block: 'nearest' }),
)
</script>

<template>
  <!-- id="places-title" is also the aria-labelledby of the panel in pages/index.vue: change both together. -->
  <h2 id="places-title" ref="title" tabindex="-1" class="mt-6 font-display text-lg font-semibold">{{ t('places.title') }}</h2>

  <!-- One live region for loading, count and empty; errors use role="alert". Names are text, never HTML. -->
  <p role="status" class="mt-2 text-ink-muted">
    <template v-if="status === 'idle' || status === 'loading'">{{ t('places.loading') }}</template>
    <template v-else-if="status === 'success' && places.length === 0">{{ t('places.empty') }}</template>
    <template v-else-if="status === 'success'">{{ t('places.count', { n: places.length, km }, places.length) }}</template>
  </p>

  <div v-if="status === 'error' && errorKey" role="alert" class="mt-2">
    <p>{{ t(errorKey) }}</p>
    <button
      type="button"
      class="mt-3 min-h-11 border-2 border-ink px-4 text-sm font-bold hover:bg-ink hover:text-surface"
      @click="retry"
    >
      {{ t('places.retry') }}
    </button>
  </div>

  <ol v-if="places.length > 0" aria-labelledby="places-title" class="mt-3 divide-y divide-line border-y border-line">
    <li v-for="place in places" :key="place.id">
      <!-- Selecting a place centres the map on it. The selection is shown with a bar, a heavier weight and aria-current,
           never by colour alone. -->
      <button
        :id="`place-${place.id}`"
        type="button"
        :aria-current="place.id === selectedId ? 'true' : undefined"
        class="group flex min-h-11 w-full items-baseline justify-between gap-4 border-l-4 border-transparent py-3 pl-3 pr-1 text-left hover:bg-surface-muted aria-[current=true]:border-ink aria-[current=true]:bg-amber aria-[current=true]:font-bold aria-[current=true]:text-charcoal"
        @click="emit('select', place)"
      >
        <span class="min-w-0 break-words">{{ place.name }}</span>
        <span class="shrink-0 text-sm tabular-nums text-ink-muted group-aria-[current=true]:text-charcoal">{{ formatDistance(place.distance_m, locale) }}</span>
      </button>
    </li>
  </ol>
</template>
