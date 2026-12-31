#include "storage.hpp"
#include "merge.hpp"
#include <barrier>
#include "near.hpp"
using namespace alg;

namespace {
// A fast or slow period identical to the signal is handled by pairs.cpp.
vector<int> signals() {
  if (disk::pilot)
    return {2, 3, 9, 47, 116, 173, 239, 240, 23};
  vector<int> order;
  for (int j = 0; j < 239; j++)
    order.push_back(2 + ((j * 79) % 239));
  return order;
}
string nameOf(int g) {
  return disk::root + "correction" + to_string(g) + ".bin";
}

void correct(int nj, const vector<int> &order) {
  auto panel = make_unique<Input[]>(Panel);
  vector<unique_ptr<Transform>> work(nj * 2);
  for (int first = 0; first < order.size(); first += nj * 2) {
    int count = min(nj * 2, int(order.size()) - first);
    for (int j = 0; j < count; j++)
      work[j] = make_unique<Transform>(order[first + j]);
    barrier fence(nj);
    vector<thread> pool;
    for (int j = 0; j < nj; j++) {
      pool.emplace_back([&, j] {
        SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_BELOW_NORMAL);
        for (int b = 0; b < stocks.size(); b += Panel) {
          int n = min(Panel, int(stocks.size()) - b);
          for (int a = j; a < n; a += nj)
            panel[a].setup(stocks[b + a]);
          fence.arrive_and_wait();
          for (int a = j; a < count; a += nj)
            work[a]->run(panel.get(), n);
          fence.arrive_and_wait();
        }
      });
    }
    for (auto &t : pool)
      t.join();
    for (int j = 0; j < count; j++) {
      auto &v = work[j];
      disk::Write out(nameOf(v->g));
      for (int l = 240; l >= 3; l--)
        out.append(v->totals.data() + index(l) * 3 * Roles, stride(l) * 3 * Roles * 8);
      out.commit(v->totals.size() * 8, true);
      v.reset();
    }
  }
}
using Counts = array<uint32_t, Roles>;
struct Reader {
  static constexpr int cap = 1192 << 10;
  vector<char> block;
  ifstream in;
  void open(int g) {
    block.resize(cap);
    in.rdbuf()->pubsetbuf(block.data(), cap);
    in.exceptions(ios::failbit | ios::badbit);
    in.open(nameOf(g), ios::binary);
  }
};
// All signals were serialized in descending slow-period order. Streaming
// descending k therefore reads each file forward once and keeps memory bounded.
void finish(const vector<int> &order) {
  vector<Reader> input(241);
  for (int g : order)
    input[g].open(g);
  ifstream gram(".cache/fast2/gram.bin", ios::binary);
  gram.exceptions(ios::badbit | ios::failbit);
  vector<double> row(lenG(478) * Roles), aux(240 * 3 * Roles);
  vector<Values> buf(4096 * Roles);
  size_t entries = 0, buffered = 0;
  disk::Write out(disk::root + "moments.bin");
  direct::Window nearGrid(order);
  size_t recovered = 0;
  int matched = 0;
  auto flush = [&] {
    if (buffered)
      out.append(buf.data(), buffered * sizeof(Values) * Roles);
    buffered = 0;
  };
  for (int k = MaxK; k >= FirstK; k--) {
    nearGrid.move(k);
    int minl = max(3, k + 2 - 240), maxl = min(240, k);
    bool needed = false;
    for (int l = minl; l <= maxl; l++)
      if (input[k + 2 - l].in.is_open()) {
        needed = true;
        break;
      }
    if (!needed)
      continue;
    if (disk::pilot)
      gram.seekg(gramOffset(k));
    gram.read((char *)row.data(), lenG(k) * Roles * 8);
    Counts counts;
    for (int b = 0; b < Roles; b++) {
      double n = row[b * lenG(k)];
      if (!(n > 0 && n <= 1873975 && n == floor(n)))
        fail("bad count");
      counts[b] = uint32_t(n);
    }
    flush();
    out.append(counts.data(), sizeof(counts));
    for (int l = maxl; l >= minl; l--) {
      int g = k + 2 - l;
      auto &in = input[g].in;
      if (!in.is_open())
        continue;
      const int n = stride(l);
      in.read((char *)aux.data(), n * 3 * Roles * 8);
      if (g == l)
        continue;
      for (int f = 2; f < l; f++) {
        if (f == g)
          continue;
        auto *dst = buf.data() + buffered * Roles;
        if (direct::use(f, l, g)) {
          auto &results = nearGrid.get(f, l, g);
          for (int b = 0; b < Roles; b++) {
            auto v = results[b];
            if (!(v.yy >= 0 && v.hh >= 0 && isfinite(v.yy + v.hh + v.y + v.h)))
              fail("invalid direct moments");
            dst[b] = v;
          }
          recovered++;
        } else
          for (int b = 0; b < Roles; b++) {
            auto *p = aux.data() + b * n * 3 + f - 2;
            auto v = solve(row.data() + b * lenG(k), k, f, l, g, p[0], p[n], p[2 * n]);
            if (!isfinite(v.yy + v.hh + v.y + v.h) || v.yy < 0 || v.hh < 0)
              fail("invalid moment");
            dst[b] = v;
          }
        for (auto &r : refs)
          if (f == r.f && l == r.s && g == r.g) {
            for (int b = 0; b < Roles; b++) {
              auto a = r.m[0][b], c = r.m[1][b];
              a.n = c.n = counts[b];
              a.sum = dst[b].y;
              a.sq = dst[b].yy;
              c.sum = dst[b].h;
              c.sq = dst[b].hh;
              checkmom(a, r.m[0][b], b);
              checkmom(c, r.m[1][b], b);
            }
            matched++;
          }
        entries++;
        if (++buffered == 4096)
          flush();
      }
    }
  }
  flush();
  for (int g : order) {
    auto &in = input[g].in;
    if (in.tellg() != streamoff(index(241) * 3 * Roles * 8))
      fail("short input");
    in.close();
  }
  int expected = 0;
  for (auto &r : refs)
    expected += r.g != r.s && r.g != r.f;
  if (matched != expected)
    fail("incomplete reference");
  if (!disk::pilot && entries != disk::regular)
    fail("incomplete grid");
  out.commit(entries * sizeof(Values) * Roles + (MaxK - FirstK + 1) * sizeof(Counts));
  printf("near=%zu ", recovered);
  printf("regular=%zu bytes=%llu checked=%d err=%.3g ", entries, (unsigned long long)out.bytes, matched,
         maxDelta);
}
} // namespace
int main(int argc, char **argv) {
  auto t = now();
  protect();
  disk::setup(argc, argv);
  tape();
  auto order = signals();
  // Pilot-only reassembly is allowed with the same nine validated correction files.
  if (!disk::pilot || !filesystem::exists(nameOf(2)))
    correct(3, order);
  auto u = now();
  finish(order);
  printf("correct=%.3fs merge=%.3fs total=%.3fs\n", u - t, now() - u, now() - t);
  peaks();
}
