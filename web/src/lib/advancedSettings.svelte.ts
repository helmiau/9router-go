import { normalizeAdvancedSettingsVisible } from './displayPrefs'
/**
 * The dashboard's disclosure preference — whether the heavy Settings blocks
 * (the currency rate grid, the per-panel Usage list, the sidebar
 * feature-visibility row) start unfolded — in one place.
 *
 * It used to be a browser localStorage value, which meant the Android app
 * could not offer the same toggle and an operator who set it on a desktop lost
 * it on their phone. It is a server setting now: App.svelte pushes the stored
 * value in after every settings load, the Settings panel writes it back with
 * the rest of the form, and the Android app reads and writes it through the
 * same route.
 *
 * The state stays private because Svelte 5 forbids exporting a `$state` binding
 * that is later reassigned (svelte.dev/e/state_invalid_export); the exported
 * functions read it at call time, which is what makes them reactive.
 */
let advanced = $state(false)

/** Whether the heavy Settings blocks start unfolded. */
export function isAdvancedSettingsVisible(): boolean {
  return advanced
}

/**
 * Applies whatever the server returned (or the last panel edit).
 *
 * A missing key reads as off, which is what an untouched install shows: the
 * blocks stay folded until an operator asks for them.
 */
export function setAdvancedSettingsVisible(value: unknown): void {
  advanced = normalizeAdvancedSettingsVisible(value)
}
