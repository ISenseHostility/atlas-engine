// Shared colouring for the globe and the 2D map. The two views only differ
// in how a screen pixel finds its longitude and latitude; everything from
// there on is this chunk.

uniform sampler2D uElev;    // metres against the datum
uniform sampler2D uNormal;  // world-space terrain normal (server axes), RGB
uniform sampler2D uData;    // the selected scalar layer, in real units; with uSnow, a month's temperature
uniform sampler2D uCat;     // the selected category layer, id in R
uniform sampler2D uVec;     // the selected vector layer: east, north, speed
uniform sampler2D uMask;    // 0 land, 1 ocean, 2 lake
uniform sampler2D uPalette; // 256×1: colour per category id; alpha 0 = draw as open water
uniform sampler2D uBorder;  // the country layer: 0 water, 255 unclaimed land, else a country id
uniform sampler2D uLights;  // lamplight for the night side, 0 to 1 in R

uniform int uMode;          // 0 terrain, 1 biome, 2 temperature, 3 precipitation, 4 category, 5 flow, 6 sequential, 7 habitability, 8 population, 9 ice, 10 wealth, 11 shore
uniform float uHasNormal;
uniform float uHasMask;
uniform float uLandOnly;    // mode 1: 1 = the layer has ids over the sea too, which are not drawn
uniform float uSeaLevel;
uniform vec2 uRange;        // value range for modes 6, 8 and 9
uniform float uDataScale;   // half-year or month → year for precipitation
uniform float uRadius;      // the planet's radius in metres
uniform float uSnow;        // mode 0: 1 = draw the snow and sea ice of the month whose temperature is in uData
uniform float uShade;       // hillshade strength
uniform float uElevTexel;   // 1 / elevation texture width
uniform float uNormalExag;
uniform float uGraticule;
uniform float uHighlight;   // category id to outline, -1 for none
uniform float uBorders;     // 1 = draw country borders from uBorder
uniform float uSelected;    // country id in uBorder to outline, -1 for none
uniform vec3 uSun;          // unit vector toward the star, world space
uniform float uSunAmount;   // globe: 0 = evenly lit, 1 = full day and night
uniform float uNight;       // 1 = a dark night side with a sharp edge and the lights of the towns
uniform vec3 uEclipse;      // where a moon's shadow crosses the plane through the planet's centre that faces the star: world space, in radii
uniform vec2 uEclipseSize;  // the radius of that shadow's half shadow and of its full one, in radii; 0 with no eclipse
uniform float uCvd;         // 1 = the colour-blind safe ramps
uniform sampler2D uPatternAtlas; // 4 × 4 glyph tiles, white on clear (alpha)
uniform sampler2D uPatternMap;   // 256×1: glyph index + 1 per category id in R, 0 for none
uniform float uPatterns;    // 1 = lay the glyphs over category layers
uniform float uPatternScale; // glyph tiles per degree at the middle of the view
uniform float uClouds;      // 1 = draw clouds
uniform sampler2D uCloudRain; // rainfall, the year's or a month's, in real units
uniform float uCloudRainScale; // → mm per year
uniform sampler2D uCloudWind; // wind: east, north (scaled to ±1), speed
uniform float uCloudHasWind;
uniform float uCloudTime;   // seconds, for the drift

const float PI = 3.141592653589793;

vec2 lonLatToUV(vec2 ll) {
  return vec2(ll.x / (2.0 * PI) + 0.5, 0.5 - ll.y / PI);
}

vec3 ramp5(float t, vec3 a, vec3 b, vec3 c, vec3 d, vec3 e) {
  t = clamp(t, 0.0, 1.0) * 4.0;
  if (t < 1.0) return mix(a, b, t);
  if (t < 2.0) return mix(b, c, t - 1.0);
  if (t < 3.0) return mix(c, d, t - 2.0);
  return mix(d, e, t - 3.0);
}

