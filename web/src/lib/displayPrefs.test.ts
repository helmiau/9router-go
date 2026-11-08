import { afterEach, beforeEach, describe, expect, it } from 'bun:test'
import {
  isDetailsExpandedByDefault,
  normalizeAdvancedSettingsVisible,
  setDetailsExpandedByDefault,
} from './displayPrefs'
// Bun has no DOM storage; displayPrefs guards on `typeof localStorage`, so a
// stub is installed per test and the previous descriptor is restored after
// (same shape as compactNumber.test.ts).
let entries: Record<string, string> = {}
const storageStub = {
  getItem: (key: string) => entries[key] ?? null,
  setItem: (key: string, value: string) => {
    entries[key] = value
  },
  removeItem: (key: string) => {
    delete entries[key]
  },
  clear: () => {
    entries = {}
  },
}
const previousDescriptor = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
beforeEach(() => {
  entries = {}
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    writable: true,
    value: storageStub,
  })
})
afterEach(() => {
  if (previousDescriptor) {
    Object.defineProperty(globalThis, 'localStorage', previousDescriptor)
  } else {
    Reflect.deleteProperty(globalThis, 'localStorage')
  }
})
describe('usage detail collapse preference', () => {
  it('starts collapsed on a browser that never touched the switch', () => {
    expect(isDetailsExpandedByDefault()).toBe(false)
  })
  it('round-trips the switch', () => {
    setDetailsExpandedByDefault(true)
    expect(isDetailsExpandedByDefault()).toBe(true)
    setDetailsExpandedByDefault(false)
    expect(isDetailsExpandedByDefault()).toBe(false)
  })
  it('treats a hand-edited value as collapsed', () => {
    localStorage.setItem('detailsExpandedByDefault', 'yes')
    expect(isDetailsExpandedByDefault()).toBe(false)
  })
})
// The advanced-settings disclosure preference is a server setting now
// (lib/advancedSettings.svelte.ts), so the browser-side switch that used to
// live in this file is gone. What is left is the normalizer, which is what
// turns a stored value into a boolean on the read path.
describe('normalizeAdvancedSettingsVisible', () => {
  it('reads a stored boolean', () => {
    expect(normalizeAdvancedSettingsVisible(true)).toBe(true)
    expect(normalizeAdvancedSettingsVisible(false)).toBe(false)
  })
  it('reads the string and number forms the same value can arrive in', () => {
    expect(normalizeAdvancedSettingsVisible('true')).toBe(true)
    expect(normalizeAdvancedSettingsVisible('1')).toBe(true)
    expect(normalizeAdvancedSettingsVisible(1)).toBe(true)
    expect(normalizeAdvancedSettingsVisible(0)).toBe(false)
    expect(normalizeAdvancedSettingsVisible('no')).toBe(false)
  })
  it('reads a missing key as off, which is what an untouched install shows', () => {
    expect(normalizeAdvancedSettingsVisible(undefined)).toBe(false)
    expect(normalizeAdvancedSettingsVisible(null)).toBe(false)
  })
})
// The Overview's two optional panels are hidden through the Usage arrangement
// (lib/usagePanel.svelte.ts) rather than a separate localStorage switch, so the
// coverage for that lives in usagePanelPlan.test.ts and nav.test.ts. Upstream's
// showComboFlow / showUsageTrend keys would be a second, competing control.
