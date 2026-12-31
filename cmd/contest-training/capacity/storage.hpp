#pragma once
#include "common.hpp"
namespace disk {
constexpr int pairs = 28441;
constexpr int batch = 512;
constexpr int sizeG = 239;
constexpr int roles = 73;
constexpr int total = 239 * pairs;
constexpr int regular = 237 * pairs;
constexpr int pairId(int f, int l) {
  return (l - 2) * (l - 3) / 2 + f - 2;
}
string root;
bool pilot;
void setup(int argc, char **argv) {
  if (argc != 2 || (string(argv[1]) != "pilot" && string(argv[1]) != "full"))
    fail("expected pilot or full");
  pilot = string(argv[1]) == "pilot";
  root = ".cache/fast2/" + string(argv[1]) + "/";

  filesystem::create_directories(root);
  if (filesystem::space(root).available < (uint64_t(2) << 30))
    fail("disk space");
}
// Publish only complete chunks. Final outputs are flushed before rename. Never replace earlier output.
class Write {
  string path;
  HANDLE h;

public:
  uint64_t bytes = 0;
  explicit Write(string path) : path(path) {
    if (filesystem::exists(path))
      fail("already written: " + path);
    h = CreateFileA((path + ".partial").c_str(), GENERIC_WRITE, 0, nullptr, CREATE_NEW,
                    FILE_ATTRIBUTE_NORMAL, nullptr);
    if (h == INVALID_HANDLE_VALUE)
      fail("open: " + path);
  }
  void append(const void *p, size_t n) {
    DWORD wrote = 0;
    if (n > UINT32_MAX || !WriteFile(h, p, n, &wrote, nullptr) || wrote != n)
      fail("write: " + path);
    bytes += n;
  }
  void commit(uint64_t expected, bool scratch = false) {
    if (bytes != expected || (!scratch && !FlushFileBuffers(h)) || !CloseHandle(h) ||
        !MoveFileA((path + ".partial").c_str(), path.c_str()))
      fail("sync: " + path);
    h = INVALID_HANDLE_VALUE;
  }
  Write(const Write &) = delete;
  ~Write() {
    if (h != INVALID_HANDLE_VALUE)
      CloseHandle(h);
  }
};
struct Pair {
  int f, l;
};
vector<Pair> list() {
  vector<Pair> all;
  for (int l = 3; l <= 240; l++)
    for (int f = 2; f < l; f++) {
      if (pairId(f, l) != int(all.size()))
        fail("pair layout");
      all.push_back({f, l});
    }
  if (!pilot)
    return all;
  vector<Pair> test;
  for (auto &r : refs)
    test.push_back({r.f, r.s});
  test.push_back({90, 120});
  for (int j = 0; j < 480; j++)
    test.push_back(all[(2 * j + 1) * pairs / 960]);
  return test;
}
} // namespace disk
