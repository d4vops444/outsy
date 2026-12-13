import { createConfigForNuxt } from '@nuxt/eslint-config/flat'
import vuejsAccessibility from 'eslint-plugin-vuejs-accessibility'

export default createConfigForNuxt({ features: { tooling: true } })
  .append(...vuejsAccessibility.configs['flat/recommended'])
  .append({
    ignores: ['.nuxt/**', '.output/**', 'playwright-report/**', 'test-results/**'],
  })
  .append({
    rules: {
      // Place names come from OpenStreetMap: never render them as HTML (plan 4.3).
      'vue/no-v-html': 'error',
      // Coordinates must never reach the console (plan 4.2).
      'no-console': 'error',
    },
  })
  .append({
    files: ['tests/**', 'scripts/**'],
    rules: { 'no-console': 'off' },
  })
