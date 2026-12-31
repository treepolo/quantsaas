#pragma once
#include "common.hpp"
namespace cl {
using ptr = void *;
using u = unsigned;
using flag = uint64_t;
auto lib = LoadLibraryExW(L"OpenCL.dll", nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
void ok(int code) {
  if (code)
    fail("OpenCL " + to_string(code));
}
template <typename T> T proc(const char *s) {
  auto x = GetProcAddress(lib, s);
  if (!x)
    fail("OpenCL missing function");
  return (T)x;
}
#define CLAPI(R, F, ...) auto F = proc<R (*)(__VA_ARGS__)>("cl" #F);
CLAPI(int, GetPlatformIDs, u, ptr *, u *)
CLAPI(int, GetDeviceIDs, ptr, flag, u, ptr *, u *)
CLAPI(ptr, CreateContext, ptr, u, ptr *, ptr, ptr, int *)
CLAPI(ptr, CreateCommandQueue, ptr, ptr, flag, int *)
CLAPI(ptr, CreateProgramWithSource, ptr, u, const char **, size_t *, int *)
CLAPI(int, BuildProgram, ptr, u, ptr *, const char *, ptr, ptr)
CLAPI(int, GetProgramBuildInfo, ptr, ptr, u, size_t, ptr, size_t *)
CLAPI(ptr, CreateKernel, ptr, const char *, int *)
CLAPI(ptr, CreateBuffer, ptr, flag, size_t, ptr, int *)
CLAPI(int, EnqueueWriteBuffer, ptr, ptr, u, size_t, size_t, const void *, u, ptr, ptr)
CLAPI(int, EnqueueReadBuffer, ptr, ptr, u, size_t, size_t, ptr, u, ptr, ptr)
CLAPI(int, SetKernelArg, ptr, u, size_t, const void *)
CLAPI(int, EnqueueNDRangeKernel, ptr, ptr, u, size_t *, size_t *, size_t *, u, ptr, ptr)
CLAPI(int, Finish, ptr)
CLAPI(int, Flush, ptr)
using Notify = void (*)(ptr, int, ptr);
CLAPI(int, SetEventCallback, ptr, int, Notify, ptr)
CLAPI(int, ReleaseEvent, ptr)
CLAPI(int, ReleaseMemObject, ptr)
CLAPI(int, ReleaseKernel, ptr)
CLAPI(int, ReleaseProgram, ptr)
CLAPI(int, ReleaseContext, ptr)
CLAPI(int, ReleaseCommandQueue, ptr)
#undef CLAPI
ptr plat, dev, ctx, queue, prog;
size_t alloc = 0;
void init(const string &code, const char *args = "-cl-std=CL1.2") {
  int err;
  ok(GetPlatformIDs(1, &plat, 0));
  ok(GetDeviceIDs(plat, 4, 1, &dev, 0));
  ctx = CreateContext(0, 1, &dev, 0, 0, &err);
  ok(err);
  queue = CreateCommandQueue(ctx, dev, 0, &err);
  ok(err);
  const char *source = code.c_str();
  prog = CreateProgramWithSource(ctx, 1, &source, 0, &err);
  ok(err);
  err = BuildProgram(prog, 1, &dev, args, 0, 0);
  if (err) {
    char log[16384] = {};
    GetProgramBuildInfo(prog, dev, 0x1183, sizeof(log), log, 0);
    fprintf(stderr, "%.900s\n", log);
    ok(err);
  }
}
ptr kernel(const char *name) {
  int e;
  auto k = CreateKernel(prog, name, &e);
  ok(e);
  return k;
}
void sync() {
  ok(Finish(queue));
}
ptr buf(size_t size) {
  int e;
  alloc += size;
  if (alloc > 512 * 1024 * 1024)
    fail("device buffer budget");
  auto m = CreateBuffer(ctx, 1, size, 0, &e);
  ok(e);
  return m;
}
template <class T> void send(ptr m, const vector<T> &v) {
  ok(EnqueueWriteBuffer(queue, m, 1, 0, v.size() * sizeof(T), v.data(), 0, 0, 0));
}
template <class T> void recv(ptr m, vector<T> &v) {
  ok(EnqueueReadBuffer(queue, m, 1, 0, v.size() * sizeof(T), v.data(), 0, 0, 0));
}
template <class T> ptr upload(const vector<T> &v) {
  ptr m = buf(v.size() * sizeof(T));
  send(m, v);
  return m;
}
template <class... Ts> void run(ptr k, size_t global, size_t local, Ts... args) {
  u i = 0;
  (ok(SetKernelArg(k, i++, sizeof(args), &args)), ...);
  ok(EnqueueNDRangeKernel(queue, k, 1, 0, &global, &local, 0, 0, 0));
}
} // namespace cl
