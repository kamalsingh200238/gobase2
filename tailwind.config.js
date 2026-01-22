/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./pkg/**/*.templ",
    "./internal/**/*.templ",
    "./resources/**/.{js,ts,html}",
  ],
  prefix: "tw",
}
