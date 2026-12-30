/** @type {import('tailwindcss').Config} */
module.exports = {
	darkMode: ["class"],
	content: ["./index.html", "./src/**/*.{js,ts,jsx,tsx}"],
	theme: {
		extend: {
			keyframes: {
				"accordion-down": {
					from: { height: "0" },
					to: { height: "var(--radix-accordion-content-height)" },
				},
				"accordion-up": {
					from: { height: "var(--radix-accordion-content-height)" },
					to: { height: "0" },
				},
				"record-pulse": {
					"0%, 100%": { boxShadow: "0 0 8px rgba(239, 68, 68, 0.15)" },
					"50%": { boxShadow: "0 0 16px rgba(239, 68, 68, 0.4)" },
				},
				"mic-panel-in": {
					from: { opacity: "0", transform: "translateY(4px)" },
					to: { opacity: "1", transform: "translateY(0)" },
				},
			},
			animation: {
				"accordion-down": "accordion-down 0.2s ease-out",
				"accordion-up": "accordion-up 0.2s ease-out",
				"record-pulse": "record-pulse 1.5s ease-in-out infinite",
				"mic-panel-in": "mic-panel-in 0.15s ease-out",
			},
			boxShadow: {
				"hud-bar": "0 2px 16px rgba(0, 0, 0, 0.28), 0 0 44px rgba(59, 130, 246, 0.12)",
				"mic-panel": "0 2px 12px rgba(0, 0, 0, 0.22), 0 0 32px rgba(59, 130, 246, 0.08)",
			},
			borderRadius: {
				lg: "var(--r-lg)",
				md: "var(--r-md)",
				sm: "var(--r-sm)",
			},
			colors: {
				// The same design tokens as src/styles/design-tokens.css — no hsl() wrapper:
				// those variables are hex/CSS colours, so `hsl(var(--x))` was invalid and fell
				// back to the browser default.
				background: "var(--bg)",
				foreground: "var(--fg)",
				card: {
					DEFAULT: "var(--surface)",
					foreground: "var(--fg)",
				},
				popover: {
					DEFAULT: "var(--surface-1)",
					foreground: "var(--fg)",
				},
				primary: {
					DEFAULT: "var(--brand)",
					foreground: "var(--accent-on)",
				},
				secondary: {
					DEFAULT: "var(--surface-2)",
					foreground: "var(--fg)",
				},
				muted: {
					DEFAULT: "var(--surface-2)",
					foreground: "var(--muted)",
				},
				accent: {
					DEFAULT: "var(--brand-soft)",
					foreground: "var(--fg)",
				},
				destructive: {
					DEFAULT: "var(--danger)",
					foreground: "#ffffff",
				},
				border: "var(--border)",
				input: "var(--border)",
				ring: "var(--brand)",
				chart: {
					1: "var(--brand)",
					2: "var(--zoom)",
					3: "var(--annotation)",
					4: "var(--speed)",
					5: "var(--danger)",
				},
			},
		},
	},
	plugins: [require("tailwindcss-animate")],
};
