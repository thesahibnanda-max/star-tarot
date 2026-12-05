import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "astro/config";

const siteURL = process.env.PUBLIC_SITE_URL;

export default defineConfig({
  site: siteURL || undefined,
  outDir: "../dist",
  trailingSlash: "ignore",
  build: {
    format: "directory",
    inlineStylesheets: "always",
    assets: "_astro",
  },
  devToolbar: {
    enabled: false,
  },
  vite: {
    plugins: [tailwindcss()],
    build: {
      assetsInlineLimit: 0,
    },
    server: {
      proxy: {
        "/api": {
          target: "http://127.0.0.1:8080",
          changeOrigin: false,
        },
      },
    },
  },
});
