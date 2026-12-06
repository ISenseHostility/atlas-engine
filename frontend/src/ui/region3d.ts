import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import { gridIndices, meshHeights, meshSide, metreScale, modelPoint, rayGround, seenFrom, type Ground, type Vec3 } from '../relief3d';

/** How far the block reaches under the sea's level, in its widths: the sides it stands on. */
const BASE = 0.035;
/** A point that is not to be seen: far off every screen. */
const UNSEEN: [number, number] = [-1e6, -1e6];
const SKY = 0x090e15;

/**
 * The region as a relief model: a block of ground, the layer's picture laid
 * over it, turned and tilted with the pointer. It draws the ground only;
 * the names are the region view's, which asks here where each one stands.
 */
export class Region3D {
  readonly canvas: HTMLCanvasElement;
  /** Called when the view was turned, moved or zoomed. */
  onChange: (() => void) | null = null;
  private renderer: THREE.WebGLRenderer;
  private scene = new THREE.Scene();
  private camera = new THREE.PerspectiveCamera(36, 1, 0.01, 30);
  private controls: OrbitControls;
  private ground: Ground | null = null;
  private sizeKm = 1;
  private relief = 1;
  private side = 2;
  private metres: Float32Array = new Float32Array(0);
  private land: THREE.Mesh<THREE.BufferGeometry, THREE.MeshBasicMaterial>;
  private sides: THREE.Mesh<THREE.BufferGeometry, THREE.MeshBasicMaterial>;
  private rim: THREE.LineLoop<THREE.BufferGeometry, THREE.LineBasicMaterial>;
  private texture: THREE.CanvasTexture | null = null;
  private width = 1;
  private height = 1;
  private far = 1.6;
  private scratch = new THREE.Vector3();

  constructor() {
    this.renderer = new THREE.WebGLRenderer({ antialias: true, alpha: false });
    this.renderer.setClearColor(SKY);
    this.canvas = this.renderer.domElement;
    this.canvas.className = 'region-canvas region-3d';
    this.canvas.tabIndex = 0;
    this.canvas.setAttribute('aria-label', 'The region as a relief model: drag to turn it, scroll to come closer');
    this.land = new THREE.Mesh(new THREE.BufferGeometry(), new THREE.MeshBasicMaterial({ color: 0xffffff }));
    this.sides = new THREE.Mesh(new THREE.BufferGeometry(), new THREE.MeshBasicMaterial({ color: 0x1d1a16, side: THREE.DoubleSide }));
    this.rim = new THREE.LineLoop(new THREE.BufferGeometry(), new THREE.LineBasicMaterial({ color: 0x4a4335 }));
    this.land.frustumCulled = this.sides.frustumCulled = this.rim.frustumCulled = false;
    this.scene.add(this.land, this.sides, this.rim);

    this.controls = new OrbitControls(this.camera, this.canvas);
    this.controls.enableDamping = false;
    this.controls.screenSpacePanning = false;
    this.controls.zoomToCursor = true;
    this.controls.minDistance = 0.12;
    this.controls.maxDistance = 4;
    // Never from under the ground, and not quite along it.
    this.controls.maxPolarAngle = (86 * Math.PI) / 180;
    this.controls.rotateSpeed = 0.7;
    this.controls.addEventListener('change', () => {
      // What is looked at stays on the block, at the sea's level.
      const t = this.controls.target;
      const x = Math.max(-0.5, Math.min(0.5, t.x));
      const z = Math.max(-0.5, Math.min(0.5, t.z));
      if (x !== t.x || z !== t.z || t.y !== 0) {
        this.camera.position.x += x - t.x;
        this.camera.position.z += z - t.z;
        this.camera.position.y = Math.max(0.01, this.camera.position.y - t.y);
        t.set(x, 0, z);
        this.camera.lookAt(t);
      }
      this.onChange?.();
    });
    this.home();
  }

  /** True once a region's ground is in place. */
  get ready(): boolean {
    return this.ground !== null;
  }

