import type { MetadataRoute } from "next";
import { about } from "@/lib/site";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "Quirkettle", short_name: "Quirkettle", description: about,
    start_url: "/dashboard", display: "standalone", background_color: "#000000", theme_color: "#000000",
    icons: [{ src: "/icon.svg", sizes: "any", type: "image/svg+xml" }, { src: "/apple-icon", sizes: "180x180", type: "image/png" }],
  };
}
