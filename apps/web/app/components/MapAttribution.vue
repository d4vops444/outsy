<script setup lang="ts">
import type { Credit } from '../map/credits'

// Our own credits instead of MapLibre's AttributionControl: it also lists the terrain sources read from
// /tiles/attribution.json (a licence obligation). Everything here is rendered as text; a link only if it is https.
defineProps<{ terrainCredits: readonly Credit[] | null }>()

const { t } = useI18n()
// Below 640 px: a compact "i" button (the OSMF accepts it for interactive maps). From 640 px: always open (CSS only).
const open = ref(false)
</script>

<template>
  <div class="absolute bottom-2 left-2 z-10 flex max-w-[calc(100%-1rem)] flex-col items-start gap-1 sm:max-w-sm">
    <!-- eslint-disable-next-line vuejs-accessibility/no-noninteractive-tabindex -- a scrollable region must be reachable by keyboard -->
    <div
      id="map-credits"
      tabindex="0"
      role="group"
      :aria-label="t('map.credits.heading')"
      class="max-h-48 overflow-y-auto border-2 border-snow bg-charcoal p-3 text-xs leading-6 text-snow sm:block"
      :class="open ? 'block' : 'hidden'"
    >
      <ul>
        <li>
          <a class="underline underline-offset-2" href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer"
            >© OpenStreetMap contributors</a
          >
        </li>
        <li>
          <a class="underline underline-offset-2" href="https://maplibre.org" target="_blank" rel="noopener noreferrer">MapLibre</a>
        </li>
      </ul>
      <template v-if="terrainCredits">
        <p class="mt-1 font-bold">{{ t('map.credits.terrain') }}</p>
        <ul>
          <li v-for="(credit, index) in terrainCredits" :key="index">
            <a v-if="credit.href" class="underline underline-offset-2" :href="credit.href" target="_blank" rel="noopener noreferrer">{{ credit.text }}</a>
            <template v-else>{{ credit.text }}</template>
          </li>
        </ul>
        <p class="mt-1">{{ t('map.credits.terrainNote') }}</p>
      </template>
    </div>

    <button
      type="button"
      class="inline-flex size-11 items-center justify-center border-2 border-charcoal bg-snow text-charcoal sm:hidden"
      :aria-expanded="open"
      aria-controls="map-credits"
      :aria-label="t('map.credits.toggle')"
      @click="open = !open"
    >
      <svg aria-hidden="true" viewBox="0 0 24 24" class="size-6" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="12" cy="12" r="9" />
        <path d="M12 11v6" stroke-linecap="round" />
        <circle cx="12" cy="7.5" r="0.6" fill="currentColor" />
      </svg>
    </button>
  </div>
</template>
