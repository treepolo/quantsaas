#include "storage.hpp"
#include "vext.hpp"
#include "signs.hpp"

namespace {
using namespace span2;
constexpr int slots = 5;
// Each slot passes from a CPU worker to the GPU after DIF is ready.
// The worker continues with extrema and singular poles in parallel.
// Only the writer can release the slot, after both complete.
struct Slot {
  Raw raw;
  Output result{};
  mutex mu;
  condition_variable cv;
  Counts hits{};
  int at;
  bool cpu = false, gpu = false;
  void complete(bool &flag) {
    {
      lock_guard lock(mu);
      flag = true;
    }
    cv.notify_all();
  }
  void wait(int target) {
    unique_lock lock(mu);
    cv.wait(lock, [&] { return at == target; });
  }
  void publish(int stage) {
    {
      lock_guard lock(mu);
      at = stage;
    }
    cv.notify_all();
  }
};
struct Checks {
  Moment dual[4][2][73];
  int singles = 0, doubles = 0;
  Checks() {
    ifstream f(".cache/fast2/columns.bin", ios::binary);
    f.exceptions(ios::badbit | ios::failbit);
    f.seekg(-streamoff(sizeof(dual)), ios::end);
    f.read((char *)dual, sizeof(dual));
  }
  uint32_t valid[479][roles]{};
  void census() {
    for (auto &s : stocks) {
      for (int b = 0; b < 72; b++)
        for (int i = s.cut[b]; i < s.cut[b + 1]; i++)
          valid[min(478, int(s.ids[i]))][b]++;
      for (int i = s.start; i < s.n; i++)
        valid[min(478, i)][72]++;
    }
    for (int k = 477; k >= 0; k--)
      for (int b = 0; b < roles; b++)
        valid[k][b] += valid[k + 1][b];
  }
  void check(int f, int l, Output &out, const Counts &hits) {
    for (int j = 0; j < 239; j++)
      for (int b = 0; b < 73; b++) {
        auto &m = out.records[j][b];
        m.pos = hits[b * 240 + j][0];
        m.hpos = hits[b * 240 + j][1];
        auto n = valid[l + j][b];
        auto &e = m.ends;
        if (m.pos > n || m.hpos > n || e.slo > e.shi || e.hlo > e.hhi ||
            !isfinite(e.slo + e.shi + e.hlo + e.hhi))
          fail("bad count or extrema");
        if (j + 2 == f || j + 2 == l) {
          auto &v = out.singular[j + 2 == l];
          auto &p = v[0][b];
          auto &q = v[1][b];
          p.n = q.n = n;
          p.pos = m.pos;
          q.pos = m.hpos;
          p.lo = e.slo;
          p.hi = e.shi;
          q.lo = e.hlo;
          q.hi = e.hhi;
          if (!isfinite(p.sum + p.sq + q.sum + q.sq) || p.sq < 0 || q.sq < 0)
            fail("invalid coincident pole");
        }
      }
    for (auto &r : refs)
      if (f == r.f && l == r.s) {
        for (int b = 0; b < 73; b++) {
          auto &m = out.records[r.g - 2][b];
          auto &e = m.ends;
          auto &p = r.m[0][b];
          auto &q = r.m[1][b];
          if (p.pos != m.pos || q.pos != m.hpos || p.lo != e.slo || p.hi != e.shi || q.lo != e.hlo ||
              q.hi != e.hhi)
            fail("Go sign or extreme mismatch");
          if (r.g == f || r.g == l)
            for (int j = 0; j < 2; j++)
              checkmom(out.singular[r.g == l][j][b], r.m[j][b], b);
        }
        ++singles;
      }
    constexpr disk::Pair spans[] = {{2, 3}, {12, 26}, {90, 120}, {239, 240}};
    for (int i = 0; i < 4; i++)
      if (f == spans[i].f && l == spans[i].l) {
        for (int j = 0; j < 2; j++)
          for (int b = 0; b < 73; b++)
            checkmom(out.spread[j][b], dual[i][1 - j][b], b);
        ++doubles;
      }
  }
};
} // namespace
int main(int argc, char **argv) {
  const double start = now();
  protect();
  disk::setup(argc, argv);
  tape();
  Checks control;
  control.census();
  auto work = disk::list();
  Gpu gpu;
  auto ring = make_unique<Slot[]>(slots);
  for (int i = 0; i < slots; i++)
    ring[i].at = i * 3;
  atomic<int> cursor = 0;
  constexpr int jobs = 3;
  vector<thread> pool;
  double cpu[jobs] = {};
  for (int j = 0; j < jobs; j++)
    pool.emplace_back([&, j] {
      SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_BELOW_NORMAL);
      for (;;) {
        int i = cursor.fetch_add(1);
        if (i >= work.size())
          break;
        auto &p = work[i];
        auto &s = ring[i % slots];
        s.wait(i * 3);
        auto t = now();
        fill(s.raw, p.f, p.l);
        s.publish(3 * i + 1);
        combinedEdges(s.raw, s.result);
        companions(s.raw, s.result);
        cpu[j] += now() - t;
        s.complete(s.cpu);
      }
    });
  double onDevice = 0, writing = 0;
  uint64_t bytes = 0;
  thread writeback([&] {
    for (int first = 0; first < work.size(); first += disk::batch) {
      int stop = min(int(work.size()), first + disk::batch);
      disk::Write file(disk::root + "edges" + to_string(first / disk::batch) + ".bin");
      for (int i = first; i < stop; i++) {
        auto &s = ring[i % slots];
        auto p = work[i];
        {
          unique_lock lock(s.mu);
          s.cv.wait(lock, [&] { return s.cpu && s.gpu; });
          s.cpu = s.gpu = false;
        }
        auto &out = s.result;
        control.check(p.f, p.l, out, s.hits);
        auto t = now();
        file.append(&out, sizeof(out));
        writing += now() - t;
        s.publish((i + slots) * 3);
      }
      auto t = now();
      file.commit(uint64_t(stop - first) * sizeof(Output));
      bytes += file.bytes;
      writing += now() - t;
    }
  });
  SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_ABOVE_NORMAL);
  for (int i = 0; i < work.size(); i++) {
    auto &s = ring[i % slots];
    s.wait(3 * i + 1);
    auto t = now();
    gpu.run(work[i].l, s.raw.d, s.raw.eps, s.hits);
    onDevice += now() - t;
    s.complete(s.gpu);
  }
  for (auto &t : pool)
    t.join();
  writeback.join();
  if (control.singles < 12 || control.doubles < 4)
    fail("incomplete reference");
  double dt = now() - start;
  printf(
      "pairs=%zu triples=%zu wall=%.3fs cpu=%.3fs gpu=%.3fs io=%.3fs vram=%.2fMiB bytes=%llu err=%.3g\n",
      work.size(), work.size() * 239, dt, (cpu[0] + cpu[1] + cpu[2]) / jobs, onDevice, writing,
      cl::alloc / 1048576., (unsigned long long)bytes, maxDelta);
  peaks();
}
