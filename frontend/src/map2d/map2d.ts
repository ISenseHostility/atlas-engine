import * as THREE from 'three';
import { mapMaterial, type Uniforms } from '../shading';
import { extent, project, PROJECTION_ID, unproject, type Projection } from './projections';

/** The 2D view: a full-screen quad whose shader inverse-projects each pixel. */
export class Map2D {
  readonly overlays = new THREE.Group();
  projection: Projection = 'equirect';
  /** Central meridian in radians: dragging sideways spins the planet under the map. */
  lon0 = 0;
  private centerY = 0;
  private zoom = 1;
  private width = 1;
  private height = 1;
  private quad = new THREE.Scene();
  private overlayScene = new THREE.Scene();
  private camera = new THREE.OrthographicCamera(-1, 1, 1, -1, -10, 10);
  /** Called when the central meridian changes, so overlays can re-project. */
  onMove: () => void = () => undefined;

  constructor(private dom: HTMLElement, private uniforms: Uniforms) {
    const mesh = new THREE.Mesh(new THREE.PlaneGeometry(2, 2), mapMaterial(uniforms));
    mesh.frustumCulled = false;
    this.quad.add(mesh);
    this.overlayScene.add(this.overlays);
    this.listen();
  }

  /** Half the visible size in map-plane units. */
  private half(): [number, number] {
    const [hw, hh] = extent(this.projection);
    const aspect = this.width / this.height;
    const halfY = (Math.max(hh, hw / aspect) * 1.03) / this.zoom;
    return [halfY * aspect, halfY];
  }

  private listen(): void {
    // Every pointer that is down: one drags the map, two pinch it.
    const down = new Map<number, { x: number; y: number }>();
    // Where the fingers were at the last move: their midpoint and how far apart they are.
    let lastX = 0;
    let lastY = 0;
    let lastSpread = 0;
    const measure = () => {
      const points = [...down.values()];
      lastX = points.reduce((sum, p) => sum + p.x, 0) / points.length;
      lastY = points.reduce((sum, p) => sum + p.y, 0) / points.length;
      lastSpread = points.length > 1 ? Math.hypot(points[0].x - points[1].x, points[0].y - points[1].y) : 0;
    };
    this.dom.addEventListener('pointerdown', (e) => {
      if (!this.active) return;
      down.set(e.pointerId, { x: e.clientX, y: e.clientY });
      measure();
      this.dom.setPointerCapture(e.pointerId);
    });
    this.dom.addEventListener('pointermove', (e) => {
      const point = down.get(e.pointerId);
      if (!point || !this.active) return;
      point.x = e.clientX;
      point.y = e.clientY;
      const fromX = lastX;
      const fromY = lastY;
      const fromSpread = lastSpread;
      measure();
      if (fromSpread > 0 && lastSpread > 0) {
        const box = this.dom.getBoundingClientRect();
        this.zoomAt(lastSpread / fromSpread, lastX - box.left, lastY - box.top);
      }
      const [hx, hy] = this.half();
      const dx = ((lastX - fromX) / this.width) * 2 * hx;
      const dy = ((lastY - fromY) / this.height) * 2 * hy;
      this.turn(-dx);
      this.centerY += dy;
      this.clamp();
      this.onMove();
    });
    const stop = (e: PointerEvent) => {
      // The fingers still down carry on from where they are, without a jump.
      if (down.delete(e.pointerId) && down.size) measure();
    };
    this.dom.addEventListener('pointerup', stop);
    this.dom.addEventListener('pointercancel', stop);
    this.dom.addEventListener(
      'wheel',
      (e) => {
        if (!this.active) return;
        e.preventDefault();
        this.zoom = Math.max(1, Math.min(24, this.zoom * Math.exp(-e.deltaY * 0.0015)));
        this.clamp();
      },
      { passive: false },
    );
  }

  /** Set by the app: the map only reacts to the pointer while it is the visible view. */
  active = false;

  private clamp(): void {
    const [, hh] = extent(this.projection);
    const limit = Math.max(0, hh * 1.03 - this.half()[1]);
    this.centerY = Math.max(-limit, Math.min(limit, this.centerY));
  }

  /** Spins the planet under the map by a number of radians, keeping the central meridian in −π…π. */
  private turn(by: number): void {
    this.lon0 = ((((this.lon0 + by + Math.PI) % (2 * Math.PI)) + 2 * Math.PI) % (2 * Math.PI)) - Math.PI;
  }

  /** Zooms about the middle of the view: factor > 1 moves in. */
  zoomBy(factor: number): void {
    this.zoom = Math.max(1, Math.min(24, this.zoom * factor));
    this.clamp();
  }

  /** Zooms about a point given in canvas pixels, so what is under it stays under it. */
  private zoomAt(factor: number, px: number, py: number): void {
    const nx = (px / this.width) * 2 - 1;
    const ny = 1 - (py / this.height) * 2;
    const [beforeX, beforeY] = this.half();
    this.zoom = Math.max(1, Math.min(24, this.zoom * factor));
    const [afterX, afterY] = this.half();
    this.turn(nx * (beforeX - afterX));
    this.centerY += ny * (beforeY - afterY);
    this.clamp();
  }

  /** Back to the whole world, centred on the prime meridian. */
  reset(): void {
    this.zoom = 1;
    this.centerY = 0;
    this.lon0 = 0;
    this.onMove();
  }

  /** lon/lat under a point given in canvas pixels, or null off the map. */
  pick(px: number, py: number): [number, number] | null {
    const [hx, hy] = this.half();
    const x = ((px / this.width) * 2 - 1) * hx;
    const y = this.centerY + (1 - (py / this.height) * 2) * hy;
    const ll = unproject(this.projection, x, y);
    if (!ll) return null;
    const lon = ((((ll[0] + this.lon0 + Math.PI) % (2 * Math.PI)) + 2 * Math.PI) % (2 * Math.PI)) - Math.PI;
    return [lon, ll[1]];
  }

  /** Where a point on the planet is on screen, in canvas pixels. lon/lat in radians. */
  screen(lon: number, lat: number): [number, number] {
    const [hx, hy] = this.half();
    const rel = ((((lon - this.lon0 + Math.PI) % (2 * Math.PI)) + 2 * Math.PI) % (2 * Math.PI)) - Math.PI;
    const [x, y] = project(this.projection, rel, lat);
    return [((x / hx) * 0.5 + 0.5) * this.width, (0.5 - ((y - this.centerY) / hy) * 0.5) * this.height];
  }

  /** How large the planet is drawn, in pixels per degree of latitude. */
  pixelsPerDegree(): number {
    return ((this.height / (2 * this.half()[1])) * Math.PI) / 180;
  }

  setProjection(p: Projection): void {
    this.projection = p;
    this.clamp();
    this.onMove();
  }

  resize(width: number, height: number): void {
    this.width = width;
    this.height = height;
    this.clamp();
  }

  render(renderer: THREE.WebGLRenderer): void {
    const [hx, hy] = this.half();
    this.uniforms.uViewCenter.value.set(0, this.centerY);
    this.uniforms.uViewHalf.value.set(hx, hy);
    this.uniforms.uLon0.value = this.lon0;
    this.uniforms.uProjection.value = PROJECTION_ID[this.projection];
    this.camera.left = -hx;
    this.camera.right = hx;
    this.camera.top = this.centerY + hy;
    this.camera.bottom = this.centerY - hy;
    this.camera.updateProjectionMatrix();
    renderer.autoClear = true;
    renderer.render(this.quad, this.camera);
    renderer.autoClear = false;
    renderer.render(this.overlayScene, this.camera);
    renderer.autoClear = true;
  }
}
