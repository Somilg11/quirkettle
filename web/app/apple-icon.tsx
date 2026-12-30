import { ImageResponse } from "next/og";
import { icon } from "@/lib/icon";

export const size = { width: 180, height: 180 };
export const contentType = "image/png";

export default function AppleIcon() {
  return new ImageResponse(
    // eslint-disable-next-line jsx-a11y/alt-text -- drawn into a PNG
    <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center", background: "#000" }}><img src={icon} width={132} height={132} /></div>,
    size,
  );
}
