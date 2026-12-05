import { lazy, Suspense, useCallback, useState } from "react";
import { Creatives } from "./Creatives";
import { SESSION_KEY, SignIn } from "./SignIn";

// Loaded only in Clerk mode, so the stand-in build never fetches Clerk's code.
const ClerkApp = lazy(() => import("./ClerkApp"));

export type AppProps = {
  apiBaseUrl: string;
  authMode: string;
  clerkPublishableKey?: string;
};

function StandinApp({ apiBaseUrl }: { apiBaseUrl: string }) {
  const [token, setToken] = useState<string | null>(() =>
    sessionStorage.getItem(SESSION_KEY),
  );
  const signOut = useCallback(() => {
    sessionStorage.removeItem(SESSION_KEY);
    setToken(null);
  }, []);
  const tokenSource = useCallback(async () => token, [token]);
  if (!token) return <SignIn apiBaseUrl={apiBaseUrl} onSignIn={setToken} />;
  return (
    <Creatives
      apiBaseUrl={apiBaseUrl}
      token={tokenSource}
      onSignOut={signOut}
    />
  );
}

export function App({ apiBaseUrl, authMode, clerkPublishableKey }: AppProps) {
  if (authMode === "clerk") {
    if (!clerkPublishableKey)
      return <p role="alert">VITE_CLERK_PUBLISHABLE_KEY is not set.</p>;
    return (
      <Suspense fallback={<p>Loading…</p>}>
        <ClerkApp
          apiBaseUrl={apiBaseUrl}
          publishableKey={clerkPublishableKey}
        />
      </Suspense>
    );
  }
  return <StandinApp apiBaseUrl={apiBaseUrl} />;
}
