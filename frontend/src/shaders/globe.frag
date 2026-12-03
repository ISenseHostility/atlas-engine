// Globe fragment shader. lon/lat is recomputed from the interpolated
// direction per fragment, so UVs never cross the antimeridian.

uniform vec3 uCameraPos;

varying vec3 vDir;
varying vec3 vWorld;

void main() {
  vec3 dir = normalize(vDir);
  vec2 ll = vec2(atan(dir.x, dir.z), asin(clamp(dir.y, -1.0, 1.0)));
  vec4 s = shade(ll, dir);
  vec3 color = s.rgb;

  float day = daylight(dir);
  color = sunlight(color, lonLatToUV(ll), dir);

  vec3 view = normalize(uCameraPos - vWorld);
  // A little glint on open water, and a thin atmosphere toward the limb. With
  // a night side, both belong to the day.
  vec3 halfway = normalize(view + uSun);
  color += s.a * mix(uSunAmount, 0.7 * day, uNight) * 0.25 * pow(max(dot(dir, halfway), 0.0), 60.0);
  float rim = pow(1.0 - max(dot(dir, view), 0.0), 3.0);
  color = mix(color, vec3(0.55, 0.72, 0.95), 0.35 * rim * mix(1.0, 0.12 + 0.88 * day, uNight));

  gl_FragColor = vec4(color, 1.0);
}
