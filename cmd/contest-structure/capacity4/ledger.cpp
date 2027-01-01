// Windows, timing build only. No file access, threads or retained pointers.
// The caller supplies finite market data, strictly ordered by date and symbol.
// All cash accumulation follows the scalar order. Compile without contraction.
#include <immintrin.h>
#include <algorithm>
#include <array>
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <cstring>

#ifndef LEDGER_PIPE
#define LEDGER_PIPE 0
#endif

namespace {
constexpr int width = 1707, days = 1228, words = (width+63)/64;
constexpr int groups = 7;
using Word = std::uint64_t;
using F = __m256d;
using I = __m256i;
using Bits = std::array<Word, words>;
struct alignas(32) Values { F x[groups]; };
struct alignas(32) Counts { I x[groups]; };
struct Session {
    double open, close, capacity, buy, sell, split, dividend;
    std::uint8_t late;
    std::uint8_t padding[7];
};
struct Terms { double buy, sell, tax, slip; };
struct Key { double strength; std::uint16_t pos[4]; };
struct Ranking { Bits valid; double breadth; Key key[width]; };
struct Pair { double linear, square; };
struct Book {
    Values cash, equity, fees;
    Counts trades;
    Values units[width];
    Bits held;
    double last[width];
};
struct Work {
    Book book;
#ifdef QS_PROFILE
    Word ticks[9];
    unsigned phase;
#endif
    Values add[width];
    std::uint16_t ids[width];
#if LEDGER_PIPE == 4
    std::uint8_t pending[width];
    std::uint64_t visits, fills;
#endif
};
#ifdef QS_PROFILE
inline Word stamp4(){
    _mm_lfence();
    const auto t=__rdtsc();
    _mm_lfence();
    return t;
}
#define MARK4(k) do {const Word now=stamp4(); w.ticks[k]+=now-lastTick; lastTick=now;} while(0)
#else
#define MARK4(k) ((void)0)
#endif
static_assert(sizeof(Session)==64 && offsetof(Session,late)==56);
static_assert(sizeof(Key)==16 && sizeof(Ranking)==sizeof(Bits)+8+width*16);
static_assert(sizeof(Values)==28*8 && sizeof(Counts)==sizeof(Values));
static_assert(offsetof(Book,held)==sizeof(Values)*(4+width));

inline F broadcast(double x) {return _mm256_set1_pd(x);}
inline F zero() {return _mm256_setzero_pd();}
inline I count(I v,F flag) {return _mm256_sub_epi64(v,_mm256_castpd_si256(flag));}
inline int low(Word mask) {return __builtin_ctzll(mask);}
inline int population(Word mask) {return __builtin_popcountll(mask);}
inline bool bit(const Bits &s, int j) {return (s[j/64]>>(j%64))&1;}
inline void set(Bits &s, int j) {s[j/64]|=Word(1)<<(j%64);}
// For the optional reciprocal path, bracket 1/open with its neighbouring
// doubles. Monotonicity of rounding brackets the result of the division.
// If a floor or equality with a fractional position is uncertain, divide.
struct Divider {
    F open,lower,upper;
    explicit Divider(double price,double inverse=0.):open(broadcast(price)) {
        if constexpr(LEDGER_PIPE>=2) {
            const I inv=_mm256_castpd_si256(broadcast(inverse?inverse:1./price));
            lower=_mm256_castsi256_pd(_mm256_sub_epi64(inv,_mm256_set1_epi64x(1)));
            upper=_mm256_castsi256_pd(_mm256_add_epi64(inv,_mm256_set1_epi64x(1)));
        }
    }
    inline F delta(F capital,F held) const {
#if LEDGER_PIPE == 4
        // For integral holdings only, prove that neither end of the
        // quotient interval crosses a whole-share boundary. No division
        // or target conversion is necessary for these four positions.
        const F floorHeld=_mm256_floor_pd(held);
        const F within=_mm256_and_pd(
            _mm256_cmp_pd(capital*lower,held,_CMP_GE_OQ),
            _mm256_cmp_pd(capital*upper,held+broadcast(1.),_CMP_LT_OQ));
        if(_mm256_movemask_pd(_mm256_and_pd(within,
                _mm256_cmp_pd(held,floorHeld,_CMP_EQ_OQ)))==15) return zero();
#endif
        if constexpr(LEDGER_PIPE>=2) {
            const F lo=_mm256_floor_pd(capital*lower), hi=capital*upper;
            // If held==want and held is not integral it must lie in (lo,hi].
            const F split=_mm256_and_pd(_mm256_cmp_pd(held,lo,_CMP_GT_OQ),
                                         _mm256_cmp_pd(held,hi,_CMP_LE_OQ));
            const F ambiguous=_mm256_cmp_pd(lo,_mm256_floor_pd(hi),_CMP_NEQ_UQ);
            if(!_mm256_movemask_pd(_mm256_or_pd(ambiguous,split))) return lo-held;
        }
        const F want=capital/open;
        return _mm256_and_pd(_mm256_cmp_pd(want,held,_CMP_NEQ_OQ),_mm256_floor_pd(want)-held);
    }
};
inline void clear(Book &b) {
    std::memset(&b,0,sizeof b);
    for(int i=0;i<groups;++i) b.equity.x[i]=b.cash.x[i]=broadcast(1000000.);
}
struct Ranked {
    Bits wanted, picked[4];
    int start[4][words];
    F exposure[3], equal;
    const Pair *table;

