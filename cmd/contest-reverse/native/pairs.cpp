#include "events.hpp"
#include "../../contest-training/capacity/signs.hpp"
namespace {
using namespace study;
using namespace span2;
struct TrainingPage {
  cl::ptr blocks, begins, bounds;
  int num;
};
string source(const char *path) {
  ifstream f(path);
  if (!f)
    fail("kernel");
  return string((istreambuf_iterator<char>(f)), {});
}
using Panel = array<array<Both, 2>, 239>;
struct GPU : Gpu {
  vector<TrainingPage> extra;
  cl::ptr pack, score, combine, packed, parts2, total2, ranks;
  GPU(Label &d)
      : Gpu(source("cmd/contest-reverse/native/score.h") + "\n" +
                source("cmd/contest-reverse/native/cross.cl"),
            110000) {
    int longest = 0, biggest = 0;
    pack = cl::kernel("packEvents");
    score = cl::kernel("score");
    combine = cl::kernel("combine");
    ranks = cl::upload(d.ranks);
    for (auto &p : pages) {
      int first = d.from[p.low], last = d.from[p.high];
      vector<Mask> rows(d.blocks.begin() + first, d.blocks.begin() + last);
      vector<int> at, lim;
      for (int i = p.low; i < p.high; i++) {
        lim.push_back(d.from[i] - first);
        for (int j = d.from[i]; j < d.from[i + 1]; j++)
          at.push_back(d.offset[i] + d.blocks[j].start - p.offset);
      }
      lim.push_back(last - first);
      if (at.size() != rows.size() || at.empty())
        fail("page shape");
      extra.push_back({cl::upload(rows), cl::upload(at), cl::upload(lim), last - first});
      longest = max(longest, last - first);
      biggest = max(biggest, p.high - p.low);
    }
    packed = cl::buf(size_t(longest) * 4 * 240 * 4);
    parts2 = cl::buf(size_t(biggest) * 4 * 240 * sizeof(Record));
    total2 = cl::buf(sizeof(Panel));
  }
  void analyse(Raw &r, Panel &out) {
    for (size_t k = 0; k < pages.size(); k++) {
      auto &p = pages[k];
      auto &e = extra[k];
      signs(p, r.l, r.d, r.eps);
      int num = p.high - p.low;
      cl::run(pack, e.num * 256, 128, flags, e.blocks, e.begins, packed, r.l, e.num);
      cl::run(score, num * 1024, 128, packed, e.blocks, e.bounds, p.ptr, ranks, parts2, r.l, e.num,
              p.offset);
      cl::run(combine, 1024, 128, parts2, total2, num, int(k != 0));
    }
    cl::ptr event = nullptr;
    cl::ok(cl::EnqueueReadBuffer(cl::queue, total2, 0, 0, sizeof(Panel), &out, 0, 0, &event));
    cl::ok(cl::SetEventCallback(event, 0, ready, signal));
    cl::ok(cl::Flush(cl::queue));
    if (WaitForSingleObject(signal, 60000) != WAIT_OBJECT_0)
      fail("GPU timeout");
    cl::ok(cl::ReleaseEvent(event));
    for (auto &z : out)
      for (auto &a : z)
        for (auto &v : a)
          verify(v);
  }
};
struct OutputRow {
  Both sma, dif;
  Panel macd;
};
static_assert(sizeof(OutputRow) == 480 * 2 * 208);
// Stream sequential pair chunks. The next DIF and the two simple crossings
// are ready while the GPU reduces the previous pair's 239 signal periods.
void spreads(Raw &r, const Label &data, OutputRow &result) {
  result.sma = Both{};
  result.dif = Both{};
  int l = r.l, f = r.f;
  for (int i = 0; i < stocks.size(); i++) {
    auto &c = stocks[i].c;
    int n = stocks[i].n;
    if (n <= l)
      continue;
    double sma[1478];
    double a = 0, b = 0;
    for (int j = 0; j < f; j++)
      a += c[j];
    for (int j = f; j < l; j++)
      a += c[j] - c[j - f];
    for (int j = 0; j < l; j++)
      b += c[j];
    sma[l - 1] = a / f - b / l;
    for (int j = l; j < n; j++) {
      a += c[j] - c[j - f];
      b += c[j] - c[j - l];
      sma[j] = a / f - b / l;
    }
    scan(data, i, l - 1, sma, result.sma);
    scan(data, i, l - 1, &r.d[r.off[i]], result.dif);
  }
  for (auto &z : {&result.sma, &result.dif})
    for (auto &v : *z)
      verify(v);
}
void oracle(Raw &r, const Label &data, OutputRow &result, int g) {
  int k = r.l + g - 2;
  array<Both, 2> check{};
  for (int i = 0; i < stocks.size(); i++) {
    int n = stocks[i].n;
    if (n <= k + 1)
      continue;
    double x[1478], h[1478];
    const double *d = &r.d[r.off[i]];
    double s = 0;
    for (int j = r.l - 1; j <= k; j++)
      s += d[j];
    s /= g;
    for (int j = k; j < n; j++) {
      if (j > k)
        s += (d[j] - s) * 2 / (g + 1);
      x[j] = s;
      h[j] = d[j] - s;
    }
    scan(data, i, k, x, check[0]);
    scan(data, i, k, h, check[1]);
  }
  for (int p = 0; p < 2; p++)
    for (int w = 0; w < 2; w++) {
      Answer a = check[p][w], b = result.macd[g - 2][p][w];
      for (int i = 0; i < 3; i++) {
        if (abs(a.record.expected[i] - b.record.expected[i]) > .01)
          fail("expectation");
        a.record.expected[i] = b.record.expected[i] = 0;
      }
      if (memcmp(&a, &b, sizeof(Answer))) {
        fprintf(stderr, "parity f=%d l=%d g=%d col=%d way=%d actual=%u expected=%u\n", r.f, r.l, g, p, w,
                b.record.total, a.record.total);
        fail("mismatch");
      }
    }
}
struct Slot {
  Raw raw;
  OutputRow row;
  mutex m;
  condition_variable cv;
  int state = 0;
  void wait(int i) {
    unique_lock lk(m);
    cv.wait(lk, [&] { return i == 1 ? state >= 1 : state == i; });
  }
  void set(int i) {
    {
      lock_guard lk(m);
      state = i;
    }
    cv.notify_all();
  }
};
} // namespace
int main(int argc, char **argv) {
  double start = now();
  protect();
  tape();
  if (argc != 2)
    fail("pilot or full");
  bool small = string(argv[1]) == "pilot";
  if (!small && string(argv[1]) != "full")
    fail("purpose");
  if (filesystem::space(base).available < (uint64_t(10) << 30))
    fail("disk space");
  Label data;
  GPU gpu(data);
  vector<disk::Pair> jobs;
  if (small) {
    for (auto &r : refs)
      jobs.push_back({r.f, r.s});
  } else {
    jobs = disk::list();
  }
  auto stem = [](int i) { return base + "cross" + to_string(i / disk::batch) + ".bin"; };
  int first = 0;
  if (!small) {
    while (first < jobs.size() && filesystem::exists(stem(first))) {
      int n = min(disk::batch, int(jobs.size()) - first);
      if (filesystem::file_size(stem(first)) != n * sizeof(OutputRow))
        fail("partial pair group");
      first += n;
    }
  }
  constexpr int slots = 2;
  auto ring = make_unique<Slot[]>(slots);
  thread producer([&] {
    for (int i = first; i < jobs.size(); i++) {
      auto &slot = ring[i % slots];
      slot.wait(0);
      auto [f, l] = jobs[i];
      fill(slot.raw, f, l);
      slot.set(1);
      spreads(slot.raw, data, slot.row);
      slot.set(2);
    }
  });
  unique_ptr<disk::Write> out;
  int checked = 0;
  for (int i = first; i < jobs.size(); i++) {
    auto &slot = ring[i % slots];
    slot.wait(1);
    gpu.analyse(slot.raw, slot.row.macd);
    slot.wait(2);
    if (small) {
      oracle(slot.raw, data, slot.row, refs[i].g);
      checked++;
    } else {
      if (i % disk::batch == 0)
        out = make_unique<disk::Write>(stem(i));
      out->append(&slot.row, sizeof(OutputRow));
      if ((i + 1) % disk::batch == 0 || i + 1 == jobs.size())
        out->commit((i % disk::batch + 1) * sizeof(OutputRow));
    }
    slot.set(0);
  }
  producer.join();
  printf("pairs=%d reused=%d cpu_checks=%d opencl=%.1fMiB seconds=%.3f\n", int(jobs.size()), first,
         checked, cl::alloc / 1048576., now() - start);
  peaks();
}
