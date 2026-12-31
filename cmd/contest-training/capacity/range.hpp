#pragma once
#include "common.hpp"
namespace span2 {
constexpr int N = 1478, ng = 239, roles = 73;
struct Ext {
  double slo = INFINITY, shi = -INFINITY, hlo = INFINITY, hhi = -INFINITY;
  inline void add(double y, double h) {
    slo = min(slo, y);
    shi = max(shi, y);
    hlo = min(hlo, h);
    hhi = max(hhi, h);
  }
};
struct Meta {
  int id;
  double hi, lo, dhi, dlo, range;
  inline bool inside(const Ext &m, double c) const {
    return hi < m.shi && lo > m.slo && min(range, c * dhi) < m.hhi && max(-range, c * dlo) > m.hlo;
  }
};
struct Item {
  uint32_t pos, hpos;
  Ext ends;
};
static_assert(sizeof(Item) == 40);
struct Output {
  Moment spread[2][roles];
  Moment singular[2][2][roles];
  Item records[ng][roles];
};
static_assert(sizeof(Output) == 718904);
struct Raw {
  vector<double> d;
  vector<int> off;
  vector<float> eps;
  vector<Meta> meta;
  vector<array<double, 241>> seed;
  int f, l;
  Raw() {
    int n = 0;
    for (auto &s : stocks) {
      off.push_back(n);
      n += s.n;
    }
    d.resize(n);
    meta.resize(stocks.size());
    eps.resize(stocks.size());
    seed.resize(stocks.size());
  }
};
using V = __m256d;
inline V B(double v) {
  return _mm256_set1_pd(v);
}
inline double add4(V v) {
  return (v[0] + v[1]) + (v[2] + v[3]);
}
inline double min4(V v) {
  return min(min(v[0], v[1]), min(v[2], v[3]));
}
inline double max4(V v) {
  return max(max(v[0], v[1]), max(v[2], v[3]));
}
template <bool Base> inline void stats(Moment &m, const double *x, const uint16_t *idx, int i, int end) {
  if (end <= i)
    return;
  V lo = B(INFINITY), hi = B(-INFINITY), sum = B(0), sq = B(0);
  auto pos = _mm256_setzero_si256();
  int count = end - i;
  for (; i + 4 <= end; i += 4) {
    V a;
    if constexpr (Base)
      a = _mm256_loadu_pd(x + i);
    else
      a = _mm256_set_pd(x[idx[i + 3]], x[idx[i + 2]], x[idx[i + 1]], x[idx[i]]);
    lo = _mm256_min_pd(lo, a);
    hi = _mm256_max_pd(hi, a);
    sum += a;
    sq = _mm256_fmadd_pd(a, a, sq);
    pos = _mm256_sub_epi64(pos, _mm256_castpd_si256(_mm256_cmp_pd(a, B(0), _CMP_GT_OQ)));
  }
  double l = min4(lo), h = max4(hi);
  m.sum += add4(sum);
  m.sq += add4(sq);
  m.pos += pos[0] + pos[1] + pos[2] + pos[3];
  for (; i < end; i++) {
    double v = x[Base ? i : idx[i]];
    l = min(l, v);
    h = max(h, v);
    m.sum += v;
    m.sq += v * v;
    m.pos += v > 0;
  }
  m.lo = m.n ? min(m.lo, l) : l;
  m.hi = m.n ? max(m.hi, h) : h;
  m.n += count;
}
inline void record(const Stock &s, int first, const double *x, Moment *m) {
  stats<true>(m[72], x, nullptr, max(first, s.start), s.n);
  for (int i = 0; i < 72; i++) {
    int b = s.cut[i], e = s.cut[i + 1];
    while (b < e && s.ids[b] < first)
      b++;
    stats<false>(m[i], x, s.ids.data(), b, e);
  }
}
inline void fill(Raw &r, int f, int l) {
  r.f = f;
  r.l = l;
  for (int id = 0; id < stocks.size(); id++) {
    auto &st = stocks[id];
    int n = st.n;
    double *d = r.d.data() + r.off[id];
    const double *x = st.c.data();
    auto &m = r.meta[id];
    m = {id};
    r.eps[id] = INFINITY;
    if (n < l)
      continue;
    double a = 0, b = 0;
    for (int j = 0; j < f; j++)
      a += x[j];
    a /= f;
    for (int j = f; j < l; j++)
      a += (x[j] - a) * 2 / (f + 1);
    for (int j = 0; j < l; j++)
      b += x[j];
    b /= l;
    d[l - 1] = a - b;
    for (int j = l; j < n; j++) {
      a += (x[j] - a) * 2 / (f + 1);
      b += (x[j] - b) * 2 / (l + 1);
      d[j] = a - b;
    }
    double low = min(0., d[l - 1]), high = max(0., d[l - 1]), dl = 0, dh = 0;
    for (int j = l; j < n; j++) {
      double z = d[j], u = z - d[j - 1];
      low = min(low, z);
      high = max(high, z);
      dl = min(dl, u);
      dh = max(dh, u);
    }
    auto &seed = r.seed[id];
    seed[0] = 0;
    for (int j = 1; j <= min(240, n - l + 1); j++)
      seed[j] = seed[j - 1] + d[l + j - 2];
    double mag = max(abs(low), abs(high));
    if (!isfinite(mag))
      fail("non-finite DIF");
    r.eps[id] = mag < 1e-24 || mag > 1e24 ? INFINITY : mag * 0x1p-18;
    double pad = (1 + mag) * 1e-11;
    m = {id, high + pad, low - pad, dh + pad, dl - pad, high - low + 2 * pad};
  }
  sort(r.meta.begin(), r.meta.end(), [](const Meta &a, const Meta &b) { return a.range > b.range; });
}

struct alignas(32) Moments {
  V t, q;
  inline void add(V x) {
    t += x;
    q = _mm256_fmadd_pd(x, x, q);
  }
};
inline void companions(const Raw &r, Output &o) {
  int f = r.f, l = r.l;
  alignas(32) V fields[N];
  double sma[N];
  memset(o.spread, 0, sizeof(o.spread));
  memset(o.singular, 0, sizeof(o.singular));
  Moments pts[roles] = {};
  for (int i = 0; i < stocks.size(); i++) {
    auto &s = stocks[i];
    int n = s.n;
    if (n < l)
      continue;
    const double *x = s.c.data(), *d = r.d.data() + r.off[i];
    double a = 0, b = 0;
    const int first = l + f - 2, last = l + l - 2;
    for (int j = 0; j < f; j++)
      a += x[j];
    for (int j = f; j < l; j++)
      a += x[j] - x[j - f];
    for (int j = 0; j < l; j++)
      b += x[j];
    sma[l - 1] = a / f - b / l;
    for (int j = l; j < n; j++) {
      a += x[j] - x[j - f];
      b += x[j] - x[j - l];
      sma[j] = a / f - b / l;
    }
    record(s, l - 1, sma, o.spread[0]);
    record(s, l - 1, d, o.spread[1]);
    if (first >= n)
      continue;
    double y = r.seed[i][f] / f;
    fields[first] = _mm256_set_pd(0, 0, d[first] - y, y);
    for (int t = first + 1; t < min(last, n); t++) {
      y += (d[t] - y) * 2 / (f + 1);
      fields[t] = _mm256_set_pd(0, 0, d[t] - y, y);
    }
    if (n > last) {
      double z = r.seed[i][l] / l;
      y += (d[last] - y) * 2 / (f + 1);
      fields[last] = _mm256_set_pd(d[last] - z, z, d[last] - y, y);
      for (int t = last + 1; t < n; t++) {
        double v = d[t];
        y += (v - y) * 2 / (f + 1);
        z += (v - z) * 2 / (l + 1);
        fields[t] = _mm256_set_pd(v - z, z, v - y, y);
      }
    }
    Moments sub{};
    for (int t = max(s.start, first); t < n; t++)
      sub.add(fields[t]);
    pts[72].t += sub.t;
    pts[72].q += sub.q;
    for (int j = 0; j < 72; j++) {
      int t = s.cut[j], e = s.cut[j + 1];
      while (t < e && s.ids[t] < first)
        t++;
      for (; t < e; t++)
        pts[j].add(fields[s.ids[t]]);
    }
  }
  for (int b = 0; b < roles; b++)
    for (int i = 0; i < 4; i++) {
      auto &m = o.singular[i / 2][i % 2][b];
      m.sum = pts[b].t[i];
      m.sq = pts[b].q[i];
    }
}
} // namespace span2
