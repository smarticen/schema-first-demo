export async function api(path, body, method = body ? "POST" : "GET") {
  const response = await fetch("/v1/" + path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const value = JSON.parse((await response.text()) || "{}");
  if (response.status === 401) window.dispatchEvent(new Event("expired"));
  if (!response.ok) throw Error(value.message || "请求失败");
  return value;
}
async function list(path, key, id) {
  const params = new URLSearchParams({ page_size: 50 });
  if (id) params.set("space_id", id);
  const rows = [];
  do {
    const value = await api(path + "?" + params);
    rows.push(...(value[key] || []));
    if (!value.next_page_token) break;
    params.set("page_token", value.next_page_token);
  } while (true);
  return rows;
}
export async function load(id) {
  const spaces = await list("spaces", "spaces");
  if (!spaces.some((space) => space.id === id))
    return { spaces, empty: !spaces.length };
  const roster = await api("spaces/" + id + "/members");
  const manage = ["admin", "owner"].includes(roster.role);
  const [pages, sources, schemas, history, library] = await Promise.all([
    list("wiki-pages", "wiki_pages", id),
    manage ? list("sources", "sources", id) : [],
    list("meta-schemas", "meta_schemas", id),
    api("spaces/" + id + "/refresh-runs"),
    api("spaces/" + id + "/library"),
  ]);
  return {
    spaces,
    role: roster.role,
    members: roster.members || [],
    manage,
    canEdit: roster.role !== "viewer",
    id,
    pages: pages.map((page) => ({
      ...page,
      typeId:
        sources.find((source) => page.page_key === "sources/" + source.id)
          ?.config?.schema_id ||
        schemas.find((entry) =>
          page.page_key.startsWith(entry.schema_key + "/"),
        )?.id ||
        "pages",
    })),
    sources,
    schemas: schemas.map((schema) => ({ ...schema, name: schema.title })),
    libraryDocs: library.items || [],
    runs: history.runs || [],
  };
}
export function image(file) {
  return new Promise((resolve, reject) => {
    if (!file?.size) return resolve("");
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = reject;
    reader.readAsDataURL(file);
  });
}
export const stamp = (time) =>
  time?.seconds
    ? new Date(time.seconds * 1000).toLocaleString("zh-CN", { hour12: false })
    : "";
