#pragma once
#include "analytic.hpp"
#include <numeric>
namespace alg {
constexpr int MaxK = 478, FirstK = 3;
inline int periods(int t) {
  return min(t, 239);
}
inline int tri(int p) {
  return p * (p - 1) / 2;
}
inline int lenG(int k) {
  int p = periods(k);
  return 1 + p + tri(p);
}
struct Block {
  // sum of adjacent differences and their Gram matrix.
  Strip sum{};
  Strip ss[P]{};
  int64_t n = 0;
  void append(const double *__restrict__ x, int w) {
    ++n;
    int m = (w + 3) & ~3;
    for (int i = 0; i < m; i += 4)
      _mm256_store_pd(sum.x + i, load(sum.x + i) + load(x + i));
    for (int i = 0; i < w; i += 4) {
      V a = B(x[i]), b = B(x[i + 1]), c = B(x[i + 2]), d = B(x[i + 3]);
      double *r0 = ss[i].x, *r1 = ss[i + 1].x, *r2 = ss[i + 2].x, *r3 = ss[i + 3].x;
      for (int j = 0; j <= i; j += 4) {
        V v = load(x + j);
        _mm256_store_pd(r0 + j, _mm256_fmadd_pd(v, a, load(r0 + j)));
        _mm256_store_pd(r1 + j, _mm256_fmadd_pd(v, b, load(r1 + j)));
        _mm256_store_pd(r2 + j, _mm256_fmadd_pd(v, c, load(r2 + j)));
        _mm256_store_pd(r3 + j, _mm256_fmadd_pd(v, d, load(r3 + j)));
      }
    }
  }
  void merge(const Block &b) {
    n += b.n;
    for (int i = 0; i < P; i++) {
      sum.x[i] += b.sum.x[i];
      for (int j = 0; j <= i; j++)
        ss[i].x[j] += b.ss[i].x[j];
    }
  }
  void output(int k, double *row) const {
    int p = periods(k);
    *row++ = double(n);
    row[0] = 0;
    for (int i = 1; i < p; i++)
      row[i] = row[i - 1] + sum.x[i - 1];
    row += p;
    for (int b = 1; b < p; b++) {
      auto j = tri(b);
      auto d = ss[b - 1].x;
      double v = d[b - 1];
      row[j + b - 1] = v;
      for (int t = b - 2; t >= 0; t--) {
        v += 2 * d[t];
        row[j + t] = v + row[j - (b - 1) + t];
      }
    }
  }
};
constexpr int width = 24;
struct Moves {
  Strip y, den;
  void init() {
    for (int p = 0; p < P; p++) {
      y.x[p] = 0;
      den.x[p] = (p + 3) * 0.5;
    }
  }
  void update(double price, int t, double start, Strip *delta) {
    V c = B(price);
    for (int j = 0; j < min(P, t); j += 4) {
      V v = load(y.x + j);
      _mm256_store_pd(y.x + j, v + (c - v) / load(den.x + j));
    }
    if (t >= 1 && t <= 239)
      y.x[t - 1] = start / (t + 1);
    if (delta) {
      int w = min(t - 1, 238);
      for (int j = 0; j < w; j++)
        delta->x[j] = y.x[j + 1] - y.x[j];
      for (int j = max(w, 0); j < ((w + 3) & ~3); j++)
        delta->x[j] = 0;
    }
  }
};
using DayRefs = array<vector<uint16_t>, Roles>;
struct GramFile {
  vector<Strip> cp, tail, head;
  vector<DayRefs> days;
  vector<Block> base;
  vector<Strip> prefix;
  int panel = 24;
  GramFile()
      : cp((1 + MaxK / width) * stocks.size()), tail(panelSize() * T), head(width * stocks.size()),
        days(MaxK), base(Roles), prefix(stocks.size()) {}
  static constexpr int panelSize() { return 24; }
  void prepare(int jobs) {
    for (int i = 0; i < stocks.size(); i++) {
      auto &s = stocks[i];
      double y = 0;
      for (int j = 0; j < min(s.n, 240); j++) {
        y += s.c[j];
        prefix[i].x[j] = y;
      }
      for (int t = s.start; t < min(MaxK, s.n); t++)
        days[t][72].push_back(i);
      for (int j = 0; j < 72; j++)
        for (int z = s.cut[j]; z < s.cut[j + 1]; z++) {
          int t = s.ids[z];
          if (t < MaxK)
            days[t][j].push_back(i);
        }
    }
    for (int i = 0; i < stocks.size(); i += panel) {
      int n = min(panel, int(stocks.size()) - i);
      launch(jobs, n, [&](int r, int) {
        auto &s = stocks[i + r];
        Moves m;
        m.init();
        for (int t = 0; t < s.n; t++) {
          if (t < MaxK && t % width == 0)
            cp[t / width * stocks.size() + i + r] = m.y;
          m.update(s.c[t], t, t < 240 ? prefix[i + r].x[t] : 0, t < MaxK ? nullptr : &tail[r * T + t]);
        }
      });
      // Split the largest bucket to balance work and bound rounding growth.
      constexpr int parts = 12;
      vector<Block> extra(parts);
      launch(jobs, parts + 72, [&](int j, int) {
        Block tmp{};
        if (j < parts) {
          for (int r = j; r < n; r += parts)
            for (int t = MaxK; t < stocks[i + r].n; t++)
              tmp.append(tail[r * T + t].x, 238);
          extra[j].merge(tmp);
        } else {
          j -= parts;
          for (int r = 0; r < n; r++) {
            auto &s = stocks[i + r];
            for (int q = s.cut[j]; q < s.cut[j + 1]; q++) {
              int t = s.ids[q];
              if (t >= MaxK)
                tmp.append(tail[r * T + t].x, 238);
            }
          }
          base[j].merge(tmp);
        }
      });
      for (auto &b : extra)
        base[72].merge(b);
    }
  }
  void build(const char *name, int jobs) {
    auto t0 = now();
    prepare(jobs);
    auto t1 = now();
    ofstream f(name, ios::binary | ios::trunc);
    f.exceptions(ios::badbit | ios::failbit);
    vector<double> buf(Roles * lenG(MaxK));
    auto save = [&](int k) { f.write((char *)buf.data(), 8ULL * lenG(k) * Roles); };
    launch(jobs, Roles, [&](int j, int) { base[j].output(MaxK, buf.data() + j * lenG(MaxK)); });
    save(MaxK);
    for (int start = (MaxK - 1) / width * width; start >= 0; start -= width) {
      launch(jobs, stocks.size(), [&](int i, int) {
        auto &s = stocks[i];
        Moves m;
        m.init();
        m.y = cp[start / width * stocks.size() + i];
        for (int t = start; t < min({MaxK, start + width, s.n}); t++) {
          m.update(s.c[t], t, t < 240 ? prefix[i].x[t] : 0, &head[(t - start) * stocks.size() + i]);
        }
      });
      for (int k = min(start + width, MaxK) - 1; k >= max(FirstK, start); k--) {
        auto x = &head[(k - start) * stocks.size()];
        launch(jobs, Roles, [&](int j, int) {
          auto &rows = days[k][j];
          if (rows.size() > 256) {
            Block tmp{};
            for (int i : rows)
              tmp.append(x[i].x, periods(k) - 1);
            base[j].merge(tmp);
          } else
            for (int i : rows)
              base[j].append(x[i].x, periods(k) - 1);
          base[j].output(k, buf.data() + j * lenG(k));
        });
        save(k);
      }
    }
    printf("gram tail %.3fs head %.3fs bytes %lld\n", t1 - t0, now() - t1, (long long)f.tellp());
    f.close();
  }
};
} // namespace alg
