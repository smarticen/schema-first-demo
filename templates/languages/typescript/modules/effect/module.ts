export type Lookup = (key: string) => Promise<string | undefined>;

export async function label(key: string, lookup: Lookup): Promise<string> {
  const value = await lookup(key);
  return value?.trim() || key;
}
