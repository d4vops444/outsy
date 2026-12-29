import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'

type Tree = { [key: string]: string | Tree }

const read = (rel: string) => readFileSync(fileURLToPath(new URL(rel, import.meta.url)), 'utf8')
const en = JSON.parse(read('../../i18n/locales/en.json')) as Tree
const pt = JSON.parse(read('../../i18n/locales/pt-PT.json')) as Tree

function leaves(tree: Tree, prefix = ''): Record<string, string> {
  return Object.entries(tree).reduce<Record<string, string>>((acc, [key, value]) => {
    const path = prefix ? `${prefix}.${key}` : key
    return typeof value === 'string' ? { ...acc, [path]: value } : { ...acc, ...leaves(value, path) }
  }, {})
}

const enLeaves = leaves(en)
const ptLeaves = leaves(pt)

// The contract is the source of truth for the error codes: nothing is hard-coded here.
const contract = parse(read('../../../../api/openapi.yaml')) as {
  components: { schemas: { Error: { properties: { code: { enum: string[] } } } } }
}
const errorCodes = contract.components.schemas.Error.properties.code.enum

describe('locales', () => {
  it('en and pt-PT have exactly the same keys', () => {
    expect(Object.keys(ptLeaves).sort()).toEqual(Object.keys(enLeaves).sort())
  })

  it('has no empty strings', () => {
    for (const [key, value] of [...Object.entries(enLeaves), ...Object.entries(ptLeaves)]) {
      expect(value.trim(), key).not.toBe('')
    }
  })

  it('reads a non-empty list of error codes from the contract', () => {
    expect(errorCodes.length).toBeGreaterThan(0)
  })

  it.each(['en', 'pt-PT'])('%s translates every Error.code of the contract', (name) => {
    const leavesOf = name === 'en' ? enLeaves : ptLeaves
    for (const code of errorCodes) {
      expect(leavesOf[`errors.${code}`], `errors.${code}`).toBeTruthy()
    }
  })

  it.each(['en', 'pt-PT'])('%s has the map texts, the MapLibre control labels and the credits', (name) => {
    const leavesOf = name === 'en' ? enLeaves : ptLeaves
    for (const key of [
      'map.label',
      'map.loading',
      'map.noWebgl',
      'map.noData',
      'map.noDataLink',
      'map.searchArea',
      'map.ui.title',
      'map.ui.zoomIn',
      'map.ui.zoomOut',
      'map.ui.resetBearing',
      'map.credits.toggle',
      'map.credits.heading',
      'map.credits.terrain',
      'map.credits.terrainNote',
    ]) {
      expect(leavesOf[key], key).toBeTruthy()
    }
  })

  it('the two languages really differ in the map texts (not an untranslated copy)', () => {
    for (const key of ['map.noData', 'map.searchArea', 'map.ui.zoomIn', 'map.credits.terrainNote', 'panel.hide', 'places.category.eat']) {
      expect(ptLeaves[key], key).not.toBe(enLeaves[key])
    }
  })

  it.each(['en', 'pt-PT'])('%s has the generic and network fallbacks and the list texts', (name) => {
    const leavesOf = name === 'en' ? enLeaves : ptLeaves
    for (const key of [
      'errors.generic',
      'errors.network',
      'places.empty',
      'places.loading',
      'places.count',
      'places.retry',
      'places.category.eat',
      'places.category.cafe',
      'places.category.nature',
      'places.category.culture',
      'places.category.stay',
      'places.category.do',
      'panel.hide',
      'panel.show',
    ]) {
      expect(leavesOf[key], key).toBeTruthy()
    }
  })
})

describe('places.count (singular | plural)', () => {
  it.each(['en', 'pt-PT'])('%s has two forms, each with {n} and {km}', (name) => {
    const forms = (name === 'en' ? enLeaves : ptLeaves)['places.count']!.split('|')
    expect(forms).toHaveLength(2)
    for (const form of forms) {
      expect(form).toContain('{n}')
      expect(form).toContain('{km}')
    }
  })
})
