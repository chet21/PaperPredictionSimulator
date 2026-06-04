/** @type {import('tailwindcss').Config} */
export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        bg: "#0f172a",
        panel: "#111827",
        text: "#e5e7eb",
        good: "#22c55e",
        bad: "#ef4444",
        accent: "#06b6d4"
      }
    }
  },
  plugins: []
};
