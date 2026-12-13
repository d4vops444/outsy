<script setup lang="ts">
import type { Place, SearchStatus } from '../composables/usePlacesSearch'
import { CATEGORY_LOOK, GLYPH_COLOR, categoryOf } from '../map/categories'

// `visible`: the panel is open (a collapsed panel is display: none, where nothing can scroll).
const props = defineProps<{ status: SearchStatus; places: Place[]; errorKey: string | null; selectedId: number | null; visible: boolean }>()
const emit = defineEmits<{ retry: []; select: [place: Place] }>()

const { t, locale } = useI18n()
const km = SEARCH_RADIUS_M / 1000
const title = useTemplateRef<HTMLElement>('title')

// The Try again button disappears when the search restarts: move focus to the title first, or it falls to <body> (WCAG 2.4.3).
function retry() {
  title.value?.focus()
  emit('retry')
}

// A place picked on the map: bring its card into view (nearest = no jump if it is already visible). Also when the panel opens
// again with a place selected meanwhile.
watch([() => props.selectedId, () => props.visible], async ([id, visible]) => {
  if (id === null || !visible) return
  await nextTick()
  document.getElementById(`place-${id}`)?.scrollIntoView({ block: 'nearest' })
})
</script>

<template>
  <!-- id="places-title" is also the aria-labelledby of the panel in pages/index.vue: change both together. -->
  <h2 id="places-title" ref="title" tabindex="-1" class="mt-6 font-display text-lg font-semibold">{{ t('places.title') }}</h2>

  <!-- One live region for loading, count and empty; errors use role="alert". Names are text, never HTML. -->
  <p role="status" class="mt-2 text-snow-muted">
    <template v-if="status === 'idle' || status === 'loading'">{{ t('places.loading') }}</template>
    <template v-else-if="status === 'success' && places.length === 0">{{ t('places.empty') }}</template>
    <template v-else-if="status === 'success'">{{ t('places.count', { n: places.length, km }, places.length) }}</template>
  </p>

  <div v-if="status === 'error' && errorKey" role="alert" class="mt-2">
    <p>{{ t(errorKey) }}</p>
    <button
      type="button"
      class="mt-3 min-h-11 border-2 border-snow px-4 text-sm font-bold hover:bg-snow hover:text-charcoal"
      @click="retry"
    >
      {{ t('places.retry') }}
    </button>
  </div>

  <ol v-if="places.length > 0" aria-labelledby="places-title" class="mt-3 divide-y divide-line-dark border-y border-line-dark">
    <li v-for="place in places" :key="place.id">
      <!-- A card: category icon, name, distance and (when it is not "other") the category. Selecting it centres the map on the place.
           The selection is shown with a bar, a heavier weight, the Amber fill and aria-current, never by colour alone. -->
      <button
        :id="`place-${place.id}`"
        type="button"
        :aria-current="place.id === selectedId ? 'true' : undefined"
        class="group flex min-h-11 w-full items-center gap-3 border-l-4 border-transparent py-3 pl-2 pr-2 text-left hover:bg-charcoal-raised aria-[current=true]:border-snow aria-[current=true]:bg-amber aria-[current=true]:font-bold aria-[current=true]:text-charcoal"
        @click="emit('select', place)"
      >
        <!-- Presentation attributes, not style="": the CSP has no 'unsafe-inline' for styles. -->
        <svg aria-hidden="true" viewBox="0 0 40 40" class="size-10 shrink-0">
          <circle cx="20" cy="20" r="19" :fill="CATEGORY_LOOK[categoryOf(place)].color" :stroke="GLYPH_COLOR" stroke-width="2" />
          <path
            :d="CATEGORY_LOOK[categoryOf(place)].icon"
            transform="translate(8 8)"
            fill="none"
            :stroke="GLYPH_COLOR"
            stroke-width="2.2"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
        <span class="min-w-0 flex-1">
          <span class="block break-words">{{ place.name }}</span>
          <span v-if="categoryOf(place) !== 'other'" class="block text-sm font-normal text-snow-muted group-aria-[current=true]:text-charcoal">{{ t(`places.category.${categoryOf(place)}`) }}</span>
        </span>
        <span class="shrink-0 text-sm tabular-nums text-snow-muted group-aria-[current=true]:text-charcoal">{{ formatDistance(place.distance_m, locale) }}</span>
      </button>
    </li>
  </ol>
</template>
