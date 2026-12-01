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
    let dragging = false;
    let lastX = 0;
    let lastY = 0;
    this.dom.addEventListener('pointerdown', (e) => {
      if (!this.active) return;
      dragging = true;
      lastX = e.clientX;
      lastY = e.clientY;
      this.dom.setPointerCapture(e.pointerId);
    });
    this.dom.addEventListener('pointermove', (e) => {
      if (!dragging || !this.active) return;
      const [hx, hy] = this.half();
      const dx = ((e.clientX - lastX) / this.width) * 2 * hx;
      const dy = ((e.clientY - lastY) / this.height) * 2 * hy;
      lastX = e.clientX;
      lastY = e.clientY;
      this.lon0 = ((((this.lon0 - dx + Math.PI) % (2 * Math.PI)) + 2 * Math.PI) % (2 * Math.PI)) - Math.PI;
      this.centerY += dy;
      this.clamp();
      this.onMove();
    });
    const stop = () => (dragging = false);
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

  /** Zooms about the middle of the view: factor > 1 moves in. */
  zoomBy(factor: number): void {
    this.zoom = Math.max(1, Math.min(24, this.zoom * factor));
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
