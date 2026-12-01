import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import { BACKGROUND, globeMaterial, type Uniforms } from '../shading';

/** A soft glow just outside the limb: the far half of a slightly larger shell. */
function halo(): THREE.Mesh {
  const material = new THREE.ShaderMaterial({
    side: THREE.BackSide,
    transparent: true,
    depthWrite: false,
    blending: THREE.AdditiveBlending,
    vertexShader: `
      varying vec3 vNormal;
      varying vec3 vView;
      void main() {
        vec4 mv = modelViewMatrix * vec4(position, 1.0);
        vNormal = normalize(normalMatrix * normal);
        vView = mv.xyz;
        gl_Position = projectionMatrix * mv;
      }`,
    fragmentShader: `
      varying vec3 vNormal;
      varying vec3 vView;
      void main() {
        // 1 where the shell passes behind the planet's edge, 0 at its own edge.
        float f = clamp(dot(normalize(vNormal), normalize(vView)) / 0.36, 0.0, 1.0);
        gl_FragColor = vec4(vec3(0.20, 0.40, 0.85) * pow(f, 3.0) * 0.32, 1.0);
      }`,
  });
  const mesh = new THREE.Mesh(new THREE.SphereGeometry(1.07, 96, 48), material);
  mesh.frustumCulled = false;
  return mesh;
}

/** The 3D view: an icosphere displaced by the elevation texture. */
export class Globe {
  readonly scene = new THREE.Scene();
  readonly camera = new THREE.PerspectiveCamera(38, 1, 0.01, 50);
  readonly overlays = new THREE.Group();
  readonly controls: OrbitControls;
  /** Solar declination in radians, set from the season; tilts the day side. */
  declination = 0;
  private raycaster = new THREE.Raycaster();
  /** Camera distance the zoom buttons are easing toward, if any. */
  private zoomTarget: number | null = null;

  constructor(dom: HTMLElement, private uniforms: Uniforms) {
    this.scene.background = new THREE.Color(BACKGROUND);
    const mesh = new THREE.Mesh(new THREE.IcosahedronGeometry(1, 96), globeMaterial(uniforms));
    mesh.frustumCulled = false; // vertices are displaced in the shader
    this.scene.add(mesh, halo(), this.overlays);
    this.camera.position.set(0.9, 0.9, 2.9).setLength(this.fitDistance());
    this.controls = new OrbitControls(this.camera, dom);
    this.controls.enableDamping = true;
    this.controls.enablePan = false;
    this.controls.minDistance = 1.25;
    this.controls.maxDistance = 8;
    this.controls.rotateSpeed = 0.55;
    // Dragging or scrolling takes over from a zoom button's glide.
    this.controls.addEventListener('start', () => (this.zoomTarget = null));
  }

  /** Camera distance at which the whole planet fits the view, with a margin. */
  private fitDistance(): number {
    const half = (this.camera.fov * Math.PI) / 360;
    return 1.16 / Math.sin(Math.atan(Math.tan(half) * Math.min(1, this.camera.aspect)));
  }

  private width = 1;
  private height = 1;
  private scratch = new THREE.Vector3();

  /**
   * Where a point on the planet is on screen, in canvas pixels, or null on
   * the far side. lon/lat in radians; lift raises the point off the surface.
   * Reads the camera as it stood at the last render.
   */
  screen(lon: number, lat: number, lift: number): [number, number] | null {
    const c = Math.cos(lat);
    const v = this.scratch.set(c * Math.sin(lon), Math.sin(lat), c * Math.cos(lon));
    // Past the horizon of a unit sphere as seen from the camera.
    if (v.dot(this.camera.position) < 1) return null;
    v.multiplyScalar(1 + lift).project(this.camera);
    return [(v.x * 0.5 + 0.5) * this.width, (0.5 - v.y * 0.5) * this.height];
  }

  /** How large the planet is drawn at the middle of the view, in pixels per degree. */
  pixelsPerDegree(): number {
    const focal = this.height / 2 / Math.tan((this.camera.fov * Math.PI) / 360);
    return ((focal / Math.max(this.camera.position.length() - 1, 0.05)) * Math.PI) / 180;
  }

  resize(width: number, height: number): void {
    this.width = width;
    this.height = height;
    const before = this.fitDistance();
    this.camera.aspect = width / height;
    this.camera.updateProjectionMatrix();
    // Keep the planet the same apparent size when the window changes shape.
    this.camera.position.multiplyScalar(this.fitDistance() / before);
  }

  /** Moves the camera closer (factor < 1) or further away, gliding there. */
  zoomBy(factor: number): void {
    const from = this.zoomTarget ?? this.camera.position.length();
    this.zoomTarget = THREE.MathUtils.clamp(from * factor, this.controls.minDistance, this.controls.maxDistance);
  }

  /** Back to the opening view: whole planet, seen from the north-east. */
  reset(): void {
    this.zoomTarget = null;
    this.camera.position.set(0.9, 0.9, 2.9).setLength(this.fitDistance());
  }

  /**
   * lon/lat under a point given in normalised device coordinates, or null off
   * the planet. lift(lon, lat) is the relief there as a fraction of the radius.
   */
  pick(ndc: THREE.Vector2, lift: (lon: number, lat: number) => number): [number, number] | null {
    this.raycaster.setFromCamera(ndc, this.camera);
    const sphere = new THREE.Sphere(new THREE.Vector3(), 1);
    const hit = new THREE.Vector3();
    if (!this.raycaster.ray.intersectSphere(sphere, hit)) return null;
    const lonLat = (): [number, number] => {
      const dir = hit.clone().normalize();
      return [Math.atan2(dir.x, dir.z), Math.asin(THREE.MathUtils.clamp(dir.y, -1, 1))];
    };
    // Mountains stand off the sphere: aim again at the height found there.
    const first = lonLat();
    sphere.radius = 1 + lift(first[0], first[1]);
    return this.raycaster.ray.intersectSphere(sphere, hit) ? lonLat() : first;
  }

  render(renderer: THREE.WebGLRenderer): void {
    if (this.zoomTarget !== null) {
      const now = this.camera.position.length();
      const next = now + (this.zoomTarget - now) * 0.22;
      const done = Math.abs(this.zoomTarget - next) < 0.002;
      this.camera.position.setLength(done ? this.zoomTarget : next);
      if (done) this.zoomTarget = null;
    }
    this.controls.update();
    this.uniforms.uCameraPos.value.copy(this.camera.position);
    // The star sits up and to the left of the viewer, raised or lowered by
    // the season's declination.
    const sun = this.uniforms.uSun.value as THREE.Vector3;
    sun.copy(this.camera.position).setY(0).normalize().applyAxisAngle(new THREE.Vector3(0, 1, 0), -0.75);
    sun.multiplyScalar(Math.cos(this.declination)).setY(Math.sin(this.declination)).normalize();
    renderer.render(this.scene, this.camera);
  }
}
