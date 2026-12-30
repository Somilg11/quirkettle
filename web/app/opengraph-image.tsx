import { ImageResponse } from "next/og";
import { icon } from "@/lib/icon";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "Quirkettle: break your payment webhooks before production does";

const blues = ["#04224f", "#003f9e", "#0057e0", "#0f73ff", "#4d9dff"];

/** The preview shown when a link is shared. Drawn once, at build time. */
export default function Preview() {
  const pixels = [];
  for (let x = 0; x < 60; x++) {
    const edge = Math.abs(x / 59 - 0.5) * 2;
    const height = Math.round(2 + 11 * edge ** 1.7 + 2 * Math.sin(x * 1.7) * edge);
    for (let y = 0; y < height; y++) {
      pixels.push(<div key={`${x}-${y}`} style={{ position: "absolute", left: x * 20 + 2, bottom: y * 20 + 2, width: 16, height: 16, background: blues[Math.max(0, Math.min(4, Math.floor(((height - y) / 13) * 5)))] }} />);
    }
  }
  return new ImageResponse(
    <div style={{ width: "100%", height: "100%", display: "flex", flexDirection: "column", alignItems: "center", background: "#000", color: "#fff", paddingTop: 64 }}>
      {pixels}
      {/* eslint-disable-next-line jsx-a11y/alt-text -- drawn into a PNG */}
      <img src={icon} width={120} height={120} />
      <div style={{ fontSize: 72, letterSpacing: -2, marginTop: 24 }}>Break your payment webhooks</div>
      <div style={{ fontSize: 72, letterSpacing: -2, color: "#5ca4ff" }}>before production does</div>
      <div style={{ fontSize: 30, color: "#b0b2b5", marginTop: 28 }}>Quirkettle, fault testing for payment webhooks</div>
    </div>,
    size,
  );
}
