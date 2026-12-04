/** An element of the page, by its id. */
export const el = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

/** Hands the browser a file to save. */
export function download(url: string, name?: string): void {
  const a = document.createElement('a');
  a.href = url;
  if (name) a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
}
