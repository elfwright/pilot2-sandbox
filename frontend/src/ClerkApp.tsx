import {
  ClerkProvider,
  OrganizationSwitcher,
  Show,
  SignIn,
  useAuth,
} from "@clerk/react";
import { useCallback } from "react";
import { Creatives } from "./Creatives";

function SignedInPage({ apiBaseUrl }: { apiBaseUrl: string }) {
  const { getToken, signOut } = useAuth();
  const token = useCallback(() => getToken(), [getToken]);
  const leave = useCallback(() => void signOut(), [signOut]);
  return (
    <Creatives
      apiBaseUrl={apiBaseUrl}
      token={token}
      onSignOut={leave}
      extra={<OrganizationSwitcher hidePersonal />}
    />
  );
}

/** Clerk mode: Clerk's sign-in, and its session token as the API's bearer token. */
export default function ClerkApp({
  apiBaseUrl,
  publishableKey,
}: {
  apiBaseUrl: string;
  publishableKey: string;
}) {
  return (
    <ClerkProvider publishableKey={publishableKey}>
      <Show when="signed-out">
        <main className="card">
          <SignIn routing="hash" />
        </main>
      </Show>
      <Show when="signed-in">
        <SignedInPage apiBaseUrl={apiBaseUrl} />
      </Show>
    </ClerkProvider>
  );
}
