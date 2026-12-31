#pragma once
#include "../../contest-training/capacity/range.hpp"
#include "../../contest-training/capacity/storage.hpp"
#include "score.h"

namespace study {
const string base = "data/contest-training/1/reverse-v1/";
struct Bar {
  uint16_t day;
  uint8_t role, fate;
  uint flags;
  double o, h, l, c, rawOpen, rawClose;
};
static_assert(sizeof(Bar) == 56 && sizeof(Record) == 184 && sizeof(Answer) == 208);
struct Label {
  vector<Mask> blocks;
  vector<int> from, offset;
  vector<Ranks> ranks;
  vector<array<char, 5>> years;
  Label() {
    ifstream file(base + "labels.bin", ios::binary), bars(base + "bars.bin", ios::binary);
    file.exceptions(ios::failbit | ios::badbit);
    bars.exceptions(ios::failbit | ios::badbit);
    char check[65] = {};
    file.read(check, 64);
    if (string(check) != "e84e0e615ee20192daefa21577568de15d6982940755dca335128bcf308a48ff")
      fail("parent");
    unsigned char year[1478];
    file.read((char *)year, 1478);
    ranks.resize(2219604);
    for (int r = 0; r < 3; r++) {
      uint n;
      file.read((char *)&n, 4);
      if (!n || n > 100000)
        fail("rank length");
      vector<uint> mapping(n);
      file.read((char *)mapping.data(), n * 4);
      for (uint j = 1; j < n; j++) {
        if (mapping[j] >= ranks.size())
          fail("rank index");
        ranks[mapping[j]].value[r] = j;
      }
    }
    int t = 0;
    for (const auto &s : stocks) {
      from.push_back(blocks.size());
      offset.push_back(t);
      vector<Bar> b(s.n);
      bars.read((char *)b.data(), s.n * sizeof(Bar));
      for (int j = 0; j < s.n; j++) {
        if (b[j].c != s.c[j] || b[j].day >= 1478 || b[j].role >= 8 || b[j].fate > 4 ||
            (b[j].day < 250) != (j < s.start) || (j && b[j].day <= b[j - 1].day))
          fail("label input");
      }
      for (int j = max(1, s.start); j < s.n;) {
        int y = year[b[j].day] - 1;
        if (y < 0 || y >= 5)
          fail("training year");
        Mask m{};
        m.year = y;
        m.start = j;
        for (int z = 0; z < 32 && j < s.n && year[b[j].day] == 1 + y; z++, j++) {
          if (b[j - 1].day + 1 != b[j].day)
            continue;
          uint bit = 1u << z;
          m.valid |= bit;
          bool next = j + 1 < s.n && b[j].day + 1 == b[j + 1].day;
          if (next)
            m.known |= bit;
          bool complete = j + 5 < s.n && b[j + 5].day == b[j].day + 5;
          if (complete)
            m.full5 |= bit;
          for (int r = 0; r < 3; r++) {
            if (b[j].role & (1u << r))
              m.same[r] |= bit;
            if (b[j - 1].role & (1u << r))
              m.late[r] |= bit;
            if (complete)
              for (int a = 2; a <= 5; a++)
                if (b[j + a].role & (1u << r))
                  m.early[r] |= bit;
            if (!next)
              continue;
            auto &v = b[j + 1];
            if (v.role & (1u << r))
              m.hit[r] |= bit;
            else if (r == 0 ? (v.flags & 16) : r == 1 ? (v.flags & 32) : ((v.flags & 68) == 68))
              m.miss[r] |= bit;
          }
          if (next && b[j + 1].fate)
            m.fate[b[j + 1].fate - 1] |= bit;
        }
        blocks.push_back(m);
      }
      t += s.n;
    }
    from.push_back(blocks.size());
    offset.push_back(t);
    if (t != 2219604)
      fail("incomplete archive");
  }
};
using Both = array<Answer, 2>;
void verify(const Answer &a) {
  const auto &r = a.record;
  if (r.total > 1873975 || r.known > r.total || r.full5 > r.known ||
      r.fate[0] + r.fate[1] + r.fate[2] + r.fate[3] != r.hit[2])
    fail("trigger balance");
  for (int i = 0; i < 3; i++) {
    unsigned years = 0;
    for (auto &y : r.years)
      years += y[i];
    if (years != r.hit[i] || r.hit[i] > r.known || r.stocks[i] > min(1707u, r.hit[i]) ||
        r.early[i] > r.full5 || r.same[i] > r.total || r.late[i] > r.total || r.best[i] < a.more[i][0] ||
        a.more[i][0] < a.more[i][1] || !isfinite(r.expected[i]) || r.expected[i] > r.known + 1)
      fail("evidence balance");
  }
}

void scan(const Label &data, int stock, int first, const double *values, Both &dst) {
  Record obs[2] = {};
  Year year[2] = {};
  int last = -1;
  const Stock &s = stocks[stock];
  int off = data.offset[stock];
  first = max(first + 1, max(1, s.start));
  if (first >= s.n)
    return;
  for (int i = data.from[stock]; i < data.from[stock + 1]; i++) {
    auto &b = data.blocks[i];
    uint ready = readyBits(first - b.start);
    if (!ready)
      continue;
    if (last != b.year && last != -1) {
      for (int w = 0; w < 2; w++)
        endYear(&obs[w], &year[w], last);
    }
    last = b.year;
    int stop = (i + 1 == data.from[stock + 1] ? s.n : data.blocks[i + 1].start);
    uint state = 0;
    for (int j = max(b.start, first); j < stop; j++)
      state |= unsigned(values[j] > 0) << (j - b.start);
    uint prev = state << 1;
    if (first <= b.start)
      prev |= values[b.start - 1] > 0;
    else if (first < stop)
      prev |= uint(values[first - 1] > 0) << (first - b.start);
    uint change = (state ^ prev) & ready & b.valid;
    for (int w = 0; w < 2; w++)
      observe(&obs[w], &year[w], &b, data.ranks.data(), ready, change & (w ? prev : state),
              off + b.start);
  }
  for (int w = 0; w < 2; w++) {
    endYear(&obs[w], &year[w], last);
    mergeStock(&dst[w], &obs[w]);
  }
}
} // namespace study
