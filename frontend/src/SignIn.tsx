import { useState, type FormEvent } from "react";
import { sessionApi, statusOf } from "./api";

export const SESSION_KEY = "sandbox.session";

/** The stand-in login: a username and password checked by the backend. */
export function SignIn({
  apiBaseUrl,
  onSignIn,
}: {
  apiBaseUrl: string;
  onSignIn: (token: string) => void;
}) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const session = await sessionApi(apiBaseUrl).createSession({
        sessionRequest: { username, password },
      });
      sessionStorage.setItem(SESSION_KEY, session.token);
      onSignIn(session.token);
    } catch (err) {
      setError(
        statusOf(err) === 401
          ? "Wrong username or password."
          : "Sign-in failed. Try again.",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="card">
      <h1>Sign in</h1>
      <form onSubmit={submit} aria-label="Sign in">
        <label>
          Username
          <input
            name="username"
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            required
          />
        </label>
        <label>
          Password
          <input
            name="password"
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
        </label>
        <button type="submit" disabled={busy}>
          Sign in
        </button>
        {error && <p role="alert">{error}</p>}
      </form>
    </main>
  );
}
