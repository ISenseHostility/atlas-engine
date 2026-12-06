// Small things several commands share: names for files, and numbers in words.

/** A seed as the start of a file name, as the server names its downloads. */
export function fileStem(seed) {
  let stem = String(seed ?? '').replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '');
  if (stem === '') stem = 'world';
  return stem.slice(0, 40);
}

/** Letters without their accents, in lower case: how names are compared. */
export const plain = (text) => String(text).normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().trim();

/** A name as part of a file name: "Ysá Môr" → "ysa-mor". */
export function slug(text, fallback = 'unnamed') {
  const s = plain(text).replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 48);
  return s === '' ? fallback : s;
}

export function formatBytes(n) {
  if (n < 1000) return `${n} B`;
  if (n < 1e6) return `${(n / 1e3).toFixed(n < 1e4 ? 1 : 0)} kB`;
  if (n < 1e9) return `${(n / 1e6).toFixed(n < 1e7 ? 1 : 0)} MB`;
  return `${(n / 1e9).toFixed(2)} GB`;
}

export function formatSeconds(ms) {
  const s = ms / 1000;
  if (s < 10) return `${s.toFixed(1)} s`;
  if (s < 90) return `${Math.round(s)} s`;
  return `${Math.floor(s / 60)} min ${Math.round(s % 60)} s`;
}

/** 1234567 → "1,234,567". */
export const formatCount = (n) => Math.round(n).toLocaleString('en-US');

/** Lines of words in columns, each as wide as its longest word. */
export function table(rows) {
  const widths = [];
  for (const row of rows) row.forEach((cell, i) => (widths[i] = Math.max(widths[i] ?? 0, String(cell).length)));
  return rows.map((row) => row.map((cell, i) => (i === row.length - 1 ? String(cell) : String(cell).padEnd(widths[i]))).join('  ').trimEnd()).join('\n');
}
