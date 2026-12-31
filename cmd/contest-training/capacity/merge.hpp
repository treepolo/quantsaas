#pragma once
#include "gram.hpp"
namespace alg {
inline uint64_t gramOffset(int k) {
  uint64_t off = 0;
  for (int m = MaxK; m > k; m--)
    off += uint64_t(lenG(m)) * Roles;
  return off * 8;
}
struct Values {
  double y, yy, h, hh;
};
static_assert(sizeof(Values) == 32);
// a,b,c are ordered column indices (period minus two). Evaluate with
// neighboring divided differences so nearly coincident poles stay well scaled.
inline Values solve(const double *row, int k, int f, int l, int g, double m, double q, double cross) {
  const double *v = row + 1, *w = v + periods(k);
  int a = min(f, g) - 2, c = max(l, g) - 2, b = f + l + g - 6 - a - c;
  double ab = b - a, bc = c - b;
  double x = (v[b] - v[a]) / ab, y = (v[c] - v[b]) / bc;
  double r = w[tri(b) + a], s = w[tri(c) + b], t = w[tri(c) + a];
  double xx = r / (ab * ab), yy = s / (bc * bc), xy = (t - r - s) / (2 * ab * bc);
  double h = (g - 1.) * (l - f) / (c - a);
  double A = h - (a == f - 2 ? ab : 0), B = -h - (c == l - 2 ? bc : 0);
  return {A * x + B * y + m, A * A * xx + B * B * yy + 2 * A * B * xy + q, h * (y - x) - m,
          h * h * (xx + yy - 2 * xy) + q - 2 * cross};
}
inline Values calc(const Transform &z, int f, int l, int j, const double *row) {
  int i = f - 2, n = stride(l);
  const auto *ptr = z.totals.data() + index(l) * Roles * 3 + j * n * 3 + i;
  return solve(row, l + z.g - 2, f, l, z.g, ptr[0], ptr[n], ptr[2 * n]);
}
} // namespace alg
