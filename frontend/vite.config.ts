import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // The app imports the generated API client from ../sdks/typescript.
  server: { fs: { allow: [".."] } },
});
