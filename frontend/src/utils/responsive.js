export function isTouchNavigation() {
  if (typeof window === 'undefined') return false
  return window.matchMedia('(hover: none), (pointer: coarse), (max-width: 720px)').matches
}
