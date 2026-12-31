// Adapt the application's existing driver or unit-of-work API at the call site.
export type Within<Tx> = <T>(work: (tx: Tx) => Promise<T>) => Promise<T>;

export function saveWithAudit<Tx, T>(
  within: Within<Tx>,
  save: (tx: Tx) => Promise<T>,
  audit: (tx: Tx, value: T) => Promise<void>,
): Promise<T> {
  return within(async (tx) => {
    const value = await save(tx);
    await audit(tx, value);
    return value;
  });
}
