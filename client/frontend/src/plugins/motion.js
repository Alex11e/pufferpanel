const storageKey = 'ui.motion'
export const motionModes = ['full', 'fast', 'off']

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
}
