import { allNavSections, type NavItem } from "@/lib/roles";

export interface PermissionDef {
  key: string;
  label: string;
  group: string;
}

export interface MenuCard {
  href: string;
  name: string;
  /** Permissions that let a role open the menu; the others are actions inside it. */
  access: PermissionDef[];
  actions: PermissionDef[];
}

export interface SectionCards {
  title: string;
  menus: MenuCard[];
}

export interface MenuPermissionMap {
  sections: SectionCards[];
  /** Permissions no sidebar entry claims (for example the admin entry itself). */
  other: PermissionDef[];
}

/** Every permission belongs to exactly one sidebar entry: the first whose access list names it, else the first entry of the same catalog group. */
export function groupPermissionsByMenu(catalog: readonly PermissionDef[]): MenuPermissionMap {
  const items: Array<{ section: string; item: NavItem }> = allNavSections().flatMap((s) => s.items.filter((i) => i.anyOf && i.anyOf.length > 0).map((item) => ({ section: s.title, item })));
  const groupOf = new Map(catalog.map((p) => [p.key, p.group]));
  const owner = new Map<string, string>();

  for (const p of catalog) {
    const byAccess = items.find(({ item }) => item.anyOf!.includes(p.key));
    if (byAccess) {
      owner.set(p.key, byAccess.item.href);
      continue;
    }
    const byGroup = items.find(({ item }) => item.anyOf!.some((k) => groupOf.get(k) === p.group));
    if (byGroup) owner.set(p.key, byGroup.item.href);
  }

  const sections: SectionCards[] = [];
  for (const s of allNavSections()) {
    const menus: MenuCard[] = [];
    for (const item of s.items) {
      if (!item.anyOf) continue;
      const mine = catalog.filter((p) => owner.get(p.key) === item.href);
      if (mine.length === 0) continue;
      menus.push({ href: item.href, name: item.name, access: mine.filter((p) => item.anyOf!.includes(p.key)), actions: mine.filter((p) => !item.anyOf!.includes(p.key)) });
    }
    if (menus.length > 0) sections.push({ title: s.title, menus });
  }
  return { sections, other: catalog.filter((p) => !owner.has(p.key)) };
}