// Hypsometric tints: h is metres above sea level.
vec3 landColor(float h) {
  vec3 c = mix(vec3(0.33, 0.50, 0.27), vec3(0.50, 0.60, 0.32), smoothstep(0.0, 300.0, h));
  c = mix(c, vec3(0.74, 0.70, 0.44), smoothstep(300.0, 900.0, h));
  c = mix(c, vec3(0.63, 0.51, 0.37), smoothstep(900.0, 1800.0, h));
  c = mix(c, vec3(0.52, 0.44, 0.40), smoothstep(1800.0, 3200.0, h));
  c = mix(c, vec3(0.86, 0.86, 0.86), smoothstep(3200.0, 4800.0, h));
  return mix(c, vec3(1.0), smoothstep(4800.0, 6500.0, h));
}

vec3 seaColor(float depth) {
  vec3 c = mix(vec3(0.47, 0.72, 0.86), vec3(0.27, 0.54, 0.79), smoothstep(0.0, 200.0, depth));
  c = mix(c, vec3(0.13, 0.33, 0.63), smoothstep(200.0, 2000.0, depth));
  c = mix(c, vec3(0.07, 0.20, 0.46), smoothstep(2000.0, 4500.0, depth));
  return mix(c, vec3(0.02, 0.06, 0.22), smoothstep(4500.0, 8000.0, depth));
}

vec3 temperatureColor(float t) {
  vec3 c;
  if (uCvd > 0.5) {
    c = ramp5((t + 40.0) / 80.0, vec3(0.165, 0.094, 0.424), vec3(0.184, 0.427, 0.710),
                 vec3(0.949, 0.941, 0.922), vec3(0.902, 0.627, 0.235), vec3(0.549, 0.176, 0.016));
  } else {
    c = ramp5((t + 40.0) / 80.0, vec3(0.27, 0.12, 0.52), vec3(0.24, 0.47, 0.82),
                 vec3(0.80, 0.92, 0.88), vec3(0.97, 0.83, 0.36), vec3(0.72, 0.13, 0.10));
  }
  return c;
}

vec3 precipitationColor(float mm) {
  vec3 c;
  if (uCvd > 0.5) {
    c = ramp5(sqrt(max(mm, 0.0) / 4000.0), vec3(1.0, 0.953, 0.769), vec3(0.780, 0.890, 0.706),
                 vec3(0.255, 0.714, 0.769), vec3(0.173, 0.498, 0.722), vec3(0.110, 0.153, 0.400));
  } else {
    c = ramp5(sqrt(max(mm, 0.0) / 4000.0), vec3(0.87, 0.74, 0.52), vec3(0.86, 0.84, 0.56),
                 vec3(0.45, 0.72, 0.45), vec3(0.13, 0.48, 0.60), vec3(0.20, 0.12, 0.50));
  }
  return c;
}

vec3 sequentialColor(float t) {
  return ramp5(t, vec3(0.99, 0.91, 0.64), vec3(0.96, 0.62, 0.36), vec3(0.78, 0.30, 0.43),
               vec3(0.42, 0.18, 0.52), vec3(0.12, 0.09, 0.30));
}

// Dark to amber, 0 to 1: poor land sinks toward the background, good land glows.
vec3 habitabilityColor(float t) {
  return ramp5(t, vec3(0.11, 0.09, 0.08), vec3(0.29, 0.17, 0.09), vec3(0.55, 0.31, 0.11),
               vec3(0.84, 0.54, 0.17), vec3(1.00, 0.84, 0.48));
}

// Dark to pale gold, 0 to 1: empty land sinks toward the background, crowded land glows.
vec3 populationColor(float t) {
  return ramp5(t, vec3(0.10, 0.09, 0.16), vec3(0.30, 0.13, 0.38), vec3(0.62, 0.20, 0.42),
               vec3(0.92, 0.47, 0.27), vec3(1.00, 0.90, 0.60));
}

