import { useSyncExternalStore } from "react";
import type { ExtensionContext } from "@wailscord/api";
import type { DebugSettings } from "./types";
import { readSettings } from "./util";

export interface SettingsStore {
  get(): DebugSettings;
  subscribe(fn: () => void): () => void;
  dispose(): void;
}

export function createSettingsStore(ctx: ExtensionContext): SettingsStore {
  let current = readSettings(ctx.settings.get());
  const listeners = new Set<() => void>();
  const unsubscribe = ctx.settings.onChange((raw) => {
    current = readSettings(raw);
    for (const fn of listeners) fn();
  });
  return {
    get: () => current,
    subscribe: (fn) => {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    dispose: () => {
      unsubscribe();
      listeners.clear();
    },
  };
}

export function useSettings(store: SettingsStore): DebugSettings {
  return useSyncExternalStore(store.subscribe, store.get);
}
