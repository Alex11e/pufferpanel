import test from 'node:test'
import assert from 'node:assert/strict'

const storage = new Map()
const media = { matches: false, addEventListener(type, callback) { this[type] = callback } }
const events = {}
globalThis.localStorage = {
  getItem: key => storage.get(key) ?? null,
  setItem: (key, value) => storage.set(key, value)
}
globalThis.document = { documentElement: { dataset: {} } }
globalThis.window = {
  matchMedia: () => media,
  addEventListener: (type, callback) => { events[type] = callback }
}

const { applyMotion, getMotion, setMotion } = await import('../src/plugins/motion.js')

test('motion follows system preference until a mode is chosen', () => {
  applyMotion()
  assert.equal(getMotion(), 'full')
  assert.equal(document.documentElement.dataset.motion, 'full')
  media.matches = true
  media.change()
  assert.equal(document.documentElement.dataset.motion, 'off')
  setMotion('fast')
  media.matches = false
  media.change()
  assert.equal(document.documentElement.dataset.motion, 'fast')
  assert.equal(storage.get('ui.motion'), 'fast')
})

test('motion follows changes from another tab and ignores invalid modes', () => {
  setMotion('invalid')
  assert.equal(storage.get('ui.motion'), 'fast')
  storage.set('ui.motion', 'off')
  events.storage({ key: 'ui.motion' })
  assert.equal(document.documentElement.dataset.motion, 'off')
  storage.delete('ui.motion')
  events.storage({ key: null })
  assert.equal(document.documentElement.dataset.motion, 'full')
})
