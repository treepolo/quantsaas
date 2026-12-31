#pragma once
#include "merge.hpp"
#include "range.hpp"
#include <future>

namespace direct {
// The particular solution can be large compared to the final histogram when
// three poles are close. Evaluate that whole band by actual daily recurrences.
// This changes the arithmetic only, never the set of candidates or observations.
constexpr int width = 16;
constexpr bool use(int f, int l, int g) {
  return max(l, g) - min(f, g) <= width;
}
using V = __m256d;
using Result = array<alg::Values, 73>;
struct Totals {
  V y{}, yy{}, h{}, hh{};
  void add(V s, V v) {
    y += s;
    h += v;
    yy = _mm256_fmadd_pd(s, s, yy);
    hh = _mm256_fmadd_pd(v, v, hh);
  }
  void combine(const Totals &z) {
    y += z.y;
    yy += z.yy;
    h += z.h;
    hh += z.hh;
  }
};
struct Band {
  Result values[width][2 * width + 1];
  Result &at(int f, int l, int g) { return values[l - f - 1][g - l + width]; }
  void group(const span2::Raw &r, const int g[4], int active) {
    int l = r.l;
    Totals m[73]{};
    alignas(64) V y[span2::N], h[span2::N];
    auto den = _mm256_set_pd((g[3] + 1) * .5, (g[2] + 1) * .5, (g[1] + 1) * .5, (g[0] + 1) * .5);
    for (int id = 0; id < stocks.size(); id++) {
      auto &s = stocks[id];
      int begin = l + g[0] - 2;
      if (begin >= s.n)
        continue;
      auto *d = r.d.data() + r.off[id];
      V a = _mm256_setzero_pd();
      int j = 0, t = begin;
      for (; t < s.n && j < active; t++) {
        V x = span2::B(d[t]);
        a += (x - a) / den;
        if (t == l + g[j] - 2) {
          a[j] = r.seed[id][g[j]] / g[j];
          j++;
        }
        y[t] = a;
        h[t] = x - a;
        for (int lane = j; lane < 4; lane++)
          y[t][lane] = h[t][lane] = 0;
      }
      for (; t < s.n; t++) {
        V x = span2::B(d[t]);
        a += (x - a) / den;
        y[t] = a;
        h[t] = x - a;
      }
      Totals sub{};
      for (int t = max(begin, s.start); t < s.n; t++)
        sub.add(y[t], h[t]);
      m[72].combine(sub);
      for (int role = 0; role < 72; role++) {
        int p = s.cut[role], end = s.cut[role + 1];
        while (p < end && s.ids[p] < begin)
          p++;
        for (; p < end; p++) {
          int b = s.ids[p];
          m[role].add(y[b], h[b]);
        }
      }
    }
    for (int j = 0; j < active; j++)
      for (int b = 0; b < 73; b++)
        at(r.f, l, g[j])[b] = {m[b].y[j], m[b].yy[j], m[b].h[j], m[b].hh[j]};
  }
  void compute(int l, const array<bool, 241> &needed, span2::Raw &r) {
    for (int f = max(l - width, 2); f < l; f++) {
      int gs[2 * width + 4] = {}, n = 0;
      for (int g = max(l - width, 2); g <= min(f + width, 240); g++)
        if (g != l && g != f && needed[g])
          gs[n++] = g;
      if (!n)
        continue;
      span2::fill(r, f, l);
      for (int i = 0; i < n; i += 4)
        group(r, gs + i, min(n - i, 4));
    }
  }
};
// Descending k needs at most width+1 consecutive slow periods. Two producers
// run ahead of the sequential disk merge, with no unbounded result queue.
class Window {
  array<bool, 241> needed{};
  span2::Raw buf[2];
  array<unique_ptr<Band>, 241> ready;
  future<unique_ptr<Band>> futureBand[2];
  int next = 240, high = 240;
  void start(int l) {
    if (l < 3)
      return;
    futureBand[l % 2] = async(std::launch::async, [this, l]() {
      SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_BELOW_NORMAL);
      auto band = make_unique<Band>();
      band->compute(l, needed, buf[l % 2]);
      return band;
    });
  }

public:
  explicit Window(const vector<int> &signals) {
    for (auto g : signals)
      needed[g] = true;
    start(240);
    start(239);
  }
  void move(int k) {
    int low = max({3, k + 2 - 240, (k + 3 - width) / 2});
    while (high > (k + 2 + width) / 2)
      ready[high--].reset();
    while (next >= low) {
      ready[next] = futureBand[next % 2].get();
      start(next - 2);
      next--;
    }
  }
  const Result &get(int f, int l, int g) {
    if (!ready[l])
      fail("missing recurrence window");
    return ready[l]->at(f, l, g);
  }
};
} // namespace direct
