import "@awesome.me/webawesome/dist/styles/themes/default.css"
import "../../css/main.css"

import htmx from "htmx.org"
import Alpine from "alpinejs"
import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

import "@awesome.me/webawesome/dist/components/button/button.js"
import "@awesome.me/webawesome/dist/components/callout/callout.js"
import "@awesome.me/webawesome/dist/components/dialog/dialog.js"
import "@awesome.me/webawesome/dist/components/input/input.js"
import { setBasePath } from "@awesome.me/webawesome"
setBasePath("/static/web-awesome/")

htmx.config.disableInheritance = true

// 204 No Content by default does nothing, but is not an error
// 2xx, 3xx and 422 responses are non-errors and are swapped
// 4xx & 5xx responses are swapped and are errors
// all other responses are swapped using "..." as a catch-all
htmx.config.responseHandling = [
  { code: "204", swap: false },
  { code: "[23]..", swap: true },
  { code: "422", swap: true },
  { code: "[45]..", swap: true, error: true },
  { code: "...", swap: true },
]

document.addEventListener("alpine:init", () => {
  Alpine.data("app", () => ({
    cn(...inputs: ClassValue[]) {
      return twMerge(clsx(inputs))
    },
  }))
})

window.htmx = htmx
window.Alpine = Alpine