    // Invert the four stable rankings using word prefix populations. The
    // quality sum is still accumulated in strictly increasing symbol order.
    inline int build(const Ranking &scores, const Bits &goal, const Bits &held,
                     const Pair *base, std::uint16_t *ids) {
        int n=0, used=0;
        double strength=0;
        std::memset(picked,0,sizeof picked);
        for(int w=0;w<words;++w) {
            Word want=wanted[w]=goal[w]&scores.valid[w];
            n+=population(want);
            for(Word m=want|held[w];m;m&=m-1) {
                const int j=w*64+low(m);
                ids[used++]=static_cast<std::uint16_t>(j);
                if((m&-m)&want) {
                    const auto &k=scores.key[j];
                    strength+=k.strength;
                    for(int i=0;i<4;++i) set(picked[i],k.pos[i]);
                }
            }
        }
        if(n==0) return used;
        for(int i=0;i<4;++i) {
            int left=n;
            for(int w=0;w<words;++w) {
                start[i][w]=left;
                left-=population(picked[i][w]);
            }
            if(left!=0) return -1;
        }
        const double e0=std::min(1.,n/20.), e1=strength/n, e2=scores.breadth;
        if(!(e1>=0 && e1<=1 && e2>=0 && e2<=1)) return -1;
        equal=_mm256_setr_pd(e0,e1,e2,0.)*broadcast(1./n);
        exposure[0]=broadcast(e0);
        exposure[1]=broadcast(e1);
        exposure[2]=broadcast(e2);
        table=base+n*(n-1)/2;
        return used;
    }
    inline void weights(const Key &key,Values &v) const {
        Pair q[4];
        for(int i=0;i<4;++i) {
            const int p=key.pos[i], w=p/64;
            const Word before=(Word(1)<<(p%64))-1;
            const int rank=start[i][w]-population(picked[i][w]&before);
            q[i]=table[rank-1];
        }
        const F linear=_mm256_setr_pd(q[0].linear,q[1].linear,q[2].linear,q[3].linear);
        const F square=_mm256_setr_pd(q[0].square,q[1].square,q[2].square,q[3].square);
        // Only the rank-independent equal weights have aliases. The caller
        // maps all four equal-weight ranks back to each original exposure.
        v.x[0]=equal;
        for(int t=0;t<3;++t) {
            v.x[1+2*t]=linear*exposure[t];
            v.x[2+2*t]=square*exposure[t];
        }
    }
};

#if LEDGER_PIPE == 6
#include "prepared.hpp"
#endif

// Compare the unrounded target with the current position first. In
// particular an exact fractional holding after a split must not be sold.
template<bool audit>
int day(Work &w, const Ranking &scores, const Bits &goal, const Session *tape,
        const Pair *table, const Terms &terms, Values *targets) {
    auto &b=w.book;
#ifdef QS_PROFILE
    Word lastTick=stamp4();
#endif
    Ranked r;
    const int n=r.build(scores,goal,b.held,table,w.ids);
    MARK4(0);
    if(n<0) return 1;
    if(!n) { b.equity=b.cash; return 0; }
    for(int k=0;k<n;++k) {
        const int j=w.ids[k];
        if constexpr(LEDGER_PIPE>=3) {
            if(k+4<n) _mm_prefetch((const char*)(tape+w.ids[k+4]),_MM_HINT_T0);
            if(!bit(b.held,j)) continue;
        }
        const auto &s=tape[j];
        if(s.open==0) continue;
        auto &u=b.units[j];
        if(s.split>0 && s.split!=1) {
            for(auto &x:u.x) x*=broadcast(s.split);
        }
        if(s.dividend!=0) {
            for(int i=0;i<groups;++i)
                b.cash.x[i]+=u.x[i]*broadcast(s.dividend);
        }
        b.last[j]=s.open;
    }
    MARK4(1);
    Values nav=b.cash, need{},late{};
    for(int k=0;k<n;++k) {
        const int j=w.ids[k];
        if constexpr(LEDGER_PIPE>=3) if(!bit(b.held,j)) continue;
        const F p=broadcast(b.last[j]);
        for(int i=0;i<groups;++i) nav.x[i]+=b.units[j].x[i]*p;
    }
    const F buyRate=broadcast(1+terms.buy), slip=broadcast(1+terms.slip);
    MARK4(2);
    const F saleRate=broadcast(-(terms.sell+terms.tax));
    for(int k=0;k<n;++k) {
        const int j=w.ids[k];
        const auto &s=tape[j];
        if constexpr(LEDGER_PIPE>=3) {
            if(k+3<n) {
                const auto *next=(const char*)&b.units[w.ids[k+3]];
                _mm_prefetch(next,_MM_HINT_T0);
                _mm_prefetch(next+64,_MM_HINT_T0);
                _mm_prefetch(next+128,_MM_HINT_T0);
                _mm_prefetch(next+192,_MM_HINT_T0);
            }
        }
        if(!audit && (!s.capacity || !s.open)) continue;
#ifdef QS_PROFILE
        const bool sample=(++w.phase%64)==0;
        const Word before=sample?stamp4():0;
#endif
        Values v{};
        if(bit(r.wanted,j)) r.weights(scores.key[j],v);
#ifdef QS_PROFILE
        if(sample) {
            asm volatile("" : : "m"(v) : "memory");
            const Word after=stamp4();
            w.ticks[7]+=after-before;
            w.ticks[8]+=stamp4()-after;
        }
#endif
        if(audit) {
            targets[j]=v;
            if(!s.capacity || !s.open) continue;
        }
        auto &u=b.units[j];
        auto &cash=s.late?late:b.cash;
        auto &add=w.add[k];
        const F open=broadcast(s.open),limit=broadcast(s.capacity);
        const F sell=broadcast(s.sell);
        const F lower=s.sell?-limit:zero();
        const Divider divider(s.open);
#if LEDGER_PIPE == 4
        w.pending[k]=0;
        w.visits+=27;
#endif
        for(int i=0;i<groups;++i) {
            F x=u.x[i];
            F dx=divider.delta(nav.x[i]*v.x[i],x);
#if LEDGER_PIPE == 4
            const int up=_mm256_movemask_pd(_mm256_cmp_pd(dx,zero(),_CMP_GT_OQ));
            if(up) {
                // Reserve even for a locked buy, as in the scalar book.
                const F inc=_mm256_min_pd(_mm256_max_pd(dx,zero()),limit);
                add.x[i]=inc;
                need.x[i]+=((inc*open)*slip)*buyRate;
                w.pending[k]|=1u<<i;
            }
            if(!s.sell || !_mm256_movemask_pd(_mm256_cmp_pd(dx,zero(),_CMP_LT_OQ))) continue;
#else
            F inc=_mm256_min_pd(_mm256_max_pd(dx,zero()),limit);
            add.x[i]=inc;
            need.x[i]+=((inc*open)*slip)*buyRate;
#endif
            const F dec=_mm256_max_pd(_mm256_min_pd(dx,zero()),lower);
            const F down=_mm256_cmp_pd(dec,zero(),_CMP_LT_OQ);
#if LEDGER_PIPE == 4
            w.fills+=population(_mm256_movemask_pd(down));
#endif
            if(LEDGER_PIPE || _mm256_movemask_pd(down)) {
                const F gross=dec*sell, fee=gross*saleRate;
                cash.x[i]-=gross+fee;
                u.x[i]=x+dec;
                b.fees.x[i]+=fee;
                b.trades.x[i]=count(b.trades.x[i],down);
            }
        }
    }
    MARK4(3);
    Values scale;
    for(int i=0;i<groups;++i) {
        F test=_mm256_cmp_pd(need.x[i],b.cash.x[i],_CMP_GT_OQ);
        // Avoid spurious zero denominators in lanes without any demand.
        F den=_mm256_blendv_pd(broadcast(1.),need.x[i],test);
        F factor=_mm256_max_pd(zero(),b.cash.x[i]/den);
        scale.x[i]=_mm256_blendv_pd(broadcast(1.),factor,test);
    }
    const F rate=broadcast(terms.buy);
    MARK4(4);
    if constexpr(LEDGER_PIPE>=3) {
        // The settlement budget is fixed. A mark depends only on the
        // final quantity for that symbol. Keep both reductions ordered.
        // Adding the mark to cash earlier would change its rounding, so
        // defer the actual addition until all buys have settled.
        int live=0;
        b.held.fill(0);
        for(int k=0;k<n;++k) {
            const int j=w.ids[k];
            const auto &s=tape[j];
            const bool buy=s.capacity && s.buy && s.open;
            const F price=broadcast(s.buy);
            F any=zero();
            auto &u=b.units[j];
#if LEDGER_PIPE == 4
            if(buy) {
                for(unsigned m=w.pending[k];m;m&=m-1) {
                    const int i=low(m);
                    const F add=_mm256_floor_pd(w.add[k].x[i]*scale.x[i]);
                    const F up=_mm256_cmp_pd(add,zero(),_CMP_GT_OQ);
                    const F gross=add*price, fee=gross*rate;
                    b.cash.x[i]-=gross+fee;
                    u.x[i]+=add;
                    b.fees.x[i]+=fee;
                    b.trades.x[i]=count(b.trades.x[i],up);
                    w.fills+=population(_mm256_movemask_pd(up));
                }
            }
            for(auto x:u.x) any=_mm256_max_pd(x,any);
#else
            if(buy) {
                for(int i=0;i<groups;++i) {
                    const F add=_mm256_floor_pd(w.add[k].x[i]*scale.x[i]);
                    const F up=_mm256_cmp_pd(add,zero(),_CMP_GT_OQ);
                    const F gross=add*price, fee=gross*rate;
                    b.cash.x[i]-=gross+fee;
                    u.x[i]+=add;
                    b.fees.x[i]+=fee;
                    b.trades.x[i]=count(b.trades.x[i],up);
                    any=_mm256_max_pd(u.x[i],any);
                }
            } else {
                for(auto x:u.x) any=_mm256_max_pd(x,any);
            }
#endif
            if(_mm256_movemask_pd(_mm256_cmp_pd(any,zero(),_CMP_GT_OQ))) {
                set(b.held,j);
                if(s.close!=0) b.last[j]=s.close;
                w.ids[live++]=static_cast<std::uint16_t>(j);
            } else b.last[j]=0;
        }
        MARK4(5);
        for(int i=0;i<groups;++i) {
            if(_mm256_movemask_pd(_mm256_cmp_pd(b.cash.x[i],broadcast(-.01),_CMP_GE_OQ))!=15) return 2;
            b.cash.x[i]+=late.x[i];
            b.equity.x[i]=b.cash.x[i];
        }
        for(int k=0;k<live;++k) {
            const int j=w.ids[k];
            const F price=broadcast(b.last[j]);
            for(int i=0;i<groups;++i) b.equity.x[i]+=b.units[j].x[i]*price;
        }
    } else {
    for(int k=0;k<n;++k) {
        const int j=w.ids[k];
        const auto &s=tape[j];
        if(!s.capacity || !s.buy || !s.open) continue;
        const F price=broadcast(s.buy);
        for(int i=0;i<groups;++i) {
            const F add=_mm256_floor_pd(w.add[k].x[i]*scale.x[i]);
            const F up=_mm256_cmp_pd(add,zero(),_CMP_GT_OQ);
            if(!LEDGER_PIPE && !_mm256_movemask_pd(up)) continue;
            const F gross=add*price, fee=gross*rate;
            b.cash.x[i]-=gross+fee;
            b.units[j].x[i]+=add;
            b.fees.x[i]+=fee;
            b.trades.x[i]=count(b.trades.x[i],up);
        }
    }
    b.held.fill(0);
    for(int i=0;i<groups;++i) {
        if(_mm256_movemask_pd(_mm256_cmp_pd(b.cash.x[i],broadcast(-.01),_CMP_GE_OQ))!=15) return 2;
        b.cash.x[i]+=late.x[i];
        b.equity.x[i]=b.cash.x[i];
    }
    for(int k=0;k<n;++k) {
        const int j=w.ids[k];
        if(tape[j].close!=0) b.last[j]=tape[j].close;
        const F close=broadcast(b.last[j]);
        F any=zero();
        for(int i=0;i<groups;++i) {
            F x=b.units[j].x[i];
            any=_mm256_max_pd(x,any);
            b.equity.x[i]+=x*close;
        }
        if(_mm256_movemask_pd(_mm256_cmp_pd(any,zero(),_CMP_GT_OQ))) set(b.held,j);
        else b.last[j]=0;
    }
    }
    MARK4(6);
    for(auto x:b.equity.x) {
        const F good=_mm256_and_pd(_mm256_cmp_pd(x,zero(),_CMP_GT_OQ),_mm256_cmp_pd(x,broadcast(INFINITY),_CMP_LT_OQ));
        if(_mm256_movemask_pd(good)!=15) return 3;
    }
    return 0;
}
}

