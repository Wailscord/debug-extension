import { defineConfig } from "vite";

export default defineConfig({
  build: {
    lib: { entry: "frontend/index.tsx", formats: ["es"], fileName: "index", cssFileName: "index" },
    rollupOptions: { external: ["react", "react/jsx-runtime", "@wailscord/api", "@wailscord/api/icons"] },
  },
});