  /** How much closer than the whole block in view: 1 from where the view starts. */
  get zoomed(): number {
    return Math.max(0.5, Math.min(12, this.far / this.controls.getDistance()));
  }

  /** Shapes the block from a region's surface. */
  setGround(ground: Ground, sizeKm: number, relief: number): void {
    this.ground = ground;
    this.sizeKm = sizeKm;
    this.relief = relief;
    const side = meshSide(ground.size);
    this.side = side;
    this.metres = meshHeights(ground, side);

    const n = side * side;
    const position = new Float32Array(n * 3);
    const uv = new Float32Array(n * 2);
    for (let j = 0; j < side; j++) {
      for (let i = 0; i < side; i++) {
        const k = j * side + i;
        position[3 * k] = i / (side - 1) - 0.5;
        position[3 * k + 2] = j / (side - 1) - 0.5;
        uv[2 * k] = i / (side - 1);
        uv[2 * k + 1] = 1 - j / (side - 1);
      }
    }
    const land = new THREE.BufferGeometry();
    land.setAttribute('position', new THREE.BufferAttribute(position, 3));
    land.setAttribute('uv', new THREE.BufferAttribute(uv, 2));
    land.setIndex(new THREE.BufferAttribute(gridIndices(side), 1));
    this.land.geometry.dispose();
    this.land.geometry = land;

    // The sides: a wall under each edge, down to the base. Two points to each point of the edge.
    const edge = this.edge();
    const wall = new Float32Array(edge.length * 6);
    const quads = new Uint32Array(edge.length * 6);
    edge.forEach((k, e) => {
      const next = (e + 1) % edge.length;
      wall[6 * e] = wall[6 * e + 3] = position[3 * k];
      wall[6 * e + 2] = wall[6 * e + 5] = position[3 * k + 2];
      wall[6 * e + 4] = -BASE;
      quads.set([2 * e, 2 * e + 1, 2 * next, 2 * next, 2 * e + 1, 2 * next + 1], 6 * e);
    });
    const sides = new THREE.BufferGeometry();
    sides.setAttribute('position', new THREE.BufferAttribute(wall, 3));
    sides.setIndex(new THREE.BufferAttribute(quads, 1));
    this.sides.geometry.dispose();
    this.sides.geometry = sides;
    const rim = new THREE.BufferGeometry();
    rim.setAttribute('position', new THREE.BufferAttribute(new Float32Array(edge.length * 3), 3));
    this.rim.geometry.dispose();
    this.rim.geometry = rim;
    this.lift();
    this.home();
  }

  /** The points of the mesh along its edge, once round. */
  private edge(): number[] {
    const s = this.side;
    const out: number[] = [];
    for (let i = 0; i < s - 1; i++) out.push(i);
    for (let j = 0; j < s - 1; j++) out.push(j * s + s - 1);
    for (let i = s - 1; i > 0; i--) out.push((s - 1) * s + i);
    for (let j = s - 1; j > 0; j--) out.push(j * s);
    return out;
  }

  /** Sets every point of the block to its height at the relief picked. */
  private lift(): void {
    const scale = this.scale;
    const land = this.land.geometry.getAttribute('position') as THREE.BufferAttribute;
    const at = land.array as Float32Array;
    for (let k = 0; k < this.metres.length; k++) at[3 * k + 1] = this.metres[k] * scale;
    land.needsUpdate = true;
    const wall = this.sides.geometry.getAttribute('position') as THREE.BufferAttribute;
    const rim = this.rim.geometry.getAttribute('position') as THREE.BufferAttribute;
    this.edge().forEach((k, e) => {
      const y = at[3 * k + 1];
      (wall.array as Float32Array)[6 * e + 1] = y;
      rim.setXYZ(e, at[3 * k], y, at[3 * k + 2]);
    });
    wall.needsUpdate = true;
    rim.needsUpdate = true;
  }

  private get scale(): number {
    return metreScale(this.sizeKm, this.relief);
  }