#if LEDGER_PIPE == 6
extern "C" __declspec(dllexport) int preparedRun4(Work *work,const Session *tape,const Ranking *rows,
        const Bits *goals,const Pair *table,const Terms *terms,int from,int to,Values *audit,
        const DayPlan *plans,std::size_t stride) {
    if(!work || !tape || !rows || !goals || !table || !terms || !plans || stride!=sizeof(DayPlan)
       || from<0 || to>days || from>=to || (audit && from+1!=to)) return 4;
    if(!from) clear(work->book);
    for(int d=std::max(from,1);d<to;++d) {
        const int rc=preparedDay(*work,rows[d-1],goals[d-1],tape+d*width,table,*terms,audit,plans[d]);
        if(rc) return rc;
    }
    return 0;
}
#endif

extern "C" __declspec(dllexport) std::size_t workSize4(std::size_t book,std::size_t row,
                                                      std::size_t session,std::size_t term) {
    if(book!=offsetof(Book,last)+sizeof(Book::last) || row!=sizeof(Ranking) ||
       session!=sizeof(Session) || term!=sizeof(Terms)) return 0;
    return sizeof(Work);
}

// The first session has no prior target. A null audit buffer selects the
// same equations without exporting weights. Call in increasing date order.
extern "C" __declspec(dllexport) int run4(Work *work,const Session *tape,const Ranking *rows,
        const Bits *goals,const Pair *table,const Terms *terms,int from,int to,Values *audit) {
    if(!work || !tape || !rows || !goals || !table || !terms || from<0 || to>days ||
       from>=to || (audit && from+1!=to)) return 4;
    if(from==0) {
        clear(work->book);
#ifdef QS_PROFILE
        std::memset(work->ticks,0,sizeof work->ticks);
        work->phase=0;
#endif
#if LEDGER_PIPE == 4
        work->visits=work->fills=0;
#endif
    }
    for(int d=std::max(from,1);d<to;++d) {
        const int status=audit?
            day<true>(*work,rows[d-1],goals[d-1],tape+d*width,table,*terms,audit):
            day<false>(*work,rows[d-1],goals[d-1],tape+d*width,table,*terms,nullptr);
        if(status) return status;
    }
    return 0;
}
#if LEDGER_PIPE == 4
extern "C" __declspec(dllexport) void activity4(const Work *work,std::uint64_t *stats) {
    stats[0]=work->visits;
    stats[1]=work->fills;
}
#endif

#ifdef QS_PROFILE
extern "C" __declspec(dllexport) void profile4(const Work *w,Word *out){
    std::memcpy(out,w->ticks,sizeof w->ticks);
}
#endif
// Date-major traversal brings a session and its four rankings into cache
// for several portfolios at once. Every pair retains a private book.
extern "C" __declspec(dllexport) int tileRun4(Work *work,const Session *tape,
        const Ranking *rows,const Bits *goals,const Pair *table,const Terms *terms,
        int count,int sessions) {
    if(!work || !tape || !rows || !goals || !table || !terms ||
       count<1 || count>8 || sessions<1 || sessions>days) return 4;
    for(int p=0;p<count;++p) clear(work[p].book);
    for(int d=1;d<sessions;++d) {
        for(int p=0;p<count;++p) {
            const int result=day<false>(work[p],rows[d-1],goals[p*days+d-1],
                                        tape+d*width,table,*terms,nullptr);
            if(result) return result;
        }
    }
    return 0;
}
