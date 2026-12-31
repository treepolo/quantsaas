// flags have already passed the compensated sign test and binary64 fallback.
// Pack the four transition series once. Training labels are read only by score().
__kernel void packEvents(__global const uchar *flags, __global const Mask *blocks,
                         __global const uint *begins, __global uint *packed, int slow, int count) {
  int b = get_global_id(0) >> 8, j = get_global_id(0) & 255;
  if (j >= 239)
    return;
  int at = begins[b];
  uint valid = blocks[b].valid & readyBits(slow + j + 1 - blocks[b].start);
  uint a = 0, h = 0, prior = 0;
  if (valid) {
    // Ignore the tail of a short block. No reads past the page boundary.
    prior = flags[(at - 1) * 240 + j];
    int n = 32 - clz(valid);
    for (int i = 0; i < n; i++) {
      uint value = flags[(at + i) * 240 + j];
      a |= (value & 1u) << i;
      h |= ((value >> 1) & 1u) << i;
    }
  }
  uint u = ((a << 1) | (prior & 1u)) ^ a, v = ((h << 1) | (prior >> 1)) ^ h;
  int p = b * 240 + j;
  packed[p] = u & valid & a;
  packed[p + count * 240] = u & valid & ~a;
  packed[p + count * 480] = v & valid & h;
  packed[p + count * 720] = v & valid & ~h;
}
__kernel void score(__global const uint *packed, __global const Mask *blocks, __global const int *bounds,
                    __global const int *ptr, __global const Ranks *ranks, __global Record *out, int slow,
                    int count, int off) {
  int id = get_global_id(0) >> 10, code = (get_global_id(0) >> 8) & 3, j = get_global_id(0) & 255;
  if (j >= 239)
    return;
  Record s = {0};
  int p = bounds[id], end = bounds[id + 1];
  uint start = ptr[id] + off;
  int first = slow + j + 1;
  for (int year = 0; year < 5; year++) {
    Year y = {0};
    for (; p < end && blocks[p].year == year; p++) {
      uint ready = readyBits(first - blocks[p].start);
      if (!ready)
        continue;
      uint bits = packed[(code * count + p) * 240 + j];
      observe(&s, &y, blocks + p, ranks, ready, bits, start + blocks[p].start);
    }
    endYear(&s, &y, year);
  }
  out[(id * 4 + code) * 240 + j] = s;
}
__kernel void combine(__global const Record *parts, __global Answer *result, int count, int add) {
  int code = get_global_id(0) >> 8, j = get_global_id(0) & 255;
  if (j >= 239)
    return;
  int index = 4 * j + code;
  Answer s = {0};
  if (add)
    s = result[index];
  for (int i = 0; i < count; i++)
    mergeStock(&s, parts + (i * 4 + code) * 240 + j);
  result[index] = s;
}
