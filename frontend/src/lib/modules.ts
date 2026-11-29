export interface ModuleInfo {
  title: string;
  scope: string[];
}

// Menus whose data does not exist yet. Scope mirrors docs/FEATURES.md.
export const MODULES: Record<string, ModuleInfo> = {
};
