// The Worker as Cloudflare runs it: the handler, with the real fetch,
// cache, clock and database.
import { handle, type Env } from "./handler";

declare const caches: { default: { match(key: string): Promise<Response | undefined>; put(key: string, response: Response): Promise<void> } };

interface Context {
  waitUntil(work: Promise<unknown>): void;
}

export default {
  fetch(request: Request, env: Env, context: Context): Promise<Response> {
    return handle(request, env, {
      fetch: (url, init) => fetch(url, init),
      cache: caches.default,
      now: () => new Date(),
      waitUntil: (work) => context.waitUntil(work),
    });
  },
};
