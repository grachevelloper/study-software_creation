import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, beforeEach, vi } from 'vitest'

// Use the browser environment's storage even when Node exposes its own global.
const browserStorage = jsdom.window.localStorage
beforeEach(() => {
  vi.stubGlobal('localStorage', browserStorage)
})

afterEach(() => {
  cleanup()
  browserStorage.clear()
  vi.unstubAllGlobals()
})
