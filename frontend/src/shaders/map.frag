// 2D map: a full-screen quad. The fragment shader inverse-projects the
// screen point to lon/lat, then calls the same shading chunk as the globe.
// Pan and zoom are uniforms.

uniform vec2 uViewCenter; // map-plane point at the middle of the screen
uniform vec2 uViewHalf;   // half the visible size, in map-plane units
uniform float uLon0;      // central meridian, radians
uniform int uProjection;  // 0 equirectangular, 1 Mollweide, 2 Robinson
uniform vec3 uBackground;

varying vec2 vNdc;

void main() {
  vec2 p = uViewCenter + vNdc * uViewHalf;
  vec2 ll;
  if (!inverseProject(uProjection, p, ll)) {
    gl_FragColor = vec4(uBackground, 1.0);
    return;
  }
  ll.x = mod(ll.x + uLon0 + PI, 2.0 * PI) - PI;
  vec3 dir = vec3(cos(ll.y) * sin(ll.x), sin(ll.y), cos(ll.y) * cos(ll.x));
  vec3 color = shade(ll, dir).rgb;
  // The flat map is evenly lit, unless the night side is asked for.
  if (uNight > 0.5) color = sunlight(color, lonLatToUV(ll), dir);
  gl_FragColor = vec4(color, 1.0);
}
