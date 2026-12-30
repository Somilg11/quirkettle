import localFont from "next/font/local";

// Latin files only. Next preloads them and sizes the fallback to avoid a shift.
const inter = localFont({ src: "../node_modules/@fontsource-variable/inter/files/inter-latin-wght-normal.woff2", variable: "--font-inter", weight: "100 900" });
const display = localFont({ src: "../node_modules/@fontsource-variable/tasa-orbiter/files/tasa-orbiter-latin-wght-normal.woff2", variable: "--font-orbiter", weight: "400 800" });
const mono = localFont({ src: "../node_modules/@fontsource/jetbrains-mono/files/jetbrains-mono-latin-400-normal.woff2", variable: "--font-jetbrains", weight: "400", adjustFontFallback: false, preload: false });

export const fonts = `${inter.variable} ${display.variable} ${mono.variable}`;