// Poor to rich, 0 to 1: dull brown through parchment to deep green and gold.
vec3 wealthColor(float t) {
  return ramp5(t, vec3(0.36, 0.22, 0.17), vec3(0.66, 0.50, 0.36), vec3(0.90, 0.86, 0.70),
               vec3(0.42, 0.68, 0.45), vec3(0.98, 0.80, 0.25));
}

// Low to high, 0 to 1, for a measure drawn along the shores: pale aqua to deep blue to magenta.
vec3 shoreColor(float t) {
  return ramp5(t, vec3(0.80, 0.93, 0.90), vec3(0.45, 0.80, 0.80), vec3(0.16, 0.55, 0.75),
               vec3(0.25, 0.28, 0.65), vec3(0.75, 0.20, 0.55));
}

vec3 flowColor(float speed) {
  return ramp5(speed, vec3(0.10, 0.13, 0.22), vec3(0.15, 0.36, 0.58), vec3(0.30, 0.68, 0.70),
               vec3(0.93, 0.86, 0.50), vec3(0.98, 0.98, 0.95));
}

// Terrain normal in view-independent world space (three.js axes), for a
// surface point with unit direction dir.
vec3 terrainNormal(vec2 uv, vec3 dir) {
  vec3 mapped = texture2D(uNormal, uv).xyz * 2.0 - 1.0;
  mapped = normalize(vec3(mapped.y, mapped.z, mapped.x) + vec3(0.0, 1e-6, 0.0)); // server axes → three.js axes
  // Without a normal map (drift frames), difference the elevation texture.
  float e = uElevTexel;
  float cosLat = max(sqrt(max(1.0 - dir.y * dir.y, 0.0)), 0.05);
  float dEast = (texture2D(uElev, uv + vec2(e, 0.0)).r - texture2D(uElev, uv - vec2(e, 0.0)).r)
                / (4.0 * PI * e * uRadius * cosLat);
  float dNorth = (texture2D(uElev, uv - vec2(0.0, 2.0 * e)).r - texture2D(uElev, uv + vec2(0.0, 2.0 * e)).r)
                 / (4.0 * PI * e * uRadius);
  vec3 east = normalize(vec3(dir.z, 0.0, -dir.x) + vec3(1e-6, 0.0, 0.0));
  vec3 north = cross(dir, east);
  vec3 derived = normalize(dir - uNormalExag * (dEast * east + dNorth * north));
  return uHasNormal > 0.5 ? mapped : derived;
}

// Category ids cannot be blended, so those textures are unfiltered. To keep
// their borders from showing as texel staircases, the four texels around a
// point are read with their bilinear weights, and the ids vote.
void categoryTaps(sampler2D tex, vec2 uv, out vec4 ids, out vec4 w) {
  vec2 size = vec2(textureSize(tex, 0));
  vec2 p = uv * size - 0.5;
  vec2 f = fract(p);
  vec2 a = (floor(p) + 0.5) / size;
  vec2 b = a + 1.0 / size;
  // textureLod: these textures have one level, and this also runs inside a loop.
  ids = floor(vec4(textureLod(tex, a, 0.0).r, textureLod(tex, vec2(b.x, a.y), 0.0).r,
                   textureLod(tex, vec2(a.x, b.y), 0.0).r, textureLod(tex, b, 0.0).r) * 255.0 + 0.5);
  w = vec4((1.0 - f.x) * (1.0 - f.y), f.x * (1.0 - f.y), (1.0 - f.x) * f.y, f.x * f.y);
}

// The category id at a point: the one with the most weight around it.
float categoryAt(sampler2D tex, vec2 uv) {
  vec4 ids, w;
  categoryTaps(tex, uv, ids, w);
  vec4 score = vec4(dot(w, vec4(equal(ids, ids.xxxx))), dot(w, vec4(equal(ids, ids.yyyy))),
                    dot(w, vec4(equal(ids, ids.zzzz))), dot(w, vec4(equal(ids, ids.wwww))));
  float id = ids.x;
  float best = score.x;
  if (score.y > best) { id = ids.y; best = score.y; }
  if (score.z > best) { id = ids.z; best = score.z; }
  if (score.w > best) { id = ids.w; }
  return id;
}

