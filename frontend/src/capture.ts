import type { ShownLabel } from './overlays/labels';

/**
 * A PNG of the picture as it stands, with the names on it. The canvas is
 * copied before this returns, so call it right after a frame was rendered:
 * a WebGL canvas only holds its picture until the browser next paints.
 */
export function capturePicture(canvas: HTMLCanvasElement, labels: ShownLabel[]): Promise<Blob> {
  const shot = document.createElement('canvas');
  shot.width = canvas.width;
  shot.height = canvas.height;
  const ctx = shot.getContext('2d');
  if (!ctx) return Promise.reject(new Error('This browser cannot save the picture.'));
  ctx.drawImage(canvas, 0, 0);
  drawNames(ctx, labels, canvas.width / Math.max(canvas.clientWidth, 1));
  return new Promise((resolve, reject) => {
    shot.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('Could not write the picture.'))), 'image/png');
  });
}

/**
 * Draws the names over a copy of the picture. They are page text laid over
 * the canvas: each is redrawn as it is styled there. scale is how many
 * pixels of the copy a pixel of the page is.
 */
export function drawNames(ctx: CanvasRenderingContext2D, labels: ShownLabel[], scale: number): void {
  ctx.save();
  ctx.textAlign = 'left';
  ctx.textBaseline = 'top';
  for (const { node, x, y, glyphs } of labels) {
    const style = getComputedStyle(node);
    const size = parseFloat(style.fontSize) || 12;
    const line = parseFloat(style.lineHeight) || size * 1.25;
    const spacing = parseFloat(style.letterSpacing) || 0;
    const text = style.textTransform === 'uppercase' ? (node.textContent ?? '').toUpperCase() : (node.textContent ?? '');
    ctx.font = `${style.fontStyle} ${style.fontWeight} ${size * scale}px ${style.fontFamily}`;
    if ('letterSpacing' in ctx) (ctx as CanvasRenderingContext2D & { letterSpacing: string }).letterSpacing = `${spacing * scale}px`;
    ctx.globalAlpha = Number(style.opacity) || 1;
    ctx.fillStyle = style.color;
    // The same dark halo the page gives the text; twice, to make it as dense.
    ctx.shadowColor = '#05080d';
    ctx.shadowBlur = 3 * scale;
    if (glyphs) {
      // A name that runs along a line: each letter where it stands, turned as it is turned there.
      if ('letterSpacing' in ctx) (ctx as CanvasRenderingContext2D & { letterSpacing: string }).letterSpacing = '0px';
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      for (const g of glyphs) {
        ctx.save();
        ctx.translate(g.x * scale, g.y * scale);
        ctx.rotate(g.angle);
        ctx.fillText(g.text, 0, 0);
        ctx.fillText(g.text, 0, 0);
        ctx.restore();
      }
      ctx.textAlign = 'left';
      ctx.textBaseline = 'top';
      continue;
    }
    const left = x * scale;
    const top = (y + (line - size) / 2) * scale;
    ctx.fillText(text, left, top);
    ctx.fillText(text, left, top);
  }
  ctx.restore();
}
