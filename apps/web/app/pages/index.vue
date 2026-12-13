<script setup lang="ts">
// Mobile: map on top, places sheet below. Desktop: 360 px panel on the left, map on the right.
const { t } = useI18n()
const { status, places, errorKey, search } = usePlacesSearch()

// Browser only (the request is made from the user's browser, through the /api proxy).
onMounted(() => search(BRAGA_CENTER))
</script>

<template>
  <main class="flex min-h-0 flex-1 flex-col md:grid md:grid-cols-[360px_1fr]">
    <!-- tabindex="0": on a phone this region scrolls, and the keyboard must be able to reach it (WCAG 2.1.1).
         To be reassessed in PR 4 (map and layout). aria-labelledby points at the h2 id in PlacesList. -->
    <!-- eslint-disable-next-line vuejs-accessibility/no-noninteractive-tabindex -->
    <section
      aria-labelledby="places-title"
      tabindex="0"
      class="order-2 max-h-[45dvh] overflow-y-auto border-t border-line p-4 md:order-1 md:max-h-none md:border-r md:border-t-0"
    >
      <h1 class="text-xl font-semibold">{{ t('app.name') }}</h1>
      <p class="mt-1 text-ink-muted">{{ t('app.tagline') }}</p>
      <PlacesList :status="status" :places="places" :error-key="errorKey" @retry="search(BRAGA_CENTER)" />
    </section>

    <section
      :aria-label="t('map.label')"
      class="order-1 flex min-h-48 flex-1 items-center justify-center bg-surface-muted p-4 md:order-2"
    >
      <p class="text-ink-muted">{{ t('map.placeholder') }}</p>
    </section>
  </main>
</template>
