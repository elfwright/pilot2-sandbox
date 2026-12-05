import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { App } from "./App";
import { Creatives } from "./Creatives";
import { SESSION_KEY } from "./SignIn";

const API = "http://api.example.test";

type Call = { method: string; url: string; auth: string | null; body: unknown };
type Reply = { status: number; body?: unknown };

let calls: Call[];

function serve(handler: (call: Call) => Reply | Promise<Reply>) {
  calls = [];
  globalThis.fetch = jest.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const headers = (init?.headers ?? {}) as Record<string, string>;
      const call: Call = {
        method: init?.method ?? "GET",
        url: String(input),
        auth: headers["Authorization"] ?? null,
        body: init?.body ? JSON.parse(String(init.body)) : undefined,
      };
      calls.push(call);
      const { status, body } = await handler(call);
      return { status, ok: status < 300, json: async () => body } as Response;
    },
  ) as typeof fetch;
}

const banner = {
  id: "00000000-0000-4000-8000-000000000001",
  name: "Spring launch banner",
  status: "tagged",
  tag: "display-banner",
  created_at: "2030-01-01T00:00:00Z",
};

beforeEach(() => sessionStorage.clear());

test("signs in with the stand-in login and lists the organization's creatives", async () => {
  serve((c) => {
    if (c.url === `${API}/v1/session`) {
      const { password } = c.body as { password: string };
      return password === "right-password"
        ? {
            status: 200,
            body: {
              token: "session-token",
              expires_at: "2030-01-01T08:00:00Z",
            },
          }
        : { status: 401, body: { error: "wrong username or password" } };
    }
    return { status: 200, body: [banner] };
  });
  render(<App apiBaseUrl={API} authMode="standin" />);

  fireEvent.change(screen.getByLabelText("Username"), {
    target: { value: "qa-tester@example.test" },
  });
  fireEvent.change(screen.getByLabelText("Password"), {
    target: { value: "wrong" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(await screen.findByRole("alert")).toHaveProperty(
    "textContent",
    "Wrong username or password.",
  );

  fireEvent.change(screen.getByLabelText("Password"), {
    target: { value: "right-password" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  expect(await screen.findByText("Spring launch banner")).toBeTruthy();
  expect(screen.getByText("tagged")).toBeTruthy();
  expect(screen.getByText("display-banner")).toBeTruthy();
  expect(sessionStorage.getItem(SESSION_KEY)).toBe("session-token");
  expect(calls.at(-1)).toMatchObject({
    method: "GET",
    url: `${API}/v1/creatives`,
    auth: "Bearer session-token",
  });
});

test("adds a creative, which appears as pending, and signs out", async () => {
  sessionStorage.setItem(SESSION_KEY, "session-token");
  serve((c) =>
    c.method === "POST"
      ? {
          status: 201,
          body: {
            ...banner,
            id: "00000000-0000-4000-8000-000000000002",
            status: "pending",
            tag: undefined,
          },
        }
      : { status: 200, body: [] },
  );
  render(<App apiBaseUrl={API} authMode="standin" />);
  expect(await screen.findByText("No creatives yet.")).toBeTruthy();

  fireEvent.change(screen.getByLabelText("Creative name"), {
    target: { value: "  Spring launch banner " },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add" }));

  expect(await screen.findByText("pending")).toBeTruthy();
  expect(calls.at(-1)).toMatchObject({
    method: "POST",
    url: `${API}/v1/creatives`,
    auth: "Bearer session-token",
    body: { name: "Spring launch banner" },
  });

  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
  expect(screen.getByRole("form", { name: "Sign in" })).toBeTruthy();
  expect(sessionStorage.getItem(SESSION_KEY)).toBeNull();
});

test("an expired session returns to sign-in", async () => {
  sessionStorage.setItem(SESSION_KEY, "expired-token");
  serve(() => ({ status: 401, body: { error: "unauthorized" } }));
  render(<App apiBaseUrl={API} authMode="standin" />);
  await waitFor(() =>
    expect(screen.getByRole("form", { name: "Sign in" })).toBeTruthy(),
  );
  expect(sessionStorage.getItem(SESSION_KEY)).toBeNull();
});

test("Clerk mode without a publishable key says so", () => {
  render(<App apiBaseUrl={API} authMode="clerk" />);
  expect(screen.getByRole("alert").textContent).toContain(
    "VITE_CLERK_PUBLISHABLE_KEY",
  );
});

const pendingBanner = { ...banner, status: "pending", tag: undefined };

function renderCreatives() {
  render(
    <Creatives
      apiBaseUrl={API}
      token={async () => "session-token"}
      onSignOut={() => {}}
      refreshMs={10}
    />,
  );
}

function alerts() {
  return screen.queryAllByRole("alert").map((a) => a.textContent);
}

test("a successful refresh clears the alert a failed refresh left", async () => {
  let lists = 0;
  serve(() => {
    lists += 1;
    if (lists === 1) return { status: 200, body: [pendingBanner] };
    if (lists === 2) return { status: 500, body: { error: "unavailable" } };
    return { status: 200, body: [banner] };
  });
  renderCreatives();

  expect(await screen.findByText("tagged")).toBeTruthy();
  expect(screen.getByText("display-banner")).toBeTruthy();
  expect(alerts()).not.toContain("Loading creatives failed.");
});

test("a refresh that fails after a later one returned the list leaves no alert", async () => {
  let lists = 0;
  let failSecond = () => {};
  serve(() => {
    lists += 1;
    if (lists === 1) return { status: 200, body: [pendingBanner] };
    if (lists === 2)
      return new Promise<Reply>((resolve) => {
        failSecond = () =>
          resolve({ status: 500, body: { error: "unavailable" } });
      });
    return { status: 200, body: [banner] };
  });
  renderCreatives();

  // The third list returns the creative as tagged while the second waits.
  expect(await screen.findByText("tagged")).toBeTruthy();
  expect(lists).toBeGreaterThanOrEqual(3);
  await act(async () => {
    failSecond();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });

  expect(screen.getByText("tagged")).toBeTruthy();
  expect(alerts()).not.toContain("Loading creatives failed.");
});

test("a refresh, failed or not, leaves a failed add's alert", async () => {
  let posted = false;
  let refreshFailed = false;
  serve((c) => {
    if (c.method === "POST") {
      posted = true;
      return { status: 500, body: { error: "unavailable" } };
    }
    if (!posted) return { status: 200, body: [pendingBanner] };
    if (!refreshFailed) {
      refreshFailed = true;
      return { status: 500, body: { error: "unavailable" } };
    }
    return { status: 200, body: [banner] };
  });
  renderCreatives();
  expect(await screen.findByText("pending")).toBeTruthy();

  fireEvent.change(screen.getByLabelText("Creative name"), {
    target: { value: "Summer sale banner" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add" }));

  expect(await screen.findByText("tagged")).toBeTruthy();
  expect(refreshFailed).toBe(true);
  expect(alerts()).toEqual(["Adding the creative failed."]);
});

test("submitting the form clears both alerts", async () => {
  let posts = 0;
  serve((c) => {
    if (c.method === "POST") {
      posts += 1;
      return posts === 1
        ? { status: 500, body: { error: "unavailable" } }
        : {
            status: 201,
            body: {
              ...pendingBanner,
              id: "00000000-0000-4000-8000-000000000002",
              name: "Summer sale banner",
            },
          };
    }
    return posts === 0
      ? { status: 200, body: [pendingBanner] }
      : { status: 500, body: { error: "unavailable" } };
  });
  // Stable props, so the rerender below changes refreshMs and nothing else.
  const token = async () => "session-token";
  const onSignOut = () => {};
  const page = (refreshMs: number) => (
    <Creatives
      apiBaseUrl={API}
      token={token}
      onSignOut={onSignOut}
      refreshMs={refreshMs}
    />
  );
  function submit() {
    fireEvent.change(screen.getByLabelText("Creative name"), {
      target: { value: "Summer sale banner" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
  }
  const { rerender } = render(page(10));
  expect(await screen.findByText("pending")).toBeTruthy();

  submit();
  await waitFor(() =>
    expect(alerts()).toEqual([
      "Adding the creative failed.",
      "Loading creatives failed.",
    ]),
  );

  // Stop the refreshes, so only submitting can clear the alerts.
  rerender(page(0));
  submit();
  expect(await screen.findByText("Summer sale banner")).toBeTruthy();
  expect(alerts()).toEqual([]);
});

test("an add that returns after the token changed keeps the new token's list", async () => {
  const orgA = { ...banner, name: "Org A creative" };
  const orgB = {
    ...banner,
    id: "00000000-0000-4000-8000-000000000003",
    name: "Org B creative",
  };
  let releasePost = () => {};
  let releaseB = () => {};
  serve((c) => {
    if (c.method === "POST")
      return new Promise<Reply>((resolve) => {
        releasePost = () =>
          resolve({
            status: 201,
            body: {
              ...pendingBanner,
              id: "00000000-0000-4000-8000-000000000002",
              name: "New A creative",
            },
          });
      });
    if (c.auth === "Bearer token-a") return { status: 200, body: [orgA] };
    return new Promise<Reply>((resolve) => {
      releaseB = () => resolve({ status: 200, body: [orgB] });
    });
  });
  const tokenA = async () => "token-a";
  const tokenB = async () => "token-b";
  const onSignOut = () => {};
  const page = (token: () => Promise<string>) => (
    <Creatives
      apiBaseUrl={API}
      token={token}
      onSignOut={onSignOut}
      refreshMs={0}
    />
  );
  const names = () =>
    screen
      .queryAllByRole("row")
      .slice(1)
      .map((r) => r.firstChild?.textContent);
  const { rerender } = render(page(tokenA));
  expect(await screen.findByText("Org A creative")).toBeTruthy();

  fireEvent.change(screen.getByLabelText("Creative name"), {
    target: { value: "New A creative" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add" }));
  await waitFor(() => expect(calls.at(-1)?.method).toBe("POST"));

  rerender(page(tokenB));
  await waitFor(() => expect(calls.at(-1)?.auth).toBe("Bearer token-b"));
  await act(async () => {
    releasePost();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
  expect(screen.getByLabelText("Creative name")).toHaveProperty("value", "");
  await act(async () => {
    releaseB();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });

  await waitFor(() => expect(names()).toEqual(["Org B creative"]));
});

test("the first load shows Loading… while it is in flight", async () => {
  let release = () => {};
  serve(
    () =>
      new Promise<Reply>((resolve) => {
        release = () => resolve({ status: 200, body: [banner] });
      }),
  );
  renderCreatives();
  await waitFor(() => expect(calls).toHaveLength(1));

  expect(screen.getByText("Loading…")).toBeTruthy();
  expect(alerts()).toEqual([]);
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();

  await act(async () => {
    release();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
});

test("a failed first load offers Try again, which lists the creatives", async () => {
  let lists = 0;
  serve(() => {
    lists += 1;
    return lists === 1
      ? { status: 500, body: { error: "unavailable" } }
      : { status: 200, body: [banner] };
  });
  renderCreatives();

  const retry = await screen.findByRole("button", { name: "Try again" });
  expect(alerts()).toEqual(["Loading creatives failed."]);
  expect(screen.queryByText("Loading…")).toBeNull();

  fireEvent.click(retry);

  expect(await screen.findByText("Spring launch banner")).toBeTruthy();
  expect(alerts()).toEqual([]);
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
});

test("a failed retry keeps the alert and the button", async () => {
  serve(() => ({ status: 500, body: { error: "unavailable" } }));
  renderCreatives();

  fireEvent.click(await screen.findByRole("button", { name: "Try again" }));
  await waitFor(() => expect(calls).toHaveLength(2));
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });

  expect(alerts()).toEqual(["Loading creatives failed."]);
  expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
});

test("a retry from Try again shows Loading… until it fails", async () => {
  let lists = 0;
  let fail = () => {};
  serve(() => {
    lists += 1;
    if (lists === 1) return { status: 500, body: { error: "unavailable" } };
    return new Promise<Reply>((resolve) => {
      fail = () => resolve({ status: 500, body: { error: "unavailable" } });
    });
  });
  renderCreatives();

  fireEvent.click(await screen.findByRole("button", { name: "Try again" }));
  await waitFor(() => expect(calls).toHaveLength(2));

  expect(screen.getByText("Loading…")).toBeTruthy();
  expect(alerts()).toEqual([]);
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();

  await act(async () => fail());

  expect(await screen.findByRole("button", { name: "Try again" })).toBeTruthy();
  expect(alerts()).toEqual(["Loading creatives failed."]);
  expect(screen.queryByText("Loading…")).toBeNull();
});

test("a failed add after a failed first load keeps Try again", async () => {
  serve(() => ({ status: 500, body: { error: "unavailable" } }));
  renderCreatives();
  expect(await screen.findByRole("button", { name: "Try again" })).toBeTruthy();

  fireEvent.change(screen.getByLabelText("Creative name"), {
    target: { value: "Summer sale banner" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add" }));

  await waitFor(() =>
    expect(alerts()).toEqual([
      "Adding the creative failed.",
      "Loading creatives failed.",
    ]),
  );
  expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  expect(screen.queryByText("Loading…")).toBeNull();
});
