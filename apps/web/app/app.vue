<script setup lang="ts">
const { t } = useI18n()
// Sets <html lang> (en / pt-PT) and dir during SSR.
const head = useLocaleHead({ dir: true, seo: false })

useHead({
  htmlAttrs: { lang: () => head.value.htmlAttrs?.lang, dir: () => head.value.htmlAttrs?.dir },
  title: () => t('app.name'),
  link: [{ rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }],
  meta: [{ name: 'description', content: () => t('app.description') }],
})
</script>

<template>
  <div class="on-dark flex h-dvh flex-col bg-charcoal text-snow">
    <header class="flex items-center justify-between gap-4 border-b border-line-dark px-4 py-2">
      <p class="font-display text-xl font-semibold">{{ t('app.name') }}</p>
      <LanguageSwitcher />
    </header>
    <NuxtPage />
  </div>
</template>
