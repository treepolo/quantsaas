// Shared OpenCL / C++ bitset reducer. Only the state crossing enters as a signal.
// Each block has at most 32 dates of one stock-year. Bit zero denotes its first quote.
#ifdef __OPENCL_C_VERSION__
#define FIELDPTR __global
#define INLINE static inline
#define COUNT(x) popcount(x)
#define FIRSTBIT(x) (31 - clz((x) & (0u - (x))))
#else
#define FIELDPTR
#define INLINE inline
#define COUNT(x) (uint) std::popcount(x)
#define FIRSTBIT(x) std::countr_zero(x)
using uint = unsigned;
#endif

typedef struct {
  int start, year;
  uint valid, known, full5;
  uint hit[3], same[3], late[3], early[3], fate[4], miss[3];
} Mask;
typedef struct {
  uint value[3];
} Ranks;
typedef struct {
  uint total, known, full5;
  uint hit[3], same[3], late[3], early[3], fate[4], stocks[3], years[5][3];
  float expected[3];
  uint best[3], miss[3];
} Record;
typedef struct {
  Record record;
  uint more[3][2];
} Answer;
typedef struct {
  uint atRisk, triggers, freq[3];
} Year;

INLINE void endYear(Record *s, Year *y, int n) {
  if (y->triggers) {
    for (int r = 0; r < 3; r++)
      s->expected[r] += (float)(y->triggers * y->freq[r]) / (float)y->atRisk;
  }
  *y = (Year){0};
}
INLINE uint readyBits(int active) {
  return active >= 32 ? 0 : 0xffffffffu << max(active, 0);
}
INLINE void observe(Record *s, Year *y, FIELDPTR const Mask *m, FIELDPTR const Ranks *ranks, uint ready,
                    uint bits, uint base) {
  uint eligible = m->known & ready;
  uint next = bits & m->known;
  uint denom = COUNT(eligible), vis = COUNT(next);
  s->total += COUNT(bits);
  s->known += vis;
  s->full5 += COUNT(bits & m->full5);
  y->atRisk += denom;
  y->triggers += vis;
  for (int r = 0; r < 3; r++) {
    uint picked = next & m->hit[r];
    uint count = COUNT(picked);
    y->freq[r] += COUNT(eligible & m->hit[r]);
    s->hit[r] += count;
    s->same[r] += COUNT(bits & m->same[r]);
    s->late[r] += COUNT(bits & m->late[r]);
    s->early[r] += COUNT(bits & m->early[r]);
    s->years[m->year][r] += count;
    while (picked) {
      uint rank = ranks[base + FIRSTBIT(picked)].value[r];
      s->best[r] = max(s->best[r], rank);
      picked &= picked - 1;
    }
    uint bad = next & m->miss[r];
    if (!s->miss[r] && bad)
      s->miss[r] = 1 + base + FIRSTBIT(bad);
  }
  for (int r = 0; r < 4; r++)
    s->fate[r] += COUNT(next & m->fate[r]);
}

INLINE void mergeStock(Answer *a, FIELDPTR const Record *v) {
  Record *s = &a->record;
  s->total += v->total;
  s->known += v->known;
  s->full5 += v->full5;
  for (int r = 0; r < 4; r++)
    s->fate[r] += v->fate[r];
  for (int r = 0; r < 3; r++) {
    s->hit[r] += v->hit[r];
    s->same[r] += v->same[r];
    s->late[r] += v->late[r];
    s->early[r] += v->early[r];
    s->stocks[r] += v->hit[r] > 0;
    for (int yr = 0; yr < 5; yr++)
      s->years[yr][r] += v->years[yr][r];
    s->expected[r] += v->expected[r];
    if (!s->miss[r])
      s->miss[r] = v->miss[r];
    uint v1 = max(s->best[r], v->best[r]), v2 = min(s->best[r], v->best[r]);
    s->best[r] = v1;
    uint v3 = min(a->more[r][0], v2);
    a->more[r][0] = max(a->more[r][0], v2);
    a->more[r][1] = max(a->more[r][1], v3);
  }
}
