import { defineConfig } from "vite";

// The server's CSP (default-src 'self') blocks data: URIs, so never inline assets.
export default defineConfig({ build: { assetsInlineLimit: 0 } });
