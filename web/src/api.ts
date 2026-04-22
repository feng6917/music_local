export type Track = {
  id: number;
  relPath: string;
  title: string;
  artist: string;
  album: string;
  tag: string;
  durationMs: number;
  liked: boolean;
};

export type TracksResp = {
  items: Track[];
  total: number;
  page: number;
  limit: number;
};

export type Me = { id: number; username: string };

const jsonHeaders = { "Content-Type": "application/json" };

async function parseErr(r: Response): Promise<string> {
  try {
    const j = (await r.json()) as { error?: string };
    return j.error ?? r.statusText;
  } catch {
    return r.statusText;
  }
}

export async function apiGet<T>(path: string): Promise<T> {
  const r = await fetch(path, { credentials: "include" });
  if (!r.ok) throw new Error(await parseErr(r));
  try {
    return (await r.json()) as T;
  } catch {
    throw new Error("响应不是合法 JSON（请确认后端已启动、Vite 代理 /api 生效）");
  }
}

export async function apiPost<T>(path: string, body?: unknown): Promise<T> {
  const r = await fetch(path, {
    method: "POST",
    credentials: "include",
    headers: jsonHeaders,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (!r.ok) throw new Error(await parseErr(r));
  try {
    return (await r.json()) as T;
  } catch {
    throw new Error("响应不是合法 JSON");
  }
}

export async function apiDelete<T>(path: string): Promise<T> {
  const r = await fetch(path, { method: "DELETE", credentials: "include" });
  if (!r.ok) throw new Error(await parseErr(r));
  try {
    return (await r.json()) as T;
  } catch {
    throw new Error("响应不是合法 JSON");
  }
}

export function streamURL(trackId: number): string {
  return `/api/tracks/${trackId}/stream`;
}
