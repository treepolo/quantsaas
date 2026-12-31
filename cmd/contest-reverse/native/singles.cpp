#include "events.hpp"
#include "../../contest-training/capacity/features.hpp"

namespace {
using namespace study;
using namespace feature;
void measure(const Label &data, int id, int k, int first, const double *x, Both &out) {
  const auto &c = stocks[id].c;
  int n = int(c.size());
  if (n <= first + 1)
    return;
  double a[1478];
  // Indicator values have no event inputs. A bit means the indicated state,
  // not a recommendation. Both transitions are retained.
  switch (k) {
  case 0:
  case 5:
  case 13:
  case 14:
  case 21:
  case 27:
  case 28:
  case 30:
    for (int j = first; j < n; j++)
      a[j] = x[j] - .5;
    break;
  case 9:
    for (int j = first; j < n; j++)
      a[j] = x[j] - 50;
    break;
  case 6:
  case 7:
    for (int j = first; j < n; j++)
      a[j] = c[j] - x[j];
    break;
  case 26:
    for (int j = first; j < n; j++)
      a[j] = x[j] >= 0;
    break;
  case 2:
  case 3:
  case 10:
  case 11:
  case 12:
  case 15:
  case 16:
  case 22:
  case 23:
  case 29:
    first++;
    for (int j = first; j < n; j++)
      a[j] = x[j] - x[j - 1];
    break;
  default:
    scan(data, id, first, x, out);
    return;
  }
  scan(data, id, first, a, out);
}
} // namespace
int main(int argc, char **argv) {
  double start = now();
  protect();
  tape(true);
  Label data;
  Data raw;
  bool small = argc == 2 && string(argv[1]) == "pilot";
  if (!small && (argc != 2 || string(argv[1]) != "full"))
    fail("purpose");
  vector<Both> result(6459);
  vector<Summary> expected(6459);
  ifstream src(".cache/fast2/allcols.bin", ios::binary);
  src.exceptions(ios::failbit | ios::badbit);
  src.read((char *)expected.data(), sizeof(Summary) * expected.size());
  int count = small ? 4 : 239;
  atomic<int> done = 0;
  launch(3, count, [&](int t, int) {
    int n = small ? array<int, 4>{2, 17, 120, 240}[t] : t + 2;
    Summary moments[33]{};
    auto observeStock = [&](int i, int k, int first, const double *x) {
      // The probe reuses the original calculation, checked against the 73 saved buckets.
      record(stocks[i], first, x, moments[k].data());
      measure(data, i, k, first, x, result[k < 6 ? k : k + (n - 2) * 27]);
    };
    for (int i = 0; i < stocks.size(); i++)
      stockValues(stocks[i], raw.trends[i], n,
                  [&](int k, int first, const double *x) { observeStock(i, k, first, x); });
    breadthValues(raw, n, observeStock);
    for (int k = n == 2 ? 0 : 6; k < 33; k++) {
      int index = k < 6 ? k : k + (n - 2) * 27;
      if (memcmp(moments[k].data(), expected[index].data(), sizeof(Summary)) != 0)
        fail("different profile: " + to_string(index));
      for (auto &v : result[index])
        verify(v);
      done++;
    }
  });
  if (done != 6 + count * 27)
    fail("missing indicator");
  if (!small) {
    disk::Write out(base + "singles.bin");
    size_t bytes = result.size() * sizeof(Both);
    out.append(result.data(), bytes);
    out.commit(bytes);
  }
  printf("columns=%d seconds=%.3f\n", done.load(), now() - start);
  peaks();
}
