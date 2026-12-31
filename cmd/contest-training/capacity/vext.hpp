#pragma once
#include "range.hpp"
namespace span2 {
struct VecExt {
  V a = B(INFINITY), b = B(-INFINITY), c = B(INFINITY), e = B(-INFINITY);
  inline void add(V y, V h) {
    a = _mm256_min_pd(y, a);
    b = _mm256_max_pd(y, b);
    c = _mm256_min_pd(h, c);
    e = _mm256_max_pd(h, e);
  }
  inline void combine(const VecExt &v) {
    a = _mm256_max_pd(a, v.a);
    b = _mm256_min_pd(b, v.b);
    c = _mm256_max_pd(c, v.c);
    e = _mm256_min_pd(e, v.e);
  }
  Ext bound() const { return {max4(a), min4(b), max4(c), min4(e)}; }
};
// A seeded EMA stays in the DIF range. With beta=(g-1)/(g+1), the histogram
// is beta*(previous histogram + change in DIF). Its positive/negative limits
// are bounded by (g-1)/2 times the corresponding one-day DIF extremes,
// including the initial g-term mean. Skip extrema work only when all lanes
// and all 73 buckets are already tighter than these outward-padded limits.
inline void combinedEdges(const Raw &r, Output &o) {
  alignas(64) V y[N], h[N];
  for (int g = 2; g <= 240; g += 4) {
    VecExt best[73];
    int begin = r.l + g - 2, nlane = min(4, 241 - g), active = 0;
    double c = .5 * (g + nlane - 2), global = -INFINITY;
    V den = _mm256_set_pd(.5 * (g + 4), .5 * (g + 3), .5 * (g + 2), .5 * (g + 1));
    Ext threshold;
    for (auto &m : r.meta) {
      if (m.range < global)
        break;
      if (m.inside(threshold, c))
        continue;
      auto &s = stocks[m.id];
      int n = s.n;
      if (begin >= n)
        continue;
      auto *d = r.d.data() + r.off[m.id];
      auto &seed = r.seed[m.id];
      V signal = B(NAN);
      for (int z = 0; z < 4 && begin + z < n; z++) {
        if (z)
          signal += (B(d[begin + z]) - signal) / den;
        if (z < nlane)
          signal[z] = seed[g + z] / (g + z);
        y[begin + z] = signal;
        h[begin + z] = B(d[begin + z]) - signal;
      }
      for (int t = begin + 4; t < n; t++) {
        V x = B(d[t]);
        signal += (x - signal) / den;
        y[t] = signal;
        h[t] = x - signal;
      }
      for (int t = max(begin, s.start); t < n; t++)
        best[72].add(y[t], h[t]);
      for (int j = 0; j < 72; j++) {
        auto &v = best[j];
        auto z = s.cut[j], end = s.cut[j + 1];
        while (z < end && s.ids[z] < begin)
          z++;
        for (; z < end; z++) {
          int t = s.ids[z];
          v.add(y[t], h[t]);
        }
      }
      if ((++active & 3) == 0) {
        VecExt w = best[72];
        for (int j = 0; j < 72; j++)
          w.combine(best[j]);
        threshold = w.bound();
        global = min({threshold.shi, -threshold.slo, threshold.hhi, -threshold.hlo});
      }
    }
    for (int j = 0; j < 73; j++) {
      auto &v = best[j];
      for (int z = 0; z < nlane; z++)
        o.records[g + z - 2][j].ends = {v.a[z], v.b[z], v.c[z], v.e[z]};
    }
  }
}
} // namespace span2
