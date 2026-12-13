<script setup lang="ts">
import type { Place } from '../composables/usePlacesSearch'

// Mobile: map on top, collapsible bottom sheet below. Desktop: collapsible 360 px panel on the left, map on the right.
const { t } = useI18n()
const { status, places, errorKey, search } = usePlacesSearch()

const selectedId = ref<number | null>(null)
// One state for both layouts: the sheet on a phone, the side panel on a PC. Open at first: the list is the text alternative of the map.
const panelOpen = ref(true)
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
  <main class="flex min-h-0 flex-1 flex-col md:grid md:grid-rows-[minmax(0,1fr)]" :class="panelOpen ? 'md:grid-cols-[360px_1fr]' : 'md:grid-cols-[0px_1fr]'">
    <!-- aria-labelledby points at the h2 id in PlacesList. Collapsed = the body is display: none (out of the Tab order and of the
         accessibility tree) and the map takes the room; on a phone only the handle stays, on a PC the toggle sits on the map. -->
    <section
      aria-labelledby="places-title"
      class="order-2 flex min-h-0 flex-col border-t border-line-dark bg-charcoal md:order-1 md:overflow-hidden md:border-r md:border-t-0"
      :class="{ 'md:border-r-0': !panelOpen }"
    >
      <!-- Phone only: the handle of the bottom sheet. -->
      <button
        type="button"
        class="flex min-h-11 w-full shrink-0 flex-col items-center justify-center gap-1 text-sm font-bold md:hidden"
        :aria-expanded="panelOpen"
        aria-controls="places-body"
        @click="panelOpen = !panelOpen"
      >
        <span aria-hidden="true" class="h-1 w-10 bg-snow-muted" />
        {{ panelOpen ? t('panel.hide') : t('panel.show') }}
      </button>
      <!-- tabindex="0": this region scrolls, and the keyboard must be able to reach it (WCAG 2.1.1). -->
      <!-- eslint-disable-next-line vuejs-accessibility/no-noninteractive-tabindex -->
      <div
        id="places-body"
        tabindex="0"
        class="max-h-[calc(45dvh-2.75rem)] overflow-y-auto p-4 pt-1 md:max-h-none md:flex-1 md:pt-4"
        :class="panelOpen ? 'block' : 'hidden'"
      >
        <h1 class="font-display text-2xl font-semibold">{{ t('app.name') }}</h1>
        <p class="mt-1 text-snow-muted">{{ t('app.tagline') }}</p>
        <PlacesList
          :status="status"
          :places="places"
          :error-key="errorKey"
          :selected-id="selectedId"
          :visible="panelOpen"
          @retry="search(center)"
          @select="pick"
        />
      </div>
    </section>

    <section :aria-label="t('map.label')" class="relative order-1 min-h-64 flex-1 bg-charcoal md:order-2">
      <!-- PC only: a tab on the edge of the map that hides or shows the side panel (flat Snow, like the map controls). -->
      <button
        type="button"
        class="absolute left-0 top-1/2 z-20 hidden h-14 w-11 -translate-y-1/2 items-center justify-center border-2 border-l-0 border-charcoal bg-snow text-charcoal md:inline-flex"
        :aria-expanded="panelOpen"
        aria-controls="places-body"
        :aria-label="panelOpen ? t('panel.hide') : t('panel.show')"
        @click="panelOpen = !panelOpen"
      >
        <svg aria-hidden="true" viewBox="0 0 24 24" class="size-6" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
          <path :d="panelOpen ? 'M15 5l-7 7 7 7' : 'M9 5l7 7-7 7'" />
        </svg>
      </button>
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