// How much of a point is lake (mask id 2), 0 to 1.
float lakeCover(vec2 uv) {
  vec4 ids, w;
  categoryTaps(uMask, uv, ids, w);
  return dot(w, vec4(greaterThan(ids, vec4(1.5))));
}

// How much of a point is ocean (mask id 1), 0 to 1.
float oceanCover(vec2 uv) {
  vec4 ids, w;
  categoryTaps(uMask, uv, ids, w);
  return dot(w, vec4(equal(ids, vec4(1.0))));
}

// A line around every area with one id in a category texture. Eight points
// on a ring two pixels out are tested: on a border about half of them fall
// inside. x is the bright line, y the dark edge that keeps it readable on
// pale colours.
vec2 outline(sampler2D tex, vec2 uv, float id) {
  vec2 dx = dFdx(uv);
  vec2 dy = dFdy(uv);
  // Longitude wraps: the step across the antimeridian is the short way round.
  dx.x -= floor(dx.x + 0.5);
  dy.x -= floor(dy.x + 0.5);
  float inside = 0.0;
  for (int i = 0; i < 8; i++) {
    float a = float(i) * (PI / 4.0) + 0.3;
    inside += float(categoryAt(tex, uv + 2.0 * (cos(a) * dx + sin(a) * dy)) == id);
  }
  float edge = 1.0 - abs(inside / 4.0 - 1.0);
  return vec2(smoothstep(0.4, 0.9, edge), smoothstep(0.0, 0.5, edge));
}

// Country borders, read from the country layer the way highlightLine reads a
// category: eight points on a ring around the pixel are compared with the
// pixel's own id. x is the line between two countries, y the fainter one
// where a country meets unclaimed land. Water has no id to differ from, so a
// coast or a lake shore gets no line.
vec2 borderLine(vec2 uv) {
  // Derivatives first: they are undefined once pixels start taking different branches.
  vec2 dx = dFdx(uv);
  vec2 dy = dFdy(uv);
  // Longitude wraps: the step across the antimeridian is the short way round.
  dx.x -= floor(dx.x + 0.5);
  dy.x -= floor(dy.x + 0.5);
  float here = categoryAt(uBorder, uv);
  if (here < 0.5) return vec2(0.0);
  bool country = here < 254.5;
  float full = 0.0;
  float faint = 0.0;
  for (int i = 0; i < 8; i++) {
    float a = float(i) * (PI / 4.0) + 0.3;
    float there = categoryAt(uBorder, uv + 1.5 * (cos(a) * dx + sin(a) * dy));
    if (there < 0.5 || there == here) continue;
    if (country && there < 254.5) full += 1.0;
    else faint += 1.0;
  }
  return vec2(smoothstep(0.5, 3.0, full), smoothstep(0.5, 3.0, faint));
}

// The glyph of a category id at a point, 0 to 1: how much of the pixel its
// strokes cover. Tiles repeat over the planet at uPatternScale per degree,
// narrowed in longitude toward the poles so they keep their shape.
float patternMask(float id, vec2 ll) {
  float g = floor(texture2D(uPatternMap, vec2((id + 0.5) / 256.0, 0.5)).r * 255.0 + 0.5);
  if (g < 0.5) return 0.0;
  g -= 1.0;
  vec2 p = vec2(ll.x * cos(ll.y), ll.y) * (180.0 / PI) * uPatternScale;
  vec2 f = fract(p);
  // The atlas canvas is flipped on upload: its top row of tiles is at v = 1.
  vec2 tile = vec2(mod(g, 4.0), 3.0 - floor(g / 4.0));
  vec2 uv = (tile + clamp(f, 0.02, 0.98)) / 4.0;
  return textureLod(uPatternAtlas, uv, 0.0).a;
}

