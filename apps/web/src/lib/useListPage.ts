import { useEffect, useState } from "react";
import { api } from "@/lib/api";

type PageInfo = { page: number; pageSize: number; total: number };

export function useListPage<T, K extends string>(path: string, key: K, owner: string | null = "", active = true) {
  const [page, setPage] = useState(1);
  const [revision, setRevision] = useState(0);
  const [result, setResult] = useState<{ owner: string; revision: number; pages: number; page: number; items: T[] }>();
  const [failure, setFailure] = useState<{ owner: string; page: number; revision: number; message: string }>();

  useEffect(() => {
    if (!active || owner === null) return;
    const controller = new AbortController();
    async function load(owner: string) {
      try {
        const response = await api<PageInfo & Record<K, T[]>>(`${path}?page=${page}`, { signal: controller.signal });
        if (controller.signal.aborted) return;
        const pages = Math.max(1, Math.ceil(response.total / response.pageSize));
        if (page > pages) {
          setPage(pages);
          return;
        }
        setFailure(undefined);
        setResult({ owner, revision, pages, page, items: response[key] });
      } catch (error) {
        if (!controller.signal.aborted) {
          setFailure({ owner, page, revision, message: error instanceof Error ? error.message : "Ошибка загрузки" });
        }
      }
    }
    void load(owner);
    return () => controller.abort();
  }, [path, key, owner, active, page, revision]);

  const current = result?.owner === owner && result.page === page && result.revision === revision;
  return {
    items: current ? result.items : null,
    error: failure?.owner === owner && failure.page === page && failure.revision === revision ? failure.message : "",
    page,
    pages: result?.owner === owner ? result.pages : 1,
    setPage,
    refresh: (first = false) => {
      if (first) setPage(1);
      setRevision((value) => value + 1);
    },
  };
}
