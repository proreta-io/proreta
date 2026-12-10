// A members-only status page is served by the renderer, outside the app. It sends a visitor to
// /login?next=/status/<slug>; the target waits here so it also survives an OAuth sign-in, which
// returns to the app's home page.
const KEY = "proreta.statusReturn";
const TARGET = /^\/status\/[a-z0-9][a-z0-9-]{2,62}$/;

/** Remembers a status page path from the sign-in's `next` parameter; anything else is ignored. */
export function rememberStatusReturn(next: string | null): void {
  if (next && TARGET.test(next)) sessionStorage.setItem(KEY, next);
}

/** The remembered status page path, once. */
export function takeStatusReturn(): string | null {
  const v = sessionStorage.getItem(KEY);
  sessionStorage.removeItem(KEY);
  return v && TARGET.test(v) ? v : null;
}