// Lays the glyph over a colour in ink that reads on it.
vec3 withPattern(vec3 color, float id, vec2 ll) {
  if (uPatterns < 0.5) return color;
  float m = patternMask(id, ll);
  vec3 ink = dot(color, vec3(0.299, 0.587, 0.114)) > 0.45 ? vec3(0.07, 0.08, 0.10) : vec3(0.96, 0.96, 0.94);
  return mix(color, ink, 0.55 * m);
}

float graticule(vec2 ll) {
  if (uGraticule < 0.5) return 0.0;
  vec2 g = ll * (180.0 / PI) / 30.0;
  vec2 w = fwidth(g);
  vec2 d = abs(fract(g - 0.5) - 0.5) / max(w, vec2(1e-6));
  // Near the antimeridian fwidth of longitude jumps; that hides the line there.
  return (1.0 - smoothstep(0.0, 1.2, min(d.x, d.y))) * step(w.x, 0.5);
}

// Returns the colour for a point; alpha is 1 over open water.
// ---- clouds ----------------------------------------------------------------
// Cloud cover follows the rain: where it rains much the sky is mostly cloud,
// over deserts it is mostly clear. The clouds themselves are fractal noise on
// the sphere, carried along by the wind: two copies of the noise drift from
// staggered starts and fade into each other, so the pattern moves with the
// wind for ever without being stretched out.

float cloudHash(vec3 p) {
  p = fract(p * 0.3183099 + 0.1);
  p *= 17.0;
  return fract(p.x * p.y * p.z * (p.x + p.y + p.z));
}

float cloudNoise(vec3 x) {
  vec3 i = floor(x);
  vec3 f = fract(x);
  f = f * f * (3.0 - 2.0 * f);
  return mix(mix(mix(cloudHash(i), cloudHash(i + vec3(1.0, 0.0, 0.0)), f.x),
                 mix(cloudHash(i + vec3(0.0, 1.0, 0.0)), cloudHash(i + vec3(1.0, 1.0, 0.0)), f.x), f.y),
             mix(mix(cloudHash(i + vec3(0.0, 0.0, 1.0)), cloudHash(i + vec3(1.0, 0.0, 1.0)), f.x),
                 mix(cloudHash(i + vec3(0.0, 1.0, 1.0)), cloudHash(i + vec3(1.0, 1.0, 1.0)), f.x), f.y), f.z);
}

float cloudFBM(vec3 p) {
  float sum = 0.0;
  float amp = 0.5;
  for (int o = 0; o < 5; o++) {
    sum += amp * cloudNoise(p);
    p = p * 2.03 + vec3(1.7, 9.2, 3.1);
    amp *= 0.5;
  }
  return sum / 0.96875;
}

// How cloudy the sky is over a point, 0 clear to about 0.9 overcast.
float cloudCover(vec3 dir) {
  vec2 ll = vec2(atan(dir.x, dir.z), asin(clamp(dir.y, -1.0, 1.0)));
  vec2 uv = lonLatToUV(ll);
  float rain = max(texture2D(uCloudRain, uv).r * uCloudRainScale, 0.0);
  // The share of the sky under cloud: a little even over the driest desert.
  float cover = mix(0.14, 0.62, smoothstep(150.0, 2600.0, rain));
  vec3 east = normalize(vec3(cos(ll.x), 0.0, -sin(ll.x)));
  vec3 north = cross(dir, east);
  // The trades blow from the east, the westerlies from the west: without a
  // wind layer, a band of each.
  vec2 wind = vec2(cos(ll.y * 3.0) < 0.0 ? 0.6 : -0.5, 0.0);
  if (uCloudHasWind > 0.5) wind = texture2D(uCloudWind, uv).rg;
  vec3 flow = east * wind.x + north * wind.y;
  const float period = 40.0; // seconds before a copy of the noise starts over
  float t1 = fract(uCloudTime / period);
  float t2 = fract(uCloudTime / period + 0.5);
  vec3 p = dir * 9.0;
  float a = cloudFBM(p - flow * (t1 * 1.4) + vec3(0.0, 0.0, floor(uCloudTime / period) * 3.7));
  float b = cloudFBM(p - flow * (t2 * 1.4) + vec3(5.3, 1.1, floor(uCloudTime / period + 0.5) * 3.7));
  float n = mix(a, b, abs(2.0 * t1 - 1.0));
  // Fine streaks along the wind.
  n += 0.16 * (cloudNoise(dir * 40.0 - flow * 1.4 * t1) - 0.5);
  return 0.92 * smoothstep(1.0 - cover - 0.04, 1.0 - cover + 0.13, n);
}

