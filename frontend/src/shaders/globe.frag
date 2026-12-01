// Globe fragment shader. lon/lat is recomputed from the interpolated
// direction per fragment, so UVs never cross the antimeridian.

uniform vec3 uSun;        // unit vector toward the star, world space
uniform float uSunAmount; // 0 = evenly lit, 1 = full day/night
uniform vec3 uCameraPos;

varying vec3 vDir;
varying vec3 vWorld;

void main() {
  vec3 dir = normalize(vDir);
  vec2 ll = vec2(atan(dir.x, dir.z), asin(clamp(dir.y, -1.0, 1.0)));
  vec4 s = shade(ll, dir);
  vec3 color = s.rgb;

  float day = smoothstep(-0.15, 0.35, dot(dir, uSun));
  color *= mix(1.0, 0.22 + 0.78 * day, uSunAmount);

  vec3 view = normalize(uCameraPos - vWorld);
  // A little glint on open water, and a thin atmosphere toward the limb.
  vec3 halfway = normalize(view + uSun);
  color += s.a * uSunAmount * 0.25 * pow(max(dot(dir, halfway), 0.0), 60.0);
  float rim = pow(1.0 - max(dot(dir, view), 0.0), 3.0);
  color = mix(color, vec3(0.55, 0.72, 0.95), 0.35 * rim);

  gl_FragColor = vec4(color, 1.0);
}
