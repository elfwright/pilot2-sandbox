import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./styles.css";

// Vite inlines these at build time.
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App
      apiBaseUrl={import.meta.env.VITE_API_BASE_URL ?? "http://localhost:8082"}
      authMode={import.meta.env.VITE_AUTH_MODE ?? "standin"}
      clerkPublishableKey={import.meta.env.VITE_CLERK_PUBLISHABLE_KEY}
    />
  </StrictMode>,
);