// Set by shade(): the cloud over the point last shaded, for the night lights.
float gCloud = 0.0;

vec4 shade(vec2 ll, vec3 dir) {
  vec2 uv = lonLatToUV(ll);
  float h = texture2D(uElev, uv).r - uSeaLevel;
  bool water = h < 0.0;
  bool lake = false;
  if (uHasMask > 0.5) {
    // A basin below sea level that the ocean does not reach is land: only
    // ground next to the ocean mask is sea.
    if (water) water = oceanCover(uv) > 0.0;
    if (!water) lake = lakeCover(uv) > 0.5;
  }

  vec3 terrain = water ? seaColor(-h) : (lake ? vec3(0.27, 0.54, 0.79) : landColor(h));
  vec3 color = terrain;
  float relief = 1.0; // how much hillshade this mode keeps
  float frozen = 0.0; // how much of open water is under ice

  if (uMode == 0) {
    if (uSnow > 0.5) {
      // One month's snow and ice, from its temperature. Land whitens below
      // 0 °C and is white at -8. The sea freezes over below -3 °C and is
      // closed at -7: pack ice has a sharp edge, and a wide blend of white
      // into deep blue reads as a grey shadow. A lake, being fresh water,
      // freezes as the land does. The hillshade below still draws the relief.
      float t = texture2D(uData, uv).r;
      float cover = water ? 1.0 - smoothstep(-7.0, -3.0, t) : 1.0 - smoothstep(-8.0, 0.0, t);
      if (water || lake) {
        frozen = cover;
        color = mix(color, vec3(0.84, 0.90, 0.95), 0.88 * cover);
      } else {
        color = mix(color, vec3(0.91, 0.93, 0.96), 0.85 * cover);
      }
    }
  } else if (uMode == 1) {
    float id = categoryAt(uCat, uv);
    vec4 p = texture2D(uPalette, vec2((id + 0.5) / 256.0, 0.5));
    bool open = p.a < 0.5 || (uLandOnly > 0.5 && water);
    color = open ? seaColor(max(-h, 0.0)) : withPattern(p.rgb, id, ll);
    if (lake) color = vec3(0.27, 0.54, 0.79);
  } else if (uMode == 2) {
    color = temperatureColor(texture2D(uData, uv).r);
    relief = 0.45;
  } else if (uMode == 3) {
    color = precipitationColor(texture2D(uData, uv).r * uDataScale);
    relief = 0.45;
  } else if (uMode == 4) {
    float id = categoryAt(uCat, uv);
    vec4 p = texture2D(uPalette, vec2((id + 0.5) / 256.0, 0.5));
    float gray = dot(terrain, vec3(0.299, 0.587, 0.114));
    color = mix(mix(terrain, vec3(gray), 0.65) * 0.8, mix(vec3(gray), p.rgb, 0.82), p.a);
    if (p.a > 0.5) color = withPattern(color, id, ll);
    relief = 0.6;
  } else if (uMode == 5) {
    float speed = texture2D(uVec, uv).b;
    float gray = dot(terrain, vec3(0.299, 0.587, 0.114));
    color = mix(vec3(gray) * vec3(0.55, 0.6, 0.7), flowColor(speed), 0.78);
    relief = 0.5;
  } else if (uMode == 6) {
    float v = texture2D(uData, uv).r;
    float t = (v - uRange.x) / max(uRange.y - uRange.x, 1e-6);
    color = sequentialColor(t);
    relief = 0.5;
  } else if (uMode == 7) {
    // Places without a score are neutral grey, so they never read as a low
    // score: water darker, unscored land (id 5 in uCat: ice sheets) lighter.
    if (water || lake) {
      color = mix(vec3(0.25, 0.27, 0.30), vec3(0.17, 0.18, 0.21), smoothstep(0.0, 4000.0, -h));
    } else if (categoryAt(uCat, uv) > 4.5) {
      color = vec3(0.44, 0.46, 0.49);
    } else {
      color = habitabilityColor(texture2D(uData, uv).r);
    }
    relief = 0.5;
  } else if (uMode == 8) {
    // People per km² on a log scale that tops out at uRange.y. Water is the
    // same neutral grey as on the habitability layer.
    if (water || lake) {
      color = mix(vec3(0.25, 0.27, 0.30), vec3(0.17, 0.18, 0.21), smoothstep(0.0, 4000.0, -h));
    } else {
      float people = max(texture2D(uData, uv).r, 0.0);
      color = populationColor(log(1.0 + people) / log(1.0 + max(uRange.y, 1e-3)));
    }
    relief = 0.5;
  } else if (uMode == 9) {
    // Ice sheets over muted terrain: pale blue where thin, white at uRange.y metres.
    float ice = texture2D(uData, uv).r;
    float gray = dot(terrain, vec3(0.299, 0.587, 0.114));
    color = mix(terrain, vec3(gray), 0.6) * 0.72;
    if (ice > 1.0 && !water) {
      color = mix(vec3(0.58, 0.78, 0.93), vec3(1.0), clamp(ice / uRange.y, 0.0, 1.0));
    }
    relief = 0.7;
  } else if (uMode == 10) {
    // The wealth index on a scale of doublings: uRange.x a quarter of the
    // world's mean, uRange.y four times it. Land no country holds is grey.
    float wealth = texture2D(uData, uv).r;
    if (water || lake) {
      color = mix(vec3(0.25, 0.27, 0.30), vec3(0.17, 0.18, 0.21), smoothstep(0.0, 4000.0, -h));
    } else if (wealth < 1.0) {
      color = vec3(0.44, 0.46, 0.49);
    } else {
      color = wealthColor(clamp(log(wealth / uRange.x) / log(uRange.y / uRange.x), 0.0, 1.0));
    }
    relief = 0.5;
  } else if (uMode == 11) {
    // A measure that only the shores have, over muted terrain: nothing is
    // drawn under uRange.x, and the ramp tops out at uRange.y.
    float v = texture2D(uData, uv).r;
    float gray = dot(terrain, vec3(0.299, 0.587, 0.114));
    color = mix(terrain, vec3(gray), 0.6) * 0.72;
    if (v > uRange.x) {
      color = shoreColor(clamp((v - uRange.x) / max(uRange.y - uRange.x, 1e-6), 0.0, 1.0));
    }
    relief = 0.6;
  }

  // Cartographic hillshade: light from the local north-west, so relief
  // reads the same everywhere on the planet.
  vec3 east = normalize(vec3(dir.z, 0.0, -dir.x) + vec3(1e-6, 0.0, 0.0));
  vec3 north = cross(dir, east);
  vec3 light = normalize(-0.62 * east + 0.62 * north + 0.48 * dir);
  float lit = dot(terrainNormal(uv, dir), light) / 0.48;
  float s = mix(1.0, clamp(lit, 0.4, 1.35), uShade * relief * ((water || lake) ? 0.3 : 1.0));
  color *= s;

  gCloud = 0.0;
  if (uClouds > 0.5) {
    // The cloud's shadow falls on the ground a little away from the star.
    vec3 toSun = uSun - dot(uSun, dir) * dir;
    float shadow = cloudCover(normalize(dir + toSun * 0.03));
    color *= 1.0 - 0.5 * shadow;
    gCloud = cloudCover(dir);
    color = mix(color, vec3(0.97, 0.98, 1.0), gCloud);
  }

  if (uHighlight >= 0.0 && (uMode == 1 || uMode == 4)) {
    // Everything else steps back, so it is clear which side of the line is meant.
    if (categoryAt(uCat, uv) != uHighlight) {
      color = mix(color, vec3(dot(color, vec3(0.299, 0.587, 0.114))), 0.5) * 0.5;
    }
    vec2 line = outline(uCat, uv, uHighlight);
    color = mix(color, vec3(0.03, 0.05, 0.09), 0.6 * line.y);
    color = mix(color, vec3(1.0), line.x);
  }

  if (uBorders > 0.5) {
    // Dark ink on pale ground, pale ink on dark ground, so the line reads on every layer.
    vec2 line = borderLine(uv);
    float ground = dot(color, vec3(0.299, 0.587, 0.114));
    vec3 ink = ground < 0.3 ? vec3(0.95, 0.93, 0.86) : vec3(0.05, 0.06, 0.09);
    color = mix(color, ink, 0.4 * line.y);
    color = mix(color, ink, 0.85 * line.x);
  }

  if (uSelected >= 0.0) {
    // The country whose card is open: an amber line around it, on every layer.
    vec2 line = outline(uBorder, uv, uSelected);
    color = mix(color, vec3(0.03, 0.05, 0.09), 0.7 * line.y);
    color = mix(color, vec3(0.98, 0.72, 0.30), line.x);
  }

  color = mix(color, vec3(1.0), 0.16 * graticule(ll));
  // Ice does not glint.
  return vec4(color, (water || lake) ? (1.0 - frozen) * (1.0 - gCloud) : 0.0);
}

