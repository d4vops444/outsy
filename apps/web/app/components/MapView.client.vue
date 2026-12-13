<script setup lang="ts">
import type { Place } from '../composables/usePlacesSearch'
import { loadCredits, type Credit } from '../map/credits'
import { hasPmtiles } from '../map/probe'
import type { MapHandle } from '../map/mapView'

// Client only (the `.client` suffix). Nothing of MapLibre or PMTiles is imported here: `../map/mapView` is loaded with
// import() once the page is hydrated, so those libraries stay in their own chunk (plan 5.1, the 150 KB budget).
const props = defineProps<{
  places: Place[]
  selectedId: number | null
  busy: boolean
  /** A new object each time the user asks to see a place (list click): a plain `id` would not fire twice for the same place. */
  focusRequest: { place: Place } | null
}>()
const emit = defineEmits<{ searchArea: [center: { lat: number; lon: number }]; select: [id: number] }>()

const { t } = useI18n()
const host = useTemplateRef<HTMLElement>('host')
const state = ref<'loading' | 'ready' | 'nowebgl'>('loading')
const hasData = ref(true)
const terrainCredits = ref<Credit[] | null>(null)
const moved = ref(false)
let handle: MapHandle | null = null
let disposed = false

// Where "Map data not installed" points: the "Map" section of this app's README.
const MAP_DATA_HELP_URL = 'https://github.com/d4vops444/outsy/blob/main/apps/web/README.md#map'

const webgl2 = () => {
  const gl = document.createElement('canvas').getContext('webgl2')
  gl?.getExtension('WEBGL_lose_context')?.loseContext()
  return gl !== null
}

onMounted(async () => {
  if (!webgl2()) {
    state.value = 'nowebgl'
    return
  }
  // The chunk downloads while the probes run. A failed download (offline) is the same as no map: the list keeps working.
  const chunk = import('../map/mapView').catch(() => null)
  // The relief is switched on only with valid credits AND the terrain file; the style enforces it again.
  // A probe that times out counts as "not installed" / "no credits" (the terrain stays off).
  const basemap = await hasPmtiles('/tiles/basemap.pmtiles')
  let credits: Credit[] | null = null
  if (basemap) {
    const [loaded, terrainFile] = await Promise.all([loadCredits(), hasPmtiles('/tiles/terrain.pmtiles')])
    credits = terrainFile ? loaded : null
  }
  const mapModule = await chunk
  // The component may have been unmounted during the awaits: then nothing is created.
  if (disposed || !host.value) return
  if (!mapModule) {
    state.value = 'nowebgl'
    return
  }
  hasData.value = basemap
  terrainCredits.value = credits
  const { mountMap } = mapModule
  try {
    handle = mountMap({
      container: host.value,
      center: BRAGA_CENTER,
      basemap,
      terrain: credits,
      locale: {
        'Map.Title': t('map.ui.title'),
        'NavigationControl.ZoomIn': t('map.ui.zoomIn'),
        'NavigationControl.ZoomOut': t('map.ui.zoomOut'),
        'NavigationControl.ResetBearing': t('map.ui.resetBearing'),
      },
      reducedMotion: matchMedia('(prefers-reduced-motion: reduce)').matches,
      onUserMove: () => (moved.value = true),
      onSelect: (id) => emit('select', id),
    })
  } catch {
    // WebGL can fail even when the probe passed (context limits, a blocklisted GPU): the list keeps working.
    state.value = 'nowebgl'
    return
  }
  handle.setPlaces(props.places)
  handle.setSelected(props.selectedId)
  state.value = 'ready'
})

onBeforeUnmount(() => {
  disposed = true
  handle?.destroy()
  handle = null
})

watch(() => props.places, (places) => handle?.setPlaces(places))
watch(() => props.selectedId, (id) => handle?.setSelected(id))
watch(() => props.focusRequest, (request) => request && handle?.focusPlace(request.place))

function searchHere() {
  if (!handle) return
  const center = handle.getCenter()
  moved.value = false
  // The button disappears when it is pressed: keep the focus in the map instead of dropping it on <body> (WCAG 2.4.3).
  handle.focusCanvas()
  emit('searchArea', center)
}
</script>

<template>
  <div class="on-dark absolute inset-0 bg-charcoal text-snow">
    <!-- MapLibre owns this element: Vue renders nothing inside it. Its stylesheet sets position: relative, so the size
         comes from the parent (h-full w-full), not from absolute/inset. -->
    <div ref="host" class="h-full w-full" />

    <p v-if="state === 'loading'" role="status" class="absolute left-3 top-3 text-sm text-snow-muted">{{ t('map.loading') }}</p>
    <p v-else-if="state === 'nowebgl'" role="status" class="absolute inset-0 flex items-center justify-center p-6 text-center">{{ t('map.noWebgl') }}</p>
    <p v-else-if="!hasData" class="absolute bottom-3 left-16 right-3 text-right text-sm text-snow-muted sm:left-auto">
      {{ t('map.noData') }}
      <a
        class="underline underline-offset-2"
        :href="MAP_DATA_HELP_URL"
        target="_blank"
        rel="noopener noreferrer"
        >{{ t('map.noDataLink') }}</a
      >
    </p>

    <button
      v-if="state === 'ready' && moved && !busy"
      type="button"
      class="absolute left-1/2 top-3 z-10 min-h-11 -translate-x-1/2 border-2 border-charcoal bg-amber px-4 text-sm font-bold text-charcoal"
      @click="searchHere"
    >
      {{ t('map.searchArea') }}
    </button>

    <MapAttribution v-if="state !== 'nowebgl'" :terrain-credits="terrainCredits" />
  </div>
</template>
