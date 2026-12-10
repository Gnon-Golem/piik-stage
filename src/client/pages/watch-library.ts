const bv = /^BV[0-9a-zA-Z]{10}$/;
const pgc = /^(ep|ss)[1-9]\d{0,14}$/;
export function watchInput(raw: string) {
  const text = raw.trim();
  if (bv.test(text) || pgc.test(text)) return { id: text, page: 1 };
  const url = new URL(text);
  if (
    url.protocol !== "https:" ||
    url.username ||
    url.password ||
    url.hostname === "b23.tv"
  )
    throw Error();
  if (
    !["www.bilibili.com", "m.bilibili.com", "bilibili.com"].includes(
      url.hostname,
    )
  )
    return { direct: url.href, page: 1 };
  const id = /^\/(?:bangumi\/play|(video))\/([^/]+)\/?$/.exec(url.pathname);
  const page = Number(url.searchParams.get("p") ?? 1);
  if (
    !id ||
    !(id[1] ? bv : pgc).test(id[2]) ||
    !Number.isInteger(page) ||
    page < 1
  )
    throw Error();
  return { id: id[2], page };
}
export type Episode = { url: string; title: string; duration: number };
export type Catalog = { title: string; cover: string; episodes: Episode[] };
export type Account = { credential: string };
export async function biliAPI<T>(
  path: string,
  body: object,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch("/api/stage/bilibili" + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal,
  });
  if (!response.ok) throw Error(String(response.status));
  return response.json() as Promise<T>;
}
export function clock(seconds: number) {
  const value = Math.max(0, Math.floor(seconds));
  return Math.floor(value / 60) + ":" + String(value % 60).padStart(2, "0");
}