// How much of the star a moon leaves a point during an eclipse: 1 outside
// its shadow, near 0 in the middle of it. The half shadow darkens little
// until most of the star is covered.
float uncovered(vec3 dir) {
  if (uEclipseSize.x <= 0.0) return 1.0;
  float d = distance(dir - dot(dir, uSun) * uSun, uEclipse);
  float cover = 1.0 - smoothstep(uEclipseSize.y, uEclipseSize.x, d);
  return 1.0 - 0.94 * cover * cover;
}

// How much of the star's light a point gets, 0 on the night side to 1 by day.
float daylight(vec3 dir) {
  float facing = dot(dir, uSun);
  return (uNight > 0.5 ? smoothstep(-0.10, 0.14, facing) : smoothstep(-0.15, 0.35, facing)) * uncovered(dir);
}

// Day and night. Without uNight the far side is only dimmed, by uSunAmount.
// With it the far side is dark, and the towns light up as dusk falls.
vec3 sunlight(vec3 color, vec2 uv, vec3 dir) {
  float day = daylight(dir);
  if (uNight < 0.5) return color * mix(1.0, 0.22 + 0.78 * day, uSunAmount);
  float gray = dot(color, vec3(0.299, 0.587, 0.114));
  vec3 night = mix(vec3(gray), color, 0.5) * vec3(0.055, 0.075, 0.125);
  // Cloud hides the lamps below it.
  float lamp = texture2D(uLights, uv).r * (1.0 - 0.8 * gCloud);
  // Amber where the lamps are few, near white in the heart of a city.
  vec3 lamps = mix(vec3(1.0, 0.66, 0.30), vec3(1.0, 0.92, 0.74), lamp) * lamp * 1.35;
  float dusk = 1.0 - smoothstep(-0.16, 0.02, dot(dir, uSun));
  return mix(night, color, day) + lamps * dusk;
}
