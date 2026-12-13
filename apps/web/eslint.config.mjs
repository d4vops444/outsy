import { createConfigForNuxt } from '@nuxt/eslint-config/flat'
import vuejsAccessibility from 'eslint-plugin-vuejs-accessibility'

export default createConfigForNuxt({ features: { tooling: true } })
  .append(...vuejsAccessibility.configs['flat/recommended'])
  .append({
    ignores: ['.nuxt/**', '.output/**', 'app/api/schema.d.ts', 'playwright-report/**', 'test-results/**'],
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
    // The API client is built in one place, app/composables/ (usePlacesSearch), where coordinates go
    // through roundCoord. Unit tests live outside it and do not import the package (they mock fetch).
    ignores: ['app/composables/**'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: 'openapi-fetch',
              message:
                'Use it only in app/composables/: coordinates must go through roundCoord there (location privacy, plan 7 D4).',
            },
          ],
        },
      ],
    },
  })
  .append({
    files: ['tests/**', 'scripts/**'],
    rules: { 'no-console': 'off' },
  })
