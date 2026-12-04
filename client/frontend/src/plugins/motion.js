const storageKey = 'ui.motion'
export const motionModes = ['full', 'fast', 'off']
let listening = false

export function getMotion() {
  const saved = localStorage.getItem(storageKey)
  if (motionModes.includes(saved)) return saved
  return window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'off' : 'full'
}

export function setMotion(mode) {
  if (!motionModes.includes(mode)) return
  localStorage.setItem(storageKey, mode)
  document.documentElement.dataset.motion = mode
}

export function applyMotion() {
  document.documentElement.dataset.motion = getMotion()
  if (listening) return
  listening = true
  const preference = window.matchMedia?.('(prefers-reduced-motion: reduce)')
  preference?.addEventListener?.('change', () => {
    if (!motionModes.includes(localStorage.getItem(storageKey))) {
      document.documentElement.dataset.motion = getMotion()
    }
  })
  window.addEventListener('storage', event => {
    if (event.key === storageKey || event.key === null) {
      document.documentElement.dataset.motion = getMotion()
    }
  })
}
