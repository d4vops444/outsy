<script setup lang="ts">
const { t, locale, locales } = useI18n()
const switchLocalePath = useSwitchLocalePath()

const items = computed(() =>
  locales.value.map((l) => ({ code: l.code, label: l.code.toUpperCase(), name: `${l.code.toUpperCase()} (${l.name})`, lang: l.language ?? l.code, path: switchLocalePath(l.code) })),
)
</script>

<template>
  <nav :aria-label="t('nav.language')">
    <ul class="flex gap-1">
      <li v-for="item in items" :key="item.code">
        <NuxtLink
          :to="item.path"
          :lang="item.lang"
          :hreflang="item.lang"
          :aria-label="item.name"
          :aria-current="item.code === locale ? 'true' : undefined"
          class="inline-flex min-h-11 min-w-11 items-center justify-center px-3 text-sm font-medium underline-offset-4 aria-[current=true]:bg-snow aria-[current=true]:text-charcoal"
          :class="item.code === locale ? '' : 'hover:underline'"
        >
          {{ item.label }}
        </NuxtLink>
      </li>
    </ul>
  </nav>
</template>
