import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { creativesApi, statusOf, type Creative, type TokenSource } from "./api";

type Props = {
  apiBaseUrl: string;
  token: TokenSource;
  onSignOut: () => void;
  /** Shown beside the sign-out button, e.g. an organization picker. */
  extra?: ReactNode;
  /** How often the list refreshes while a creative is pending; 0 turns it off. */
  refreshMs?: number;
};

export function Creatives({
  apiBaseUrl,
  token,
  onSignOut,
  extra,
  refreshMs = 3000,
}: Props) {
  const api = useMemo(
    () => creativesApi(apiBaseUrl, token),
    [apiBaseUrl, token],
  );
  const [creatives, setCreatives] = useState<Creative[] | null>(null);
  const [name, setName] = useState("");
  // Kept apart so a refresh only ever touches its own alert: a successful
  // refresh clears "Loading creatives failed." and leaves a failed add's alert.
  const [loadError, setLoadError] = useState<string | null>(null);
  const [addError, setAddError] = useState<string | null>(null);

  const failed = useCallback(
    (err: unknown, what: string, show: (message: string) => void) => {
      if (statusOf(err) === 401) onSignOut();
      else show(`${what} failed.`);
    },
    [onSignOut],
  );

  const load = useCallback(async () => {
    try {
      setCreatives(await api.listCreatives());
      setLoadError(null);
    } catch (err) {
      failed(err, "Loading creatives", setLoadError);
    }
  }, [api, failed]);

  useEffect(() => {
    void load();
  }, [load]);

  const pending = creatives?.some((c) => c.status === "pending") ?? false;
  useEffect(() => {
    if (!pending || refreshMs <= 0) return;
    const timer = setInterval(() => void load(), refreshMs);
    return () => clearInterval(timer);
  }, [pending, refreshMs, load]);

  async function add(e: FormEvent) {
    e.preventDefault();
    setLoadError(null);
    setAddError(null);
    try {
      const created = await api.createCreative({
        creativeInput: { name: name.trim() },
      });
      setCreatives((list) => [created, ...(list ?? [])]);
      setName("");
    } catch (err) {
      failed(err, "Adding the creative", setAddError);
    }
  }

  return (
    <main className="card">
      <header>
        <h1>Creatives</h1>
        {extra}
        <button type="button" onClick={onSignOut}>
          Sign out
        </button>
      </header>
      <form onSubmit={add} aria-label="Add a creative">
        <input
          aria-label="Creative name"
          placeholder="Creative name"
          value={name}
          maxLength={200}
          onChange={(e) => setName(e.target.value)}
          required
        />
        <button type="submit" disabled={!name.trim()}>
          Add
        </button>
      </form>
      {addError && <p role="alert">{addError}</p>}
      {loadError && <p role="alert">{loadError}</p>}
      {creatives === null ? (
        <p>Loading…</p>
      ) : creatives.length === 0 ? (
        <p>No creatives yet.</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>Name</th>
              <th>Status</th>
              <th>Tag</th>
            </tr>
          </thead>
          <tbody>
            {creatives.map((c) => (
              <tr key={c.id}>
                <td>{c.name}</td>
                <td className={`status-${c.status}`} title={c.error}>
                  {c.status}
                </td>
                <td>{c.tag ?? "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </main>
  );
}
