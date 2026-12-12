import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import { BACKGROUND, globeMaterial, type Uniforms } from '../shading';

/** A soft glow just outside the limb: the far half of a slightly larger shell. */
function halo(uniforms: Uniforms): THREE.Mesh {
  const material = new THREE.ShaderMaterial({
    // The same star as the planet's shader: with a night side, the glow belongs to the day.
    uniforms: { uSun: uniforms.uSun, uNight: uniforms.uNight },
    side: THREE.BackSide,
    transparent: true,
    depthWrite: false,
    blending: THREE.AdditiveBlending,
    vertexShader: `
      varying vec3 vNormal;
      varying vec3 vView;
      varying vec3 vDir;
      void main() {
        vec4 mv = modelViewMatrix * vec4(position, 1.0);
        vDir = normalize(position);
        vNormal = normalize(normalMatrix * normal);
        vView = mv.xyz;
        gl_Position = projectionMatrix * mv;
      }`,
    fragmentShader: `
      uniform vec3 uSun;
      uniform float uNight;
      varying vec3 vNormal;
      varying vec3 vView;
      varying vec3 vDir;
      void main() {
        // 1 where the shell passes behind the planet's edge, 0 at its own edge.
        float f = clamp(dot(normalize(vNormal), normalize(vView)) / 0.36, 0.0, 1.0);
        float lit = mix(1.0, 0.1 + 0.9 * smoothstep(-0.25, 0.3, dot(normalize(vDir), uSun)), uNight);
        gl_FragColor = vec4(vec3(0.20, 0.40, 0.85) * pow(f, 3.0) * 0.32 * lit, 1.0);
      }`,
  });
  const mesh = new THREE.Mesh(new THREE.SphereGeometry(1.07, 96, 48), material);
  mesh.frustumCulled = false;
  return mesh;
}

/** A moon: a small grey ball lit by the planet's star, so its phase is the one the clock says. */
function moonBall(uniforms: Uniforms): THREE.Mesh {
  const material = new THREE.ShaderMaterial({
    uniforms: { uSun: uniforms.uSun, uShade: { value: 0 } },
    vertexShader: `
      varying vec3 vDir;
      void main() {
        vDir = normalize(position);
        gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
      }`,
    fragmentShader: `
      uniform vec3 uSun;
      uniform float uShade;
      varying vec3 vDir;
      void main() {
        vec3 n = normalize(vDir);
        float lit = smoothstep(-0.04, 0.18, dot(n, uSun));
        // A few broad dark seas, so the ball reads as a moon and not a bead.
        float seas = sin(n.x * 5.1 + 1.3) * sin(n.y * 4.3 - 0.7) * sin(n.z * 6.2 + 2.1);
        vec3 ground = vec3(0.80, 0.78, 0.73) * (0.86 + 0.14 * smoothstep(-0.25, 0.35, seas));
        vec3 color = mix(vec3(0.035, 0.04, 0.055), ground, lit);
        // In the planet's shadow only the red of its sunsets reaches the moon.
        color = mix(color, vec3(0.62, 0.19, 0.10) * (0.3 + 0.7 * lit) * ground, uShade);
        gl_FragColor = vec4(color, 1.0);
      }`,
  });
  const mesh = new THREE.Mesh(new THREE.SphereGeometry(1, 32, 20), material);
  mesh.visible = false;
  return mesh;
}

/** A moon as the globe draws it: the place it stands over in radians, how far out and how large, in radii of the planet. */
export interface SkyMoon {
  lon: number;
  lat: number;
  distance: number;
  radius: number;
  /** How deep it stands in the planet's shadow, 0 to 1; left out for a moon clear of it. */
  shade?: number;
}

/** The 3D view: an icosphere displaced by the elevation texture. */
export class Globe {
  readonly scene = new THREE.Scene();
  readonly camera = new THREE.PerspectiveCamera(38, 1, 0.01, 50);
  readonly overlays = new THREE.Group();
  readonly controls: OrbitControls;
  /** Solar declination in radians, set from the season; tilts the day side. */
  declination = 0;
  /** With a night side the star stands further round, so the edge of the day runs through the view. */
  night = false;
  /** The longitude the star stands over, in radians, when a clock sets it; null lets it follow the view. */
  sunLon: number | null = null;
  private raycaster = new THREE.Raycaster();
  /** Camera distance the zoom buttons are easing toward, if any. */
  private zoomTarget: number | null = null;
  /** A glide to a place, if one is under way: from where, how far, and since when. */
  private flight: { lon: number; lat: number; dLon: number; dLat: number; from: number; to: number; hop: number; start: number; ms: number } | null = null;

  constructor(dom: HTMLElement, private uniforms: Uniforms) {
    this.scene.background = new THREE.Color(BACKGROUND);
    const mesh = new THREE.Mesh(new THREE.IcosahedronGeometry(1, 96), globeMaterial(uniforms));
    mesh.frustumCulled = false; // vertices are displaced in the shader
    this.scene.add(mesh, halo(uniforms), this.overlays);
    this.camera.position.set(0.9, 0.9, 2.9).setLength(this.fitDistance());
    this.controls = new OrbitControls(this.camera, dom);
    this.controls.enableDamping = true;
    this.controls.enablePan = false;
    this.controls.minDistance = 1.25;
    this.controls.maxDistance = 8;
    this.controls.rotateSpeed = 0.55;
    // Dragging or scrolling takes over from a zoom button's glide.
    this.controls.addEventListener('start', () => {
      this.zoomTarget = null;
      this.flight = null;
    });
  }

