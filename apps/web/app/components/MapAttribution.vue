<script setup lang="ts">
import type { Credit } from '../map/credits'

// Our own credits instead of MapLibre's AttributionControl: it also lists the terrain sources read from
// /tiles/attribution.json (a licence obligation). Everything here is rendered as text; a link only if it is https.
// A compact "i" button on every screen size (the OSMF accepts it for interactive maps); ALL the credits are inside, one click away.
defineProps<{ terrainCredits: readonly Credit[] | null }>()

const { t } = useI18n()
const open = ref(false)
const root = useTemplateRef<HTMLElement>('root')
const button = useTemplateRef<HTMLElement>('button')
const panel = useTemplateRef<HTMLElement>('panel')

async function toggle() {
  open.value = !open.value
  // Opened: focus moves to the credits (it is also the scrollable region), so a keyboard user reads them at once.
  if (open.value) {
    await nextTick()
    panel.value?.focus()
  }
}

function close(returnFocus: boolean) {
  if (!open.value) return
  open.value = false
  if (returnFocus) button.value?.focus()
}

// Esc closes and gives the focus back to the button. A click or tap anywhere else (the map included) closes too, and so does
// Tab leaving the control.
const onPointerDown = (e: PointerEvent) => !root.value?.contains(e.target as Node) && close(false)
function onFocusOut(e: FocusEvent) {
  if (e.relatedTarget instanceof Node && !root.value?.contains(e.relatedTarget)) close(false)
}
watch(open, (isOpen) => {
  if (isOpen) document.addEventListener('pointerdown', onPointerDown, true)
  else document.removeEventListener('pointerdown', onPointerDown, true)
})
onBeforeUnmount(() => document.removeEventListener('pointerdown', onPointerDown, true))
</script>

<template>
  <!-- The button comes first in the DOM (so Tab goes button, then credits); flex-col-reverse draws the credits above it. -->
  <!-- eslint-disable-next-line vuejs-accessibility/no-static-element-interactions -- Esc and focusout bubble up from the button and the credits inside; this wrapper is not a control -->
  <div
    ref="root"
    class="absolute bottom-2 left-2 z-10 flex max-w-[calc(100%-1rem)] flex-col-reverse items-start gap-1 sm:max-w-sm"
    @keydown.esc="close(true)"
    @focusout="onFocusOut"
  >
    <button
      ref="button"
      type="button"
      class="inline-flex size-11 shrink-0 items-center justify-center border-2 border-charcoal bg-snow text-charcoal"
      :aria-expanded="open"
      aria-controls="map-credits"
      :aria-label="t('map.credits.toggle')"
      @click="toggle"
    >
      <svg aria-hidden="true" viewBox="0 0 24 24" class="size-6" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="12" cy="12" r="9" />
        <path d="M12 11v6" stroke-linecap="round" />
        <circle cx="12" cy="7.5" r="0.6" fill="currentColor" />
      </svg>
    </button>

    <!-- eslint-disable-next-line vuejs-accessibility/no-noninteractive-tabindex -- a scrollable region must be reachable by keyboard -->
    <div
      id="map-credits"
      ref="panel"
      tabindex="0"
      role="group"
      :aria-label="t('map.credits.heading')"
      class="max-h-[50dvh] overflow-y-auto border-2 border-snow bg-charcoal p-3 text-xs leading-6 text-snow"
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
  </div>
</template>
