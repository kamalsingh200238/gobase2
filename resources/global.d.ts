import Alpine from "alpinejs"
import htmx from "htmx.org"

declare global {
  interface Window {
    htmx: typeof htmx
    Alpine: typeof Alpine
  }
}

export {}
