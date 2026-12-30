"use client";

import { useEffect, useRef } from "react";

const CELL = 4;
const HEAT = 36;
const FRAME_MS = 70;
// From cool tip to hot base. Heat darkens on a light page and glows on a dark one.
const light = ["#cfe3ff", "#a6ccff", "#73b0ff", "#4094ff", "#147bff", "#0068ff"];
const dark = ["#04224f", "#003f9e", "#0057e0", "#0f73ff", "#4d9dff", "#a3d0ff"];

const onBlue = ["#1474ff", "#2e85ff", "#559cff", "#82b6ff", "#b0d1ff", "#e0edff"];

/** Decorative pixel fire: heat enters at the bottom row, drifts up and cools. */
export function Flames({ className, tone }: { className?: string; tone?: "blue" }) {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    const ctx = canvas?.getContext("2d");
    if (!canvas || !ctx) return;
    const still = matchMedia("(prefers-reduced-motion: reduce)");
    const scheme = matchMedia("(prefers-color-scheme: dark)");
    let cols = 0;
    let rows = 0;
    let heat = new Float32Array(0);
    let time = 0;
    let last = 0;
    let frame = 0;
    let visible = false;
    let warm = 0;

    function step() {
      time += 0.07;
      for (let x = 0; x < cols; x++) {
        // Tall at the edges and low in the middle, so text stays on a clear page.
        const edge = Math.abs((x / (cols - 1)) * 2 - 1);
        const tongues = 0.72 + 0.28 * Math.sin(x * CELL * 0.041 + time) * Math.sin(x * CELL * 0.014 - time * 0.7);
        heat[(rows - 1) * cols + x] = HEAT * (0.3 + 0.7 * edge ** 1.6) * tongues;
      }
      const cooling = (HEAT / rows) * 2.1;
      for (let y = 0; y < rows - 1; y++) {
        for (let x = 0; x < cols; x++) {
          const from = Math.min(cols - 1, Math.max(0, x + Math.floor(Math.random() * 3) - 1));
          heat[y * cols + x] = Math.max(0, (heat[(y + 1) * cols + from] ?? 0) - Math.random() ** 3 * 2 * cooling);
        }
      }
    }

    function draw() {
      if (!canvas || !ctx) return;
      const palette = tone ? onBlue : scheme.matches ? dark : light;
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      let shade = -1;
      for (let i = 0; i < heat.length; i++) {
        const h = (heat[i] ?? 0) / HEAT;
        if (h < 0.04) continue;
        const size = 1 + Math.min(1, h * 1.5) * (CELL - 2);
        const inset = (CELL - size) / 2;
        const next = Math.min(palette.length - 1, Math.floor(h * palette.length * 1.15));
        if (next !== shade) ctx.fillStyle = palette[shade = next] ?? "";
        ctx.fillRect((i % cols) * CELL + inset, Math.floor(i / cols) * CELL + inset, size, size);
      }
    }

    function resize() {
      if (!canvas) return;
      cols = Math.max(2, Math.ceil(canvas.clientWidth / CELL));
      rows = Math.max(2, Math.floor(canvas.clientHeight / CELL));
      const ratio = Math.min(2, devicePixelRatio);
      canvas.width = canvas.clientWidth * ratio;
      canvas.height = rows * CELL * ratio;
      ctx?.scale(ratio, ratio);
      heat = new Float32Array(cols * rows);
      warm = rows * 1.5;
      update();
    }

    function tick(now: number) {
      frame = requestAnimationFrame(tick);
      if (now - last < (warm > 0 ? FRAME_MS / 3 : FRAME_MS)) return;
      last = now;
      // The fire grows over the first frames, so it never blocks the page.
      for (let i = warm > 0 ? 5 : 1; i > 0; i--, warm--) step();
      draw();
    }

    // Burns only while on screen, and holds one frame for reduced motion.
    function update() {
      cancelAnimationFrame(frame);
      if (!visible || !cols) return;
      if (still.matches) while (warm-- > 0) step();
      draw();
      if (!still.matches) frame = requestAnimationFrame(tick);
    }

    const size = new ResizeObserver(resize);
    const seen = new IntersectionObserver(([e]) => {
      visible = e?.isIntersecting ?? false;
      update();
    });
    size.observe(canvas);
    seen.observe(canvas);
    still.addEventListener("change", update);
    scheme.addEventListener("change", update);
    return () => {
      cancelAnimationFrame(frame);
      size.disconnect();
      seen.disconnect();
      still.removeEventListener("change", update);
      scheme.removeEventListener("change", update);
    };
  }, [tone]);

  return <canvas ref={ref} className={className} aria-hidden="true" />;
}
