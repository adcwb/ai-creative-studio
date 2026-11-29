import { cleanup } from '@testing-library/react'
import { afterEach, beforeEach } from 'vitest'
import { setActiveLocale } from './i18n'

function createMemoryStorage(): Storage {
  const store = new Map<string, string>()
  return {
    get length() {
      return store.size
    },
    clear() {
      store.clear()
    },
    getItem(key: string) {
      return store.get(String(key)) ?? null
    },
    key(index: number) {
      return Array.from(store.keys())[index] ?? null
    },
    removeItem(key: string) {
      store.delete(String(key))
    },
    setItem(key: string, value: string) {
      store.set(String(key), String(value))
    },
  }
}

if (typeof window !== 'undefined') {
  if (typeof window.localStorage === 'undefined') {
    const memoryStorage = createMemoryStorage()
    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      writable: true,
      value: memoryStorage,
    })
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      writable: true,
      value: memoryStorage,
    })
  }
  if (typeof window.matchMedia !== 'function') {
    Object.defineProperty(window, 'matchMedia', {
      writable: true,
      value: (query: string) => ({
        matches: false,
        media: query,
        onchange: null,
        addListener: () => {},
        removeListener: () => {},
        addEventListener: () => {},
        removeEventListener: () => {},
        dispatchEvent: () => false,
      }),
    })
  }
  window.scrollTo = () => {}
  if (typeof window.ResizeObserver !== 'function') {
    window.ResizeObserver = class ResizeObserver {
      observe() {}
      unobserve() {}
      disconnect() {}
    }
  }
}

setActiveLocale('zh-CN')

beforeEach(() => {
  if (typeof localStorage !== 'undefined') {
    localStorage.clear()
  }
  setActiveLocale('zh-CN')
})

afterEach(() => {
  cleanup()
  setActiveLocale('zh-CN')
})
