#pragma once
#include "common.hpp"
namespace alg {
constexpr int P = 240, T = 1478, Roles = 73, Panel = 8;
using V = __m256d;
struct alignas(64) Strip {
  double x[P];
};
struct Row {
  int start, end;
  uint16_t ids[73];
};
struct alignas(64) Input {
  Strip z[T], ps[480];
  Row roles[T];
  int n, start;
  void setup(const Stock &s) {
    n = s.n;
    start = s.start;
    for (int t = 0; t < n; t++)
      roles[t].end = 0;
    for (int t = start; t < n; t++) {
      roles[t].end = 1;
      roles[t].ids[0] = 72;
    }
    for (int j = 0; j < 72; j++)
      for (int idx = s.cut[j]; idx < s.cut[j + 1]; idx++) {
        Row &v = roles[s.ids[idx]];
        v.ids[v.end++] = j;
      }
    alignas(32) double y[P] = {}, den[P], tots[P];
    double a = s.c.at(0);
    for (int i = 0; i < P; i++) {
      den[i] = (i + 3) * .5;
      if (i + 1 < n)
        a += s.c[i + 1];
      tots[i] = a / (i + 2);
    }
    for (int t = 0; t < n; t++) {
      double c = s.c[t];
      for (int j = 0; j < P; j += 4) {
        V x = _mm256_load_pd(y + j), v = _mm256_set1_pd(c);
        V r = x + (v - x) / _mm256_load_pd(den + j);
        _mm256_store_pd(y + j, r);
        _mm256_store_pd(z[t].x + j, r - v);
      }
      if (t >= 1 && t <= 239) {
        y[t - 1] = tots[t - 1];
        z[t].x[t - 1] = y[t - 1] - c;
      }
      if (t < 479) {
        for (int p = 0; p < P; p++)
          ps[t + 1].x[p] = ps[t].x[p] + (p + 1 <= t ? z[t].x[p] : 0);
      }
    }
  }
};
constexpr int stride(int l) {
  return (l - 2 + 3) & ~3;
}
int index(int l) {
  int i = 0;
  for (int j = 3; j < l; j++)
    i += stride(j);
  return i;
}
constexpr int count = 239;
struct Cell {
  Strip r;
  double w, w2;
};
struct alignas(64) Work {
  Cell mom[Roles];
  Strip kap;
  double power;
};
inline V B(double a) {
  return _mm256_set1_pd(a);
}
inline V load(const double *x) {
  return _mm256_load_pd(x);
}
inline void inc(Cell &d, const double *x, double a, int p) {
  d.w += a;
  d.w2 += a * a;
  V scale = B(a);
  for (int i = 0; i < p; i += 4)
    _mm256_store_pd(d.r.x + i, _mm256_fmadd_pd(load(x + i), scale, load(d.r.x + i)));
}
// For p!=g, a particular solution of EMA_g(E_p) is
// E_g + (p-1)/(p-g)*(E_p-E_g). Enforce the actual SMA-seeded DIF at k
// by adding A*beta^(t-k). Weighted suffixes supply the three corrections:
// sum(error), sum(error*(2*particular + error)), sum(error*DIF).
struct Transform {
  int g;
  double beta;
  double pw[1718];
  Strip factor;
  unique_ptr<Work[]> w;
  vector<double> totals;
  Transform(int g) : g(g), beta((g - 1.) / (g + 1)), w(new Work[Panel]), totals(index(241) * 3 * Roles) {
    pw[238] = 1;
    for (int i = 239; i < 1718; i++) {
      pw[i] = pow(beta, i - 238);
    }
    for (int i = 237; i >= 0; i--)
      pw[i] = pw[i + 1] / beta;
    for (int j = 0; j < P; j++)
      factor.x[j] = (j + 2 == g) ? 0 : (j + 1.) / (j + 2 - g);
  }
  void run(Input *src, int count) {
    int group = g - 2;
    memset(w.get(), 0, sizeof(Work) * count);
    for (int i = 0; i < count; i++) {
      auto &s = src[i];
      auto &m = w[i];
      for (int t = max(s.start, g + 239); t < s.n; t++) {
        double a = pw[t - g];
        auto &r = s.roles[t];
        for (int j = 0; j < r.end; j++)
          inc(m.mom[r.ids[j]], s.z[t].x, a, 240);
      }
    }
    int cursor = index(241);
    for (int l = 240; l >= 3; l--) {
      const int k = g + l - 2, n = stride(l), slow = l - 2;
      cursor -= n;
      // The coincident pole itself uses a direct recurrence, but its boundary still belongs to shorter
      // spans.
      const double c = factor.x[slow], scale = pw[238 + 240 - l];
      for (int i = 0; i < count; i++) {
        auto &s = src[i];
        auto &m = w[i];
        if (k >= s.n) {
          m.power = 0;
          continue;
        }
        m.power = 1;
        if (k >= s.start) {
          auto &r = s.roles[k];
          for (int j = 0; j < r.end; j++)
            inc(m.mom[r.ids[j]], s.z[k].x, pw[k - g], 240);
        }
        const double *row = s.z[k].x, *top = s.ps[k + 1].x, *bottom = s.ps[l - 1].x;
        double base = (top[slow] - bottom[slow]) / g - c * (row[slow] - row[group]);
        for (int j = 0; j < n; j++) {
          m.kap.x[j] = scale * ((top[j] - bottom[j]) / g - factor.x[j] * (row[j] - row[group]) - base);
        }
      }
      double *ptr = totals.data() + cursor * Roles * 3;
      for (int j = 0; j < Roles; j++, ptr += 3 * n) {
        double *a = ptr, *b = ptr + n, *d = ptr + 2 * n;
        for (int i = 0; i < count; i++) {
          auto &m = w[i];
          auto &cell = m.mom[j];
          if (!m.power || cell.w == 0)
            continue;
          const double *__restrict__ r = cell.r.x;
          const double *__restrict__ h = m.kap.x;
          V W = B(cell.w), Q = B(cell.w2), G = B(r[group]), L = B(r[slow]),
            R = B(c * (r[slow] - r[group]));
          for (int p = 0; p < n; p += 4) {
            V v = load(h + p), z = load(r + p), cf = load(factor.x + p);
            auto z0 = _mm256_loadu_pd(a + p), z1 = _mm256_loadu_pd(b + p), z2 = _mm256_loadu_pd(d + p);
            V t = _mm256_fmsub_pd(cf, z - G, R);
            _mm256_storeu_pd(a + p, _mm256_fmadd_pd(v, W, z0));
            _mm256_storeu_pd(b + p, _mm256_fmadd_pd(v, _mm256_fmadd_pd(v, Q, t + t), z1));
            _mm256_storeu_pd(d + p, _mm256_fmadd_pd(v, z - L, z2));
          }
        }
      }
    }
  }
};
} // namespace alg
