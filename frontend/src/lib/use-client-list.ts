"use client";

import { useCallback, useMemo, useState } from "react";

interface Options<T> {
  /** Text a row can be found by (name, ID, notes ...). */
  searchText: (row: T) => string;
  pageSize?: number;
  sorters?: Record<string, (a: T, b: T) => number>;
  defaultSort?: string;
}

export interface ClientList<T> {
  rows: T[];
  total: number;
  page: number;
  pageSize: number;
  search: string;
  sort: string;
  setPage: (n: number) => void;
  setPageSize: (n: number) => void;
  setSearch: (s: string) => void;
  setSort: (s: string) => void;
  /** Applies one extra predicate (a filter chosen in the UI). */
  setFilter: (predicate: ((row: T) => boolean) | null) => void;
  reset: () => void;
  dirty: boolean;
}

/** Search, filter, sort and page a list that is already in memory (a few hundred rows at most). */
export function useClientList<T>(all: T[], { searchText, pageSize: initialSize = 25, sorters = {}, defaultSort = "" }: Options<T>): ClientList<T> {
  const [search, setSearchState] = useState("");
  const [sort, setSortState] = useState(defaultSort);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSizeState] = useState(initialSize);
  const [filter, setFilterState] = useState<{ fn: ((row: T) => boolean) | null }>({ fn: null });

  const matched = useMemo(() => {
    const term = search.trim().toLowerCase();
    let list = all.filter((r) => (!term || searchText(r).toLowerCase().includes(term)) && (!filter.fn || filter.fn(r)));
    const cmp = sorters[sort];
    if (cmp) list = [...list].sort(cmp);
    return list;
  }, [all, search, sort, filter, searchText, sorters]);

  const pages = Math.max(1, Math.ceil(matched.length / pageSize));
  const current = Math.min(page, pages);

  const setSearch = useCallback((s: string) => { setSearchState(s); setPage(1); }, []);
  const setSort = useCallback((s: string) => { setSortState(s); setPage(1); }, []);
  const setFilter = useCallback((fn: ((row: T) => boolean) | null) => { setFilterState({ fn }); setPage(1); }, []);
  const setPageSize = useCallback((n: number) => { setPageSizeState(n); setPage(1); }, []);
  const reset = useCallback(() => { setSearchState(""); setSortState(defaultSort); setFilterState({ fn: null }); setPage(1); }, [defaultSort]);

  return {
    rows: matched.slice((current - 1) * pageSize, current * pageSize),
    total: matched.length, page: current, pageSize, search, sort,
    setPage, setPageSize, setSearch, setSort, setFilter, reset,
    dirty: search !== "" || sort !== defaultSort || filter.fn !== null,
  };
}
