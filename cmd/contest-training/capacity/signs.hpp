#pragma once
#include "ocl.hpp"
using Counts = array<array<unsigned, 2>, 73 * 240>;
struct Gpu {
  struct Page {
    int low, high, offset, n, pieces;
    cl::ptr ptr, idx, seg, start, from;
  };
  vector<Page> pages;

  cl::ptr splitInput, split, classify, certify, partial, finish, input, flags, bounds, uncertain, parts,
      total;
  cl::ptr ctrl;
  unsigned zero = 0;
  HANDLE signal = CreateEventW(nullptr, FALSE, FALSE, nullptr);
  static void ready(cl::ptr, int status, void *event) {
    if (status < 0 || !SetEvent(event))
      fail("GPU completion");
  }
  explicit Gpu(const string &extension = {}, int pageLimit = 380000) {
    ifstream file("cmd/contest-training/capacity/signs.cl");
    if (!file)
      fail("missing OpenCL source");
    string s((istreambuf_iterator<char>(file)), {});
    cl::init(s + "\n" + extension);
    classify = cl::kernel("classify");
    certify = cl::kernel("certify");
    partial = cl::kernel("partial");
    finish = cl::kernel("finish");
    int size = 0, maxbars = 0, maxstock = 0, maxpiece = 0;
    for (int l = 0; l < stocks.size();) {
      int h = l, offset = size;
      vector<int> ptr = {0};
      vector<unsigned> idx;
      vector<array<unsigned, 2>> seg;
      vector<int> start;
      while (h < stocks.size() && ptr.back() + stocks[h].n < pageLimit) {
        ptr.push_back(ptr.back() + stocks[h].n);
        h++;
      }
      vector<int> from;
      for (int i = l; i < h; i++)
        from.push_back(ptr[i - l] + stocks[i].start);
      for (int b = 0; b < 73 && extension.empty(); b++) {
        start.push_back(seg.size());
        size_t at = idx.size();
        for (int i = l; i < h; i++) {
          auto &st = stocks[i];
          int base = ptr[i - l];
          auto push = [&](int t) { idx.push_back((unsigned(t) << 21) | (base + t)); };
          if (b == 72)
            continue;
          else
            for (int q = st.cut[b]; q < st.cut[b + 1]; q++)
              push(st.ids[q]);
        }
        for (size_t j = at; j < idx.size(); j += 512)
          seg.push_back({(unsigned)j, (unsigned)min(idx.size(), j + 512)});
      }
      start.resize(73, 0);
      start.push_back(seg.size());
      // Tiny training batches can have no anchors. Keep a non-empty device
      // allocation with zero observations for those empty buckets.
      if (idx.empty())
        idx.push_back(0);
      if (seg.empty())
        seg.push_back({0, 0});
      pages.push_back({l, h, offset, ptr.back(), (int)seg.size(), cl::upload(ptr), cl::upload(idx),
                       cl::upload(seg), cl::upload(start), cl::upload(from)});
      maxbars = max(maxbars, ptr.back());
      maxstock = max(maxstock, h - l);
      maxpiece = max(maxpiece, int(seg.size()));
      size += ptr.back();
      l = h;
    }

    input = cl::buf(maxbars * 8);
    split = cl::buf(maxbars * 8);
    splitInput = cl::kernel("splitInput");
    bounds = cl::buf(maxstock * 4);
    ctrl = cl::buf(maxstock * 240 * 4);
    uncertain = cl::buf((maxstock * 240 + 1) * 4);
    flags = cl::buf(maxbars * 240);
    parts = cl::buf(maxpiece * 240 * 4);
    total = cl::buf(sizeof(Counts));
  }
  void signs(const Page &p, int slow, const vector<double> &d, const vector<float> &eps) {
    int count = p.high - p.low;
    cl::ok(cl::EnqueueWriteBuffer(cl::queue, input, 0, 0, p.n * 8, d.data() + p.offset, 0, 0, 0));
    cl::ok(cl::EnqueueWriteBuffer(cl::queue, bounds, 0, 0, count * 4, eps.data() + p.low, 0, 0, 0));
    cl::ok(cl::EnqueueWriteBuffer(cl::queue, uncertain, 0, 0, 4, &zero, 0, 0, 0));
    cl::run(splitInput, (p.n + 127) & ~127, 128, input, split, p.n);
    cl::run(classify, count * 256, 128, input, p.ptr, bounds, flags, uncertain, slow, split, p.from,
            ctrl);
    cl::run(certify, 16384, 128, input, p.ptr, flags, uncertain, slow, p.from, ctrl);
  }
  void run(int slow, const vector<double> &d, const vector<float> &eps, Counts &out) {
    int add = 0;
    for (auto &p : pages) {
      int count = p.high - p.low;
      signs(p, slow, d, eps);
      cl::run(partial, p.pieces * 256, 128, flags, p.idx, p.seg, parts, slow);
      cl::run(finish, 73 * 256, 128, parts, p.start, total, add, ctrl, count);
      add = 1;
    }
    cl::ptr event = nullptr;
    cl::ok(cl::EnqueueReadBuffer(cl::queue, total, 0, 0, sizeof(Counts), &out, 0, 0, &event));
    cl::ok(cl::SetEventCallback(event, 0, ready, signal));
    cl::ok(cl::Flush(cl::queue));
    if (WaitForSingleObject(signal, 60000) != WAIT_OBJECT_0)
      fail("GPU timeout");
    cl::ok(cl::ReleaseEvent(event));
  }
};
