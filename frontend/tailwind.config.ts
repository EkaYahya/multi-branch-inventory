import type { Config } from "tailwindcss";

export default {
  content: ["./app/**/*.{ts,tsx}", "./components/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        ink: "#21302a",
        forest: "#214f3e",
        canvas: "#f8f8f4",
      },
    },
  },
  plugins: [],
} satisfies Config;
