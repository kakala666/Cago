/**
 * Whether two proxy URLs are the same account, which one password is for:
 * the same host (in any case), port and username, as cagod decides when a
 * save keeps the stored password.
 */
export function sameAccount(a: string, b: string): boolean {
  const account = (proxy: string) => {
    try {
      const u = new URL(proxy);
      return `${u.username}@${u.hostname.toLowerCase()}:${u.port}`;
    } catch {
      return undefined;
    }
  };
  const x = account(a);
  return x !== undefined && x === account(b);
}

/** Whether a proxy URL names a user, who needs a password. */
export function hasUser(proxy: string): boolean {
  try {
    return new URL(proxy).username !== "";
  } catch {
    return false;
  }
}