  /** How many times higher than true the ground is drawn. */
  setRelief(relief: number): void {
    if (relief === this.relief || !this.ground) return;
    this.relief = relief;
    this.lift();
  }

  /** Lays a picture of the region over the block; given again, the same canvas is read anew. */
  setDrape(picture: HTMLCanvasElement): void {
    if (this.texture?.image !== picture) {
      this.texture?.dispose();
      this.texture = new THREE.CanvasTexture(picture);
      this.texture.colorSpace = THREE.SRGBColorSpace;
      this.texture.anisotropy = this.renderer.capabilities.getMaxAnisotropy();
      this.land.material.map = this.texture;
      this.land.material.needsUpdate = true;
    }
    this.texture.needsUpdate = true;
  }

  resize(width: number, height: number, ratio: number): void {
    this.width = width;
    this.height = height;
    this.renderer.setPixelRatio(ratio);
    this.renderer.setSize(width, height, false);
    this.camera.aspect = width / height;
    this.camera.updateProjectionMatrix();
  }

  /** Back to where the view starts: the whole block, seen from the south at a slant. */
  home(): void {
    // On an upright screen the block is further off, to fit across it.
    this.far = 2.05 * Math.max(1, 1.3 / Math.max(0.3, this.camera.aspect));
    const tilt = (48 * Math.PI) / 180;
    this.controls.target.set(0, 0, 0);
    this.camera.position.set(0, this.far * Math.cos(tilt), this.far * Math.sin(tilt));
    this.camera.lookAt(0, 0, 0);
    this.controls.update();
    this.onChange?.();
  }

  /** Comes closer by a factor, or draws back by one under 1. */
  dolly(factor: number): void {
    if (factor > 1) this.controls.dollyIn(factor);
    else this.controls.dollyOut(1 / factor);
    this.controls.update();
  }

  /** Turns the view about what it looks at: round it, and over it. Radians. */
  orbit(round: number, over: number): void {
    this.controls.rotateLeft(round);
    this.controls.rotateUp(over);
    this.controls.update();
  }

  /** Turns the view to a raster position and comes close to it. */
  lookAt(px: number, py: number): void {
    if (!this.ground) return;
    const t = this.controls.target;
    const x = px / this.ground.size - 0.5;
    const z = py / this.ground.size - 0.5;
    const away = this.camera.position.clone().sub(t);
    if (away.length() > this.far / 3) away.setLength(this.far / 3);
    t.set(x, 0, z);
    this.camera.position.copy(t).add(away);
    this.controls.update();
    this.onChange?.();
  }

  render(): void {
    this.renderer.render(this.scene, this.camera);
  }

  /** Where a raster position is on the screen, on the ground; far off the screen when it is behind the eye or behind a hill. */
  toScreen(px: number, py: number): [number, number] {
    const g = this.ground;
    if (!g) return UNSEEN;
    const p = modelPoint(g, px, py, this.scale);
    const v = this.scratch.set(p[0], p[1], p[2]).project(this.camera);
    if (v.z < -1 || v.z > 1 || Math.abs(v.x) > 1.2 || Math.abs(v.y) > 1.2) return UNSEEN;
    const e = this.camera.position;
    if (!seenFrom(g, this.scale, [e.x, e.y, e.z], p)) return UNSEEN;
    return [((v.x + 1) / 2) * this.width, ((1 - v.y) / 2) * this.height];
  }

  /** The raster position under a point of the screen, null over the sky or the block's sides. */
  toRaster(sx: number, sy: number): [number, number] | null {
    const g = this.ground;
    if (!g) return null;
    const e = this.camera.position;
    const d = this.scratch.set((sx / this.width) * 2 - 1, 1 - (sy / this.height) * 2, 0.5).unproject(this.camera).sub(e).normalize();
    const dir: Vec3 = [d.x, d.y, d.z];
    return rayGround(g, this.scale, [e.x, e.y, e.z], dir);
  }
}
