#pragma OPENCL EXTENSION cl_khr_fp64 : enable
#pragma OPENCL FP_CONTRACT OFF
// Each work item owns one ticker x signal period; all dates and role
// memberships are retained. Nothing is classified from a future price.
__kernel void classify(__global const double *d, __global const int *ptr, __global const float *eps,
                       __global uchar *flags, __global uint *uncertain, int slow,
                       __global const float2 *parts, __global const int *from, __global uint *ctrl) {
  int id = get_global_id(0) >> 8, j = get_global_id(0) & 255;
  if (j >= 239)
    return;
  int g = j + 2, begin = ptr[id] + slow - 1, end = ptr[id + 1], k = begin + g - 1;
  if (k >= end) {
    ctrl[id * 240 + j] = 0;
    return;
  }
  uint counts = 0;
  int first = max(k, from[id]);
  double seed = 0;
  for (int i = 0; i < g; i++)
    seed += d[begin + i];
  double value = seed / g;
  int bad = 0;
  float tol = eps[id];
  // Only the signs use compensated pairs. The 2^-24 peak-DIF guard covers both
  // the corrected signal and the pre-update residual. Outside the guard, the
  // post-update residual has the same sign (positive EMA decay). Recompute the
  // entire time series in binary64 if either sign could be ambiguous.
  float a = convert_float_rte(2.0 / (g + 1)), al = convert_float_rte(2.0 / (g + 1) - (double)a);
  float s = convert_float_rte(value), c = convert_float_rte(value - (double)s);
  uint bound = as_uint(tol * 0.015625f);
  for (int i = k - (j & 31); i < end; i++) {
    float2 src = parts[i];
    float x = src.x;
    float delta = x - s, w = delta - x;
    float err = (x - (delta - w)) + (-s - w) + src.y;
    float h = delta + (err - c);
    float step = delta * a, next = s + step;
    w = next - s;
    float rr = (s - (next - w)) + (step - w);
    float e = fma(delta, a, -step) + rr;
    float nc = fma(a, err - c, fma(delta, al, c)) + e;
    if (i > k) {
      s = next;
      c = nc;
    }
    uint y = as_uint(s + c), z = as_uint(h);
    uint sx = 1 - (y >> 31), sh = 1 - (z >> 31);
    flags[i * 240 + j] = sx + 2 * sh;
    counts += i >= first ? sx + (sh << 16) : 0;
    bad |= i >= k && min(y & 2147483647u, z & 2147483647u) <= bound;
  }
  ctrl[id * 240 + j] = counts;
  if (bad || tol == INFINITY) {
    uint at = atomic_inc(&uncertain[0]);
    uncertain[1 + at] = get_global_id(0);
  }
}
__kernel void certify(__global const double *d, __global const int *ptr, __global uchar *flags,
                      __global const uint *uncertain, int slow, __global const int *from,
                      __global uint *ctrl) {
  for (uint z = get_global_id(0); z < uncertain[0]; z += get_global_size(0)) {
    uint item = uncertain[1 + z];
    int id = item >> 8, j = item & 255;
    int g = j + 2, begin = ptr[id] + slow - 1, end = ptr[id + 1], k = begin + g - 1;
    double s = 0;
    for (int i = 0; i < g; i++)
      s += d[begin + i];
    s /= g;
    uint counts = 0;
    int first = from[id];
    for (int i = k; i < end; i++) {
      if (i > k)
        s += (d[i] - s) * 2.0 / (double)(g + 1);
      uint sx = s > 0.0, sh = (d[i] - s) > 0.0;
      flags[i * 240 + j] = sx + 2 * sh;
      counts += i >= first ? sx + (sh << 16) : 0;
    }
    ctrl[id * 240 + j] = counts;
  }
}
__kernel void partial(__global const uchar *flags, __global const uint *idx, __global const uint2 *seg,
                      __global uint *dst, int slow) {
  int row = get_global_id(0) >> 8, j = get_global_id(0) & 255;
  if (j >= 239)
    return;
  uint2 lim = seg[row];
  uint v = 0;
  for (uint i = lim.x; i < lim.y; i++) {
    uint id = idx[i];
    uint item = flags[(id & 0x1fffffu) * 240 + j];
    v += (id >> 21) < slow + j ? 0 : (item & 1u) + ((item & 2u) << 15);
  }
  dst[row * 240 + j] = v;
}
__kernel void finish(__global const uint *src, __global const int *start, __global uint2 *totals, int add,
                     __global const uint *ctrl, int num) {
  int row = get_global_id(0) >> 8, j = get_global_id(0) & 255;
  if (j >= 239)
    return;
  int out = row * 240 + j;
  uint2 t = add ? totals[out] : (uint2)(0, 0);
  for (int i = start[row]; i < start[row + 1]; i++) {
    uint v = src[i * 240 + j];
    t.x += v & 65535u;
    t.y += v >> 16;
  }
  if (row == 72)
    for (int i = 0; i < num; i++) {
      uint z = ctrl[i * 240 + j];
      t.x += z & 65535u;
      t.y += z >> 16;
    }
  totals[out] = t;
}

__kernel void splitInput(__global const double *d, __global float2 *v, int n) {
  int i = get_global_id(0);
  if (i >= n)
    return;
  float z = convert_float_rte(d[i]);
  v[i] = (float2)(z, convert_float_rte(d[i] - (double)z));
}
