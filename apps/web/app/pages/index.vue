<script setup lang="ts">
import type { Place } from '../composables/usePlacesSearch'

// Mobile: map on top, places sheet below. Desktop: 360 px panel on the left, map on the right.
const { t } = useI18n()
const { status, places, errorKey, search } = usePlacesSearch()

const selectedId = ref<number | null>(null)
const focusRequest = ref<{ place: Place } | null>(null)
// The last centre searched: "Try again" repeats that search, not always the first one.
let center = BRAGA_CENTER

function searchAt(next: { lat: number; lon: number }) {
  center = next
  selectedId.value = null
  return search(next)
}

// List click: select the place and centre the map on it. Marker click: select only (the map is already there).
function pick(place: Place) {
  selectedId.value = place.id
  focusRequest.value = { place }
}

// Browser only (the request is made from the user's browser, through the /api proxy).
onMounted(() => searchAt(BRAGA_CENTER))
</script>

<template>
  <main class="flex min-h-0 flex-1 flex-col md:grid md:grid-cols-[360px_1fr]">
    <!-- tabindex="0": on a phone this region scrolls, and the keyboard must be able to reach it (WCAG 2.1.1).
         aria-labelledby points at the h2 id in PlacesList. -->
    <!-- eslint-disable-next-line vuejs-accessibility/no-noninteractive-tabindex -->
    <section
      aria-labelledby="places-title"
      tabindex="0"
      class="order-2 max-h-[45dvh] overflow-y-auto border-t border-line p-4 md:order-1 md:max-h-none md:border-r md:border-t-0"
    >
      <h1 class="font-display text-2xl font-semibold">{{ t('app.name') }}</h1>
      <p class="mt-1 text-ink-muted">{{ t('app.tagline') }}</p>
      <PlacesList
        :status="status"
        :places="places"
        :error-key="errorKey"
        :selected-id="selectedId"
        @retry="search(center)"
        @select="pick"
      />
    </section>

    <section :aria-label="t('map.label')" class="relative order-1 min-h-64 flex-1 bg-charcoal md:order-2">
      <MapView
        :places="places"
        :selected-id="selectedId"
        :busy="status === 'loading'"
        :focus-request="focusRequest"
        @search-area="searchAt"
        @select="selectedId = $event"
      />
    </section>
  </main>
</template>
