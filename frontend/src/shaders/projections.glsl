// Inverse map projections: map-plane point → lon/lat. Mirrors
// map2d/projections.ts. Returns false when the point lies off the map.

const float SQRT2 = 1.4142135623730951;
const float ROBINSON_SX = 0.8487;
const float ROBINSON_SY = 1.3523;
const float ROBINSON_X[19] = float[19](1.0, 0.9986, 0.9954, 0.99, 0.9822, 0.973, 0.96, 0.9427, 0.9216, 0.8962,
                                       0.8679, 0.835, 0.7986, 0.7597, 0.7186, 0.6732, 0.6213, 0.5722, 0.5322);
const float ROBINSON_Y[19] = float[19](0.0, 0.062, 0.124, 0.186, 0.248, 0.31, 0.372, 0.434, 0.4958, 0.5571,
                                       0.6176, 0.6769, 0.7346, 0.7903, 0.8435, 0.8936, 0.9394, 0.9761, 1.0);

bool inverseProject(int projection, vec2 p, out vec2 ll) {
  const float pi = 3.141592653589793;
  if (projection == 1) { // Mollweide
    float s = p.y / SQRT2;
    if (abs(s) > 1.0) return false;
    float theta = asin(s);
    ll.y = asin(clamp((2.0 * theta + sin(2.0 * theta)) / pi, -1.0, 1.0));
    ll.x = pi * p.x / (2.0 * SQRT2 * max(cos(theta), 1e-6));
  } else if (projection == 2) { // Robinson
    float v = abs(p.y) / ROBINSON_SY;
    if (v > 1.0) return false;
    int i = 0;
    for (int k = 0; k < 17; k++) {
      if (ROBINSON_Y[k + 1] < v) i = k + 1;
    }
    float t = (v - ROBINSON_Y[i]) / (ROBINSON_Y[i + 1] - ROBINSON_Y[i]);
    ll.y = (float(i) + t) * 5.0 * pi / 180.0 * sign(p.y);
    ll.x = p.x / (ROBINSON_SX * mix(ROBINSON_X[i], ROBINSON_X[i + 1], t));
  } else { // equirectangular
    ll = p;
    if (abs(ll.y) > pi / 2.0) return false;
  }
  return abs(ll.x) <= pi;
}
