import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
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
  // Set when a load fails and cleared when one succeeds or Try again starts
  // one. While no list has loaded it swaps "Loading…" for Try again and keeps
  // the load alert above it, so an add, which clears that alert, can neither
  // bring back an endless "Loading…" nor leave the button under the add's
  // alert alone.
  const [loadFailed, setLoadFailed] = useState(false);

  const failed = useCallback(
    (err: unknown, what: string, show: (message: string) => void) => {
      if (statusOf(err) === 401) onSignOut();
      else show(`${what} failed.`);
    },
    [onSignOut],
  );

  // Loads are numbered as they start. A load's outcome is dropped once a load
  // that started after it, or an add that returned after it started, has
  // settled: the refresh timer does not wait for the previous load, so a slow
  // one can settle after a newer one.
  const started = useRef(0);
  const settled = useRef(0);
  const load = useCallback(async () => {
    const id = ++started.current;
    try {
      const list = await api.listCreatives();
      if (id <= settled.current) return;
      settled.current = id;
      setCreatives(list);
      setLoadError(null);
      setLoadFailed(false);
    } catch (err) {
      if (id <= settled.current) return;
      settled.current = id;
      failed(err, "Loading creatives", (message) => {
        setLoadError(message);
        setLoadFailed(true);
      });
    }
  }, [api, failed]);

  // The api the page lists with now, so an add can tell whether the token or
  // base URL changed while its POST was in flight.
  const currentApi = useRef(api);
  useEffect(() => {
    currentApi.current = api;
  }, [api]);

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
    const posted = api;
    try {
      const created = await posted.createCreative({
        creativeInput: { name: name.trim() },
      });
      // A load already in flight may have been answered before this creative
      // existed, so its list would drop it. Loads made with an api that
      // replaced this one list another token's or base URL's creatives, so
      // they are kept and the creative is not added to them.
      if (posted === currentApi.current) {
        settled.current = started.current;
        setCreatives((list) => [created, ...(list ?? [])]);
      }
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
      {(loadError || (creatives === null && loadFailed)) && (
        <p role="alert">{loadError ?? "Loading creatives failed."}</p>
      )}
      {creatives === null ? (
        loadFailed ? (
          <button
            type="button"
            onClick={() => {
              // "Loading…" shows until the retry settles; a failed one
              // brings the alert and the button back.
              setLoadError(null);
              setLoadFailed(false);
              void load();
            }}
          >
            Try again
          </button>
        ) : (
          <p>Loading…</p>
        )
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
