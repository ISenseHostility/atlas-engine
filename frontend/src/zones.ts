// Counting what a category layer covers, kept free of rendering so it can be tested.

interface Categories {
  width: number;
  height: number;
  bytes?: Uint8Array;
}

interface Heights {
  width: number;
  height: number;
  values?: Float32Array;
}

/**
 * The share of the land each category id covers, in percent of all land.
 * Both layers are equirectangular, so a row counts for less toward the poles.
 * Land is where the height reaches sea level.
 */
export function landShares(categories: Categories, heights: Heights, seaLevel: number): Map<number, number> {
  const shares = new Map<number, number>();
  const { bytes } = categories;
  const { values } = heights;
  if (!bytes || !values) return shares;
  // A few hundred thousand samples are plenty for a percentage.
  const step = Math.max(1, Math.floor(categories.width / 1024));
  let land = 0;
  for (let y = 0; y < categories.height; y += step) {
    const weight = Math.cos(((y + 0.5) / categories.height - 0.5) * Math.PI);
    const hy = Math.min(heights.height - 1, Math.floor(((y + 0.5) / categories.height) * heights.height));
    for (let x = 0; x < categories.width; x += step) {
      const hx = Math.min(heights.width - 1, Math.floor(((x + 0.5) / categories.width) * heights.width));
      if (values[hy * heights.width + hx] < seaLevel) continue;
      const id = bytes[y * categories.width + x];
      shares.set(id, (shares.get(id) ?? 0) + weight);
      land += weight;
    }
  }
  for (const [id, weight] of shares) shares.set(id, (100 * weight) / land);
  return shares;
}
