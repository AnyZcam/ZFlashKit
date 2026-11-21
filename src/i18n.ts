// The app's messages, in the language it shows. The catalogs are the JSON
// files of locales/, from which `mygo generate` writes locales.ts.
import { direction, isMyGo, locale, onLocaleChange } from "mygo-runtime";
import { useSyncExternalStore } from "react";
import { messages } from "./locales";

/** The messages, each a function that says it in the language of the moment. */
export const t = messages;

function subscribe(fn: () => void) {
  return isMyGo() ? onLocaleChange(fn) : () => {};
}

/**
 * The language the app shows, such as "zh-Hans". A component that calls it
 * draws again when the language changes, and so says its messages anew.
 */
export function useLocale(): string {
  const tag = useSyncExternalStore(subscribe, () => (isMyGo() ? locale() : "en"));
  document.documentElement.lang = tag;
  document.documentElement.dir = isMyGo() ? direction() : "ltr";
  return tag;
}
