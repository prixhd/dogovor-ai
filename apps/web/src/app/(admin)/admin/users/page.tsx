"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Search } from "lucide-react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { Table, Td, Th } from "@/components/ui/Table";
import { useToast } from "@/components/ui/Toast";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { roleLabels, type Role } from "@/lib/roles";

type UserRow = { id: string; email: string; name: string; role: Role; blockedAt?: string; createdAt: string; documents: number; mfa: boolean };
type Page = { users: UserRow[]; total: number; page: number; pageSize: number };

const dateFmt = new Intl.DateTimeFormat("ru-RU", { day: "2-digit", month: "short", year: "numeric" });

export default function AdminUsersPage() {
  return (
    <SectionGuard section="users">
      <Users />
    </SectionGuard>
  );
}

function Users() {
  const { user: me } = useAuth();
  const toast = useToast();
  const [q, setQ] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [data, setData] = useState<Page | null>(null);
  const [confirm, setConfirm] = useState<UserRow | null>(null);
  const [resetting, setResetting] = useState<UserRow | null>(null);
  const request = useRef({ sequence: 0 });

  useEffect(() => {
    const h = setTimeout(() => {
      setQuery(q);
      setPage(1);
    }, 300);
    return () => clearTimeout(h);
  }, [q]);

  const load = useCallback(async () => {
    const seq = ++request.current.sequence;
    try {
      const result = await api<Page>(`/admin/users?q=${encodeURIComponent(query)}&page=${page}`);
      if (seq !== request.current.sequence) return;
      const pages = Math.max(1, Math.ceil(result.total / result.pageSize));
      if (page > pages) setPage(pages);
      else setData(result);
    } catch (e) {
      if (seq === request.current.sequence) toast(e instanceof Error ? e.message : "Ошибка", "error");
    }
  }, [query, page, toast]);
  useEffect(() => {
    const pending = request.current;
    void load();
    return () => { pending.sequence++; };
  }, [load]);

  const patch = async (u: UserRow, body: { role?: Role; blocked?: boolean }, ok: string) => {
    try {
      await api(`/admin/users/${u.id}`, { method: "PATCH", json: body });
      toast(ok, "success");
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Ошибка", "error");
    }
  };

  const resetMfa = async (u: UserRow) => {
    try {
      await api(`/admin/users/${u.id}/mfa-reset`, { method: "POST" });
      toast("2FA сброшена: при следующем входе в админку сотрудник подключит её заново", "success");
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Ошибка", "error");
    }
  };

  const pages = data ? Math.max(1, Math.ceil(data.total / data.pageSize)) : 1;
  return (
    <>
      <AdminPageHead title="Пользователи" crumb="Пользователи" actions={data && <span className="text-sm text-text-2">Всего: <b className="text-text">{data.total}</b></span>} />
      <div className="flex flex-col gap-4 px-5 py-6 sm:px-8">
        <div className="flex h-11 max-w-md items-center gap-2 rounded-xl border border-line px-3 focus-within:border-ai">
          <Search className="size-4 text-text-2" />
          <input aria-label="Поиск по почте или имени" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Почта или имя…" className="flex-1 bg-transparent text-sm outline-none" />
        </div>
        {!data ? (
          <Skeleton className="h-72 rounded-2xl" />
        ) : data.users.length === 0 ? (
          <p className="rounded-2xl border border-dashed border-line py-16 text-center text-text-2">Никого не нашли</p>
        ) : (
          <Table>
            <thead>
              <tr><Th>Почта</Th><Th className="hidden md:table-cell">Имя</Th><Th>Роль</Th><Th className="hidden sm:table-cell">Документов</Th><Th className="hidden lg:table-cell">Регистрация</Th><Th>2FA</Th><Th>Статус</Th></tr>
            </thead>
            <tbody>
              {data.users.map((u) => {
                const self = u.id === me?.id;
                return (
                  <tr key={u.id} className="hover:bg-surface-2/40">
                    <Td className="max-w-[220px] truncate font-medium">{u.email}{self && <span className="ml-2 text-xs font-normal text-text-2">это вы</span>}</Td>
                    <Td className="hidden text-text-2 md:table-cell">{u.name || "—"}</Td>
                    <Td>
                      <label className="sr-only" htmlFor={`role-${u.id}`}>Роль {u.email}</label>
                      <select
                        id={`role-${u.id}`}
                        value={u.role}
                        disabled={self}
                        onChange={(e) => patch(u, { role: e.target.value as Role }, `Роль изменена: ${roleLabels[e.target.value as Role]}`)}
                        className="h-9 rounded-lg border border-line bg-surface px-2 text-sm disabled:opacity-60"
                      >
                        {(Object.keys(roleLabels) as Role[]).map((r) => <option key={r} value={r}>{roleLabels[r]}</option>)}
                      </select>
                    </Td>
                    <Td className="hidden tabular-nums sm:table-cell">{u.documents}</Td>
                    <Td className="hidden whitespace-nowrap text-text-2 lg:table-cell">{dateFmt.format(new Date(u.createdAt))}</Td>
                    <Td>
                      {u.mfa ? (
                        <div className="flex items-center gap-2">
                          <Tag tone="green">включена</Tag>
                          {!self && <Button size="sm" variant="ghost" onClick={() => setResetting(u)} aria-label={`Сбросить 2FA ${u.email}`}>Сбросить</Button>}
                        </div>
                      ) : (
                        <span className="text-sm text-text-2">нет</span>
                      )}
                    </Td>
                    <Td>
                      {u.blockedAt ? (
                        <Button size="sm" variant="secondary" disabled={self} onClick={() => patch(u, { blocked: false }, "Пользователь разблокирован")}>Разблокировать</Button>
                      ) : (
                        <div className="flex items-center gap-2">
                          <Tag tone="green" className="hidden xl:inline-flex">активен</Tag>
                          <Button size="sm" variant="ghost" disabled={self} className="text-danger" onClick={() => setConfirm(u)}>Заблокировать</Button>
                        </div>
                      )}
                    </Td>
                  </tr>
                );
              })}
            </tbody>
          </Table>
        )}
        {pages > 1 && (
          <div className="flex items-center justify-center gap-3 text-sm">
            <Button size="sm" variant="secondary" disabled={page <= 1} onClick={() => setPage(page - 1)}>Назад</Button>
            <span>Страница {page} из {pages}</span>
            <Button size="sm" variant="secondary" disabled={page >= pages} onClick={() => setPage(page + 1)}>Дальше</Button>
          </div>
        )}
      </div>
      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title="Заблокировать пользователя?"
        footer={<><Button variant="ghost" onClick={() => setConfirm(null)}>Отмена</Button><Button variant="danger" onClick={() => { if (confirm) patch(confirm, { blocked: true }, "Пользователь заблокирован"); setConfirm(null); }}>Заблокировать</Button></>}
      >
        <p className="text-text-2">{confirm?.email} сразу выйдет из всех сессий и не сможет войти, пока вы его не разблокируете. Документы сохранятся.</p>
      </Modal>
      <Modal
        open={!!resetting}
        onClose={() => setResetting(null)}
        title="Сбросить двухфакторный вход?"
        footer={<><Button variant="ghost" onClick={() => setResetting(null)}>Отмена</Button><Button variant="danger" onClick={() => { if (resetting) resetMfa(resetting); setResetting(null); }}>Сбросить 2FA</Button></>}
      >
        <p className="text-text-2">Делайте это, только если у сотрудника нет ни телефона с приложением, ни резервных кодов и вы убедились, что просьба исходит от владельца аккаунта. {resetting?.email} выйдет из всех сессий и при следующем входе в админку подключит приложение заново.</p>
      </Modal>
    </>
  );
}
