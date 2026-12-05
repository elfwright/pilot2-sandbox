import {
  Configuration,
  CreativesApi,
  ResponseError,
  SessionApi,
} from "../../sdks/typescript";

export type { Creative } from "../../sdks/typescript";

export type TokenSource = () => Promise<string | null>;

function configuration(baseUrl: string, token?: TokenSource): Configuration {
  return new Configuration({
    basePath: baseUrl.replace(/\/$/, ""),
    // Looked up on each call, so tests can stand in for fetch.
    fetchApi: (input, init) => globalThis.fetch(input, init),
    accessToken: token ? async () => (await token()) ?? "" : undefined,
  });
}

export function creativesApi(
  baseUrl: string,
  token: TokenSource,
): CreativesApi {
  return new CreativesApi(configuration(baseUrl, token));
}

export function sessionApi(baseUrl: string): SessionApi {
  return new SessionApi(configuration(baseUrl));
}

/** The HTTP status of a failed API call, or undefined when the call never got an answer. */
export function statusOf(err: unknown): number | undefined {
  return err instanceof ResponseError ? err.response.status : undefined;
}
