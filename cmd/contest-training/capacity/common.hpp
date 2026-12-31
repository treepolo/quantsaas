#pragma once
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <psapi.h>
#include <immintrin.h>
#include <cstdio>
#include <cstdlib>
#include <cmath>
#include <algorithm>
#include <chrono>
#include <vector>
#include <condition_variable>
#include <mutex>
#include <filesystem>
#include <memory>
#include <array>
#include <string>
#include <thread>
#include <atomic>
#include <fstream>
#include <iostream>
#include <cassert>
#include <bit>
#include <cstdint>
using namespace std;
using Clock = chrono::steady_clock;
double now() {
  return chrono::duration<double>(Clock::now().time_since_epoch()).count();
}
[[noreturn]] void fail(const string &s) {
  fprintf(stderr, "%s\n", s.c_str());
  exit(2);
}
size_t freeMB() {
  MEMORYSTATUSEX x{sizeof(x)};
  if (!GlobalMemoryStatusEx(&x))
    fail("system memory");
  return x.ullAvailPhys >> 20;
}
void protect(int limit = 512) {
  auto job = CreateJobObjectW(nullptr, nullptr);
  JOBOBJECT_EXTENDED_LIMIT_INFORMATION z = {};
  z.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_PROCESS_MEMORY;
  z.ProcessMemoryLimit = size_t(limit) << 20;
  if (!job || !SetInformationJobObject(job, JobObjectExtendedLimitInformation, &z, sizeof(z)) ||
      !AssignProcessToJobObject(job, GetCurrentProcess()))
    fail("guard setup");
  if (freeMB() < 2304)
    fail("insufficient RAM to start");
  SetPriorityClass(GetCurrentProcess(), BELOW_NORMAL_PRIORITY_CLASS);
  thread([] {
    while (true) {
      Sleep(1000);
      if (freeMB() < 2048) {
        fprintf(stderr, "RAM guard\n");
        TerminateProcess(GetCurrentProcess(), 9);
      }
    }
  }).detach();
}
void peaks() {
  PROCESS_MEMORY_COUNTERS m{sizeof(m)};
  if (!GetProcessMemoryInfo(GetCurrentProcess(), &m, sizeof(m)))
    fail("RAM counter");
  printf("peakWS=%.1fMiB peakCommit=%.1fMiB\n", m.PeakWorkingSetSize / 1048576.,
         m.PeakPagefileUsage / 1048576.);
}
struct Stock {
  int n, start;
  vector<double> c, o, h, l;
  vector<uint16_t> ids;
  int cut[73];
};
struct Moment {
  int64_t n, pos;
  double sum, sq, lo, hi;
};
static_assert(sizeof(Moment) == 48);
struct Ref {
  int f, s, g;
  Moment m[2][73];
};
vector<Stock> stocks;
vector<Ref> refs;
void tape(bool all = false) {
  ifstream in(".cache/fast2/tape.bin", ios::binary);
  in.exceptions(ios::failbit | ios::badbit);
  auto get = [&](auto *x, int n = 1) { in.read((char *)x, sizeof(*x) * n); };
  char id[65] = {};
  get(id, 64);
  if (string(id) != "e84e0e615ee20192daefa21577568de15d6982940755dca335128bcf308a48ff")
    fail("wrong job");
  int n;
  get(&n);
  if (n != 1707)
    fail("count");
  stocks.resize(n);
  int bars = 0, train = 0, visits = 0;
  for (auto &s : stocks) {
    get(&s.n);
    get(&s.start);
    if (s.n < 1 || s.n > 1478 || s.start > 250 || s.start < 0 || s.start > s.n)
      fail("range");
    s.c.resize(s.n);
    get(s.c.data(), s.n);
    if (all) {
      for (auto t : {&s.o, &s.h, &s.l}) {
        t->resize(s.n);
        get(t->data(), s.n);
      }
    } else
      in.seekg(s.n * 24, ios::cur);
    bars += s.n;
    train += s.n - s.start;
    s.ids.reserve(3000);
    for (int j = 0; j < 72; j++) {
      int k;
      get(&k);
      if (k < 0 || k > s.n)
        fail("offset");
      visits += k;
      auto at = s.ids.size();
      s.cut[j] = at;
      s.ids.resize(at + k);
      if (k) {
        get(s.ids.data() + at, k);
        if (!is_sorted(s.ids.begin() + at, s.ids.end()) || s.ids[at] < s.start || s.ids.back() >= s.n ||
            adjacent_find(s.ids.begin() + at, s.ids.end()) != s.ids.end())
          fail("position");
      }
    }
    s.cut[72] = s.ids.size();
  }
  if (bars != 2219604 || train != 1873975 || visits != 2485166)
    fail("tape");
  get(&n);
  if (n != 12)
    fail("checks");
  refs.resize(n);
  for (auto &r : refs) {
    get(&r.f);
    get(&r.s);
    get(&r.g);
    get(r.m[0], 73);
    get(r.m[1], 73);
  }
}
static double maxDelta = 0;
void checkmom(Moment a, Moment b, int role) {
  if (a.pos != b.pos || a.n != b.n) {
    fprintf(stderr, "role=%d count mismatch %lld vs %lld positive %lld vs %lld\n", role, a.n, b.n, a.pos,
            b.pos);
    fail("bad counts");
  }
  auto same = [&](double x, double y, double scale) {
    double diff = fabs(x - y) / max(1., scale);
    if (!isfinite(x) || diff > 1e-10)
      fail("bad moment");
    maxDelta = max(maxDelta, diff);
  };
  same(a.lo, b.lo, fabs(b.lo));
  same(a.hi, b.hi, fabs(b.hi));
  same(a.sum, b.sum, sqrt(b.n * b.sq));
  same(a.sq, b.sq, b.sq);
}
template <class F> double launch(int workers, int n, F f) {
  atomic<int> counter = 0;
  double t = now();
  vector<thread> ts;
  for (int j = 0; j < workers; j++)
    ts.emplace_back([&, j] {
      for (;;) {
        int i = counter.fetch_add(1);
        if (i >= n)
          break;
        f(i, j);
      }
    });
  for (auto &t : ts)
    t.join();
  return now() - t;
}