  private moons: THREE.Mesh[] = [];

  /** Puts the moons in the sky, each over the place it stands above; an empty list takes them away. */
  setMoons(list: SkyMoon[]): void {
    while (this.moons.length < list.length) {
      const ball = moonBall(this.uniforms);
      this.moons.push(ball);
      this.scene.add(ball);
    }
    this.moons.forEach((ball, k) => {
      const m = list[k];
      ball.visible = !!m;
      if (!m) return;
      const c = Math.cos(m.lat);
      ball.position.set(c * Math.sin(m.lon), Math.sin(m.lat), c * Math.cos(m.lon)).multiplyScalar(m.distance);
      ball.scale.setScalar(m.radius);
      (ball.material as THREE.ShaderMaterial).uniforms.uShade.value = m.shade ?? 0;
    });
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
    this.flight = null;
    const from = this.zoomTarget ?? this.camera.position.length();
    this.zoomTarget = THREE.MathUtils.clamp(from * factor, this.controls.minDistance, this.controls.maxDistance);
  }

  /**
   * Turns the planet until a place faces the viewer, gliding there. lon/lat
   * in radians. With pixelsPerDegree the camera also moves in or out until
   * the planet is drawn at that scale, though never further out than the
   * whole planet needs.
   */
  flyTo(lon: number, lat: number, pixelsPerDegree?: number): void {
    const p = this.camera.position;
    const from = p.length();
    const lon0 = Math.atan2(p.x, p.z);
    const lat0 = Math.asin(THREE.MathUtils.clamp(p.y / from, -1, 1));
    // Straight over a pole the camera has no "up" left.
    const lat1 = THREE.MathUtils.clamp(lat, -1.45, 1.45);
    let dLon = lon - lon0;
    dLon -= 2 * Math.PI * Math.round(dLon / (2 * Math.PI)); // the short way round
    let to = from;
    if (pixelsPerDegree) {
      const focal = this.height / 2 / Math.tan((this.camera.fov * Math.PI) / 360);
      to = THREE.MathUtils.clamp(1 + (focal * Math.PI) / 180 / pixelsPerDegree, this.controls.minDistance, Math.min(this.controls.maxDistance, this.fitDistance()));
    }
    const turn = Math.hypot(dLon * Math.cos((lat0 + lat1) / 2), lat1 - lat0);
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
    this.zoomTarget = null;
    this.flight = {
      lon: lon0,
      lat: lat0,
      dLon,
      dLat: lat1 - lat0,
      from,
      to,
      // A long way round is flown from higher up.
      hop: 0.5 * Math.min(1, turn / Math.PI),
      start: performance.now(),
      ms: still ? 0 : 650 + 550 * Math.min(1, turn / Math.PI),
    };
  }

  /**
   * Where the camera stands: the place it is over, in radians, and how far
   * out it is against the distance the whole planet fits at.
   */
  cameraNow(): { lon: number; lat: number; zoom: number } {
    const p = this.camera.position;
    const length = p.length();
    return { lon: Math.atan2(p.x, p.z), lat: Math.asin(THREE.MathUtils.clamp(p.y / length, -1, 1)), zoom: length / this.fitDistance() };
  }

  /** Puts the camera over a place, so far out, at once: what cameraNow reports. */
  setCamera(lon: number, lat: number, zoom: number): void {
    this.flight = null;
    this.zoomTarget = null;
    const at = THREE.MathUtils.clamp(lat, -1.45, 1.45);
    const length = THREE.MathUtils.clamp(zoom * this.fitDistance(), this.controls.minDistance, this.controls.maxDistance);
    this.camera.position.set(Math.sin(lon) * Math.cos(at), Math.sin(at), Math.cos(lon) * Math.cos(at)).multiplyScalar(length);
    this.controls.update();
  }

  /** Back to the opening view: whole planet, seen from the north-east. */
  reset(): void {
    this.flight = null;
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
    if (this.flight) {
      const f = this.flight;
      const t = f.ms > 0 ? Math.min(1, (performance.now() - f.start) / f.ms) : 1;
      const e = t * t * (3 - 2 * t);
      const lon = f.lon + f.dLon * e;
      const lat = f.lat + f.dLat * e;
      const d = Math.min(this.controls.maxDistance, f.from + (f.to - f.from) * e + f.hop * Math.sin(Math.PI * e));
      this.camera.position.set(d * Math.cos(lat) * Math.sin(lon), d * Math.sin(lat), d * Math.cos(lat) * Math.cos(lon));
      if (t >= 1) this.flight = null;
    }
    this.controls.update();
    this.uniforms.uCameraPos.value.copy(this.camera.position);
    // The star sits up and to the left of the viewer, raised or lowered by
    // the season's declination. With a night side it stands almost square to
    // the view, so turning the planet sweeps the edge of the day across it.
    const sun = this.uniforms.uSun.value as THREE.Vector3;
    if (this.sunLon !== null) sun.set(Math.sin(this.sunLon), 0, Math.cos(this.sunLon));
    else sun.copy(this.camera.position).setY(0).normalize().applyAxisAngle(new THREE.Vector3(0, 1, 0), this.night ? -1.3 : -0.75);
    sun.multiplyScalar(Math.cos(this.declination)).setY(Math.sin(this.declination)).normalize();
    renderer.render(this.scene, this.camera);
  }
}
