// Globe vertex shader: lon/lat from the vertex direction, elevation sampled
// and used to displace the vertex (exaggerated: real relief is invisible at
// globe scale).

uniform sampler2D uElev;
uniform float uSeaLevel;
uniform float uExaggeration;
uniform float uRadius; // the planet's radius in metres

varying vec3 vDir;
varying vec3 vWorld;

const float PI_V = 3.141592653589793;

void main() {
  vec3 dir = normalize(position);
  vDir = dir;
  float lon = atan(dir.x, dir.z);
  float lat = asin(clamp(dir.y, -1.0, 1.0));
  vec2 uv = vec2(lon / (2.0 * PI_V) + 0.5, 0.5 - lat / PI_V);
  float h = max(texture2D(uElev, uv).r - uSeaLevel, 0.0) * uExaggeration / uRadius;
  vec4 world = modelMatrix * vec4(dir * (1.0 + h), 1.0);
  vWorld = world.xyz;
  gl_Position = projectionMatrix * viewMatrix * world;
}
