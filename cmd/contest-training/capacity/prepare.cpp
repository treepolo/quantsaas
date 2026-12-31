#include "storage.hpp"
#include "features.hpp"
#include "gram.hpp"
int main(int argc, char **argv) {
  double start = now();
  protect();
  const string dir = ".cache/fast2/";
  if (argc != 2)
    fail("expected features or gram");
  string mode = argv[1];
  string name = dir + (mode == "features" ? "allcols.bin" : "gram.bin");
  if (filesystem::exists(name) || filesystem::exists(name + ".partial"))
    fail("existing output: " + name);
  string tmp = name + ".partial";
  if (mode == "features") {
    tape(true);
    feature::consecutive(4, tmp.c_str(), true);
    if (filesystem::file_size(tmp) != 6459ULL * 73 * sizeof(Moment))
      fail("feature size");
  } else if (mode == "gram") {
    tape();
    alg::GramFile gram;
    gram.build(tmp.c_str(), 6);
    if (filesystem::file_size(tmp) != 5348827968ULL)
      fail("moment size");
  } else
    fail("unknown task");
  auto handle =
      CreateFileA(tmp.c_str(), GENERIC_WRITE, 0, nullptr, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);
  if (handle == INVALID_HANDLE_VALUE || !FlushFileBuffers(handle) || !CloseHandle(handle) ||
      !MoveFileA(tmp.c_str(), name.c_str()))
    fail("sync");
  printf("prep elapsed %.3fs\n", now() - start);
  peaks();
}
