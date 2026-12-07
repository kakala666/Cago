/** Whether a proxy URL names a user, who needs a password. */
export function hasUser(proxy: string): boolean {
  try {
    return new URL(proxy).username !== "";
  } catch {
    return false;
  }
}
