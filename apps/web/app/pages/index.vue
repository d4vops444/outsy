<script setup lang="ts">
// Mobile: map on top, places sheet below. Desktop: 360 px panel on the left, map on the right.
const { t } = useI18n()
</script>

<template>
  <main class="flex min-h-0 flex-1 flex-col md:grid md:grid-cols-[360px_1fr]">
    <section
      aria-labelledby="places-title"
      class="order-2 max-h-[45dvh] overflow-y-auto border-t border-line p-4 md:order-1 md:max-h-none md:border-r md:border-t-0"
    >
      <h1 class="text-xl font-semibold">{{ t('app.name') }}</h1>
      <p class="mt-1 text-ink-muted">{{ t('app.tagline') }}</p>
      <h2 id="places-title" class="mt-6 text-base font-semibold">{{ t('places.title') }}</h2>
      <p class="mt-2 text-ink-muted">{{ t('places.empty') }}</p>
    </section>

    <section
      :aria-label="t('map.label')"
      class="order-1 flex min-h-48 flex-1 items-center justify-center bg-surface-muted p-4 md:order-2"
    >
      <p class="text-ink-muted">{{ t('map.placeholder') }}</p>
    </section>
  </main>
</template>
