#pragma once
#include "range.hpp"
namespace feature {
using namespace span2;
using Summary = array<Moment, 73>;
struct Trend {
  vector<uint16_t> days;
  vector<double> ret;
};
struct Data {
  vector<Trend> trends;
  Summary local[5 + 4 * 22], market[1 + 4 * 5], pair[8];
  Data() {
    ifstream f(".cache/fast2/columns.bin", ios::binary), p(".cache/fast2/logret.bin", ios::binary);
    f.exceptions(ios::badbit | ios::failbit);
    p.exceptions(ios::badbit | ios::failbit);
    char id[65] = {};
    f.read(id, 64);
    if (string(id) != "e84e0e615ee20192daefa21577568de15d6982940755dca335128bcf308a48ff")
      fail("columns version");
    trends.resize(stocks.size());
    for (int i = 0; i < stocks.size(); i++) {
      auto &s = stocks[i];
      auto &t = trends[i];
      t.days.resize(s.n);
      f.read((char *)t.days.data(), 2 * s.n);
      if (!is_sorted(t.days.begin(), t.days.end()) || t.days.back() >= N)
        fail("bad calendar");
      t.ret.resize(s.n);
      p.read((char *)t.ret.data(), 8 * s.n);
    }
    f.read((char *)local, sizeof(local));
    f.read((char *)market, sizeof(market));
    f.read((char *)pair, sizeof(pair));
  }
};
template <class Emit> inline void stockValues(const Stock &s, const Trend &t, int n, Emit emit) {
  double a[22][N], candles[5][N];
  double sum = 0, sq = 0, ema = 0, plus = 0, minus = 0, atr = 0, sr = 0, sr2 = 0, neg = 0;
  const auto &c = s.c;
  int ups = 0;
  const double alpha = 2. / (1 + n);
  for (int j = 0; j < s.n; j++) {
    const double h = s.h[j], l = s.l[j], o = s.o[j], v = c[j];
    if (n == 2) {
      candles[0][j] = l == h ? .5 : (v - l) / (h - l);
      candles[1][j] = (v - o) / o;
      candles[2][j] = (h - max(o, v)) / o;
      candles[3][j] = (min(o, v) - l) / o;
      if (j)
        candles[4][j] = o / c[j - 1] - 1;
    }
    sum += v;
    sq += v * v;
    if (j >= n) {
      sum -= c[j - n];
      sq -= c[j - n] * c[j - n];
    }
    ema = j ? alpha * v + (1 - alpha) * ema : v;
    double tr = h - l;
    if (j) {
      double r = t.ret[j], old = j >= n ? t.ret[j - n] : 0;
      sr += r;
      sr -= old;
      sr2 += r * r;
      sr2 -= old * old;
      neg += min(0., r) * min(0., r);
      neg -= min(0., old) * min(0., old);
      double d = v - c[j - 1];
      int period = min(j, n);
      plus += (max(d, 0.) - plus) / period;
      minus += (max(-d, 0.) - minus) / period;
      tr = max(tr, max(abs(h - c[j - 1]), abs(l - c[j - 1])));
      ups += (d > 0);
      if (j > n)
        ups -= c[j - n] > c[j - n - 1];
    }
    atr += (tr - atr) / min(n, j + 1);
    if (j < n - 1)
      continue;
    double ma = sum / n, hi = h, lo = l, peak = v;
    int below = 0;
    for (int z = j + 1 - n; z <= j; z++) {
      hi = max(hi, s.h[z]);
      lo = min(lo, s.l[z]);
      peak = max(peak, c[z]);
      below += c[z] <= v;
    }
    a[0][j] = ma;
    a[1][j] = ema;
    a[4][j] = atr;
    a[5][j] = hi;
    a[6][j] = lo;
    a[7][j] = hi - lo > 1e-9 ? (v - lo) / (hi - lo) : .5;
    {
      a[13][j] = v / ma - 1;
      a[14][j] = v / ema - 1;
    }
    a[16][j] = sqrt(max(0., (sq - sum * ma) / n));
    a[17][j] = 4 * a[16][j] / ma;
    a[20][j] = v / peak - 1;
    a[21][j] = double(below) / n;
    if (j < n)
      continue;
    a[2][j] = v / c[j - n] - 1;
    a[3][j] = plus + minus == 0 ? 50 : 100 * plus / (plus + minus);
    double travel = 0;
    for (int z = j - n + 1; z <= j; z++)
      travel += abs(c[z] - c[z - 1]);
    a[8][j] = travel > 1e-9 ? abs(v - c[j - n]) / travel : 0;
    a[9][j] = sqrt(max(0., sr2 / n - sr / n * (sr / n))) * (sqrt(252.) * 100);
    a[10][j] = sqrt(max(0., neg / n)) * (sqrt(504.) * 100);
    {
      a[11][j] = ma - a[0][j - 1];
      a[12][j] = ema - a[1][j - 1];
      a[15][j] = double(ups) / n;
    }
    a[18][j] = v / a[5][j - 1] - 1;
    a[19][j] = v / a[6][j - 1] - 1;
  }
  if (n == 2)
    for (int k = 0; k < 5; k++)
      emit(k, int(k == 4), candles[k]);
  for (int k = 0; k < 22; k++) {
    bool lag = k == 2 || k == 3 || (k >= 8 && k <= 12) || k == 15 || k == 18 || k == 19;
    emit(6 + k, n - 1 + int(lag), a[k]);
  }
}
inline void stock(const Stock &s, const Trend &t, int n, Summary *to, Summary *fixed) {
  stockValues(s, t, n, [&](int k, int first, const double *x) {
    record(s, first, x, (k < 6 ? fixed[k] : to[k - 6]).data());
  });
}
struct Entry {
  double ret;
  int id;
};
template <class Emit> void breadthValues(const Data &data, int n, Emit emit) {
  double num[4][N]{}, den[4][N]{}, v[6][N];
  int ns = stocks.size();
  vector<double> ranks(ns * N, NAN);
  for (int i = 0; i < ns; i++) {
    auto &s = stocks[i];
    auto &c = s.c;
    double sum = 0;
    for (int j = 0; j < s.n; j++) {
      int d = data.trends[i].days[j];
      if (n == 2 && j) {
        num[0][d] += c[j] > c[j - 1];
        den[0][d]++;
      }
      if (j >= n)
        sum += c[j] - c[j - n];
      else
        sum += c[j];
      if (j >= n - 1) {
        num[1][d] += c[j] > sum / n;
        den[1][d]++;
      }
      if (j < n)
        continue;
      double hi = c[j - n];
      for (int z = j - n + 1; z < j; z++)
        hi = max(hi, c[z]);
      num[2][d] += c[j] > hi;
      den[2][d]++;
      double r = c[j] / c[j - n] - 1;
      num[3][d] += r;
      den[3][d]++;
      ranks[d * ns + i] = r;
    }
  }
  vector<Entry> w;
  w.reserve(ns);
  for (int d = 0; d < N; d++) {
    for (int k = n == 2 ? 0 : 1; k < 4; k++) {
      if (!den[k][d] && d >= 250)
        fail("market denominator");
      if (den[k][d])
        num[k][d] /= den[k][d];
    }
    double *x = ranks.data() + d * ns;
    w.clear();
    for (int i = 0; i < ns; i++)
      if (isfinite(x[i]))
        w.push_back({x[i], i});
    sort(w.begin(), w.end(), [](Entry a, Entry b) { return a.ret < b.ret; });
    for (int i = 0; i < w.size();) {
      int j = i + 1;
      while (j < w.size() && w[j].ret == w[i].ret)
        j++;
      double rank = double(j) / w.size();
      for (; i < j; i++)
        x[w[i].id] = rank;
    }
  }
  for (int i = 0; i < ns; i++) {
    auto &s = stocks[i];
    for (int j = 0; j < s.n; j++) {
      int d = data.trends[i].days[j];
      for (int k = 0; k < 3; k++)
        v[k][j] = num[k][d];
      v[3][j] = ranks[d * ns + i];
      if (j >= n)
        v[4][j] = s.c[j] / s.c[j - n] - 1 - num[3][d];
      if (j > n)
        v[5][j] = v[3][j] - v[3][j - 1];
    }
    if (n == 2)
      emit(i, 5, 0, v[0]);
    for (int j = 1; j < 6; j++)
      emit(i, 27 + j, j < 3 ? 0 : n + (j == 5), v[j]);
  }
}
void breadth(const Data &data, int n, Summary *to, Summary &up) {
  breadthValues(data, n, [&](int i, int k, int first, const double *x) {
    record(stocks[i], first, x, (k == 5 ? up : to[k - 28]).data());
  });
}
void compare(const Summary *a, const Summary *b, int n) {
  for (int i = 0; i < n; i++)
    for (int j = 0; j < 73; j++)
      checkmom(a[i][j], b[i][j], j);
}
int consecutive(int workers, const char *output, bool whole) {
  Data data;
  vector<Summary> results(6 + 27 * 239);
  int grid[] = {2, 17, 120, 240};
  int num = whole ? 239 : 4;
  double start = now();
  launch(workers, num, [&](int j, int) {
    int n = whole ? 2 + j : grid[j];
    Summary *rows = results.data() + 6 + (n - 2) * 27;
    for (int i = 0; i < stocks.size(); i++)
      stock(stocks[i], data.trends[i], n, rows, results.data());
    breadth(data, n, rows + 22, results[5]);
  });
  compare(results.data(), data.local, 5);
  compare(results.data() + 5, data.market, 1);
  for (int i = 0; i < 4; i++) {
    auto *x = results.data() + 6 + (grid[i] - 2) * 27;
    compare(x, data.local + 5 + i * 22, 22);
    compare(x + 22, data.market + 1 + i * 5, 5);
  }
  if (whole) {
    for (auto &z : results)
      for (auto &m : z)
        if (!m.n || m.pos < 0 || m.pos > m.n || !isfinite(m.sum) || !isfinite(m.sq) || m.lo > m.hi)
          fail("column verification");
    ofstream f(output, ios::binary | ios::trunc);
    f.exceptions(ios::failbit | ios::badbit);
    f.write((char *)results.data(), sizeof(Summary) * results.size());
    f.close();
  }
  printf("features %d periods %.3fs reference %.3g\n", num, now() - start, maxDelta);
  return 0;
}
} // namespace feature
