// Exhaustive workload census. A role has the same index before and after
// compression. No trades, prices, portfolio returns, or strategy selection.
#include <immintrin.h>
#include <algorithm>
#include <cstdint>
#include <cstring>
#include <cstddef>

namespace {
using U16=std::uint16_t;
using U32=std::uint32_t;
using U64=std::uint64_t;
using V=__m256i;
constexpr int D=1228, W=(D+63)/64, B=968, A=24576, capacity=65536;
constexpr int vectorSize=16, vectors=4, batch=vectors*vectorSize;
constexpr int chunks=(B+batch-1)/batch;
struct Clock { U64 part[W]; };
struct Entry { U16 x,y; };
struct Exit { U16 off,can,life; };
struct Facts { Clock quote,rank; };
struct Count { U32 eligible[B], signature[B]; };
struct alignas(32) Events {
    U16 through[batch], span[batch], tag[batch];
};
struct alignas(32) Index {
    Events jump[chunks][D];
    Clock unique[A];
    int map[capacity], head[A], next[A], groups;
    U32 salt;
};
static_assert(sizeof(Count)==8*B);
static_assert(sizeof(Clock)==160 && sizeof(Exit)==6);
inline bool bit(const Clock &a,int d) {return ((a.part[d>>6]>>(d&63))&1)!=0;}
inline V load(const U16 *x) {return _mm256_load_si256(reinterpret_cast<const V*>(x));}

// For every date of a possible entry, precompute the first later quote
// where that signal ends. Do not allow re-entry on that session. A missing
// exit value neither ends an existing signal nor permits a new one.
bool build(Index &index,const Clock *flags,int slots,const Exit *exits,
        const Facts &market,const U16 *tags) {
    int next[D+1], count[D+1]={};
    U16 tag[D+1]={};
    next[D]=D;
    for(int d=D-1;d>=0;--d)
        next[d]=bit(market.quote,d)?d:next[d+1];
    for(int d=0;d<D;++d) {
        bool ranked=bit(market.rank,d);
        if(ranked && next[d]!=d) return false;
        count[d+1]=count[d]+ranked;
        tag[d+1]=U16(tag[d]+(ranked?tags[d]:0));
    }
    for(int j=0;j<B;++j) {
        const Exit e=exits[j];
        if(!e.life || e.life>D || e.off>=slots || e.can>=slots) return false;
        int stop=D;
        const Clock &off=flags[e.off],&can=flags[e.can];
        Events *block=index.jump[j/batch];
        const int k=j%batch;
        for(int d=D-1;d>=0;--d) {
            const bool enter=bit(can,d),leave=bit(off,d);
            if((enter && leave) || ((enter || leave) && next[d]!=d)) return false;
            const int end=std::min(stop,next[std::min(D,d+e.life)]);
            block[d].through[k]=enter?end+1:0;
            block[d].span[k]=enter?count[end]-count[d]:0;
            block[d].tag[k]=enter?U16(tag[end]-tag[d]):0;
            if(leave) stop=d;
        }
    }
    return true;
}

// An identical entry calendar *on this stock only* can be reused even
// when the complete portfolio eligibility histories are different.
bool partition(Index &index,const Clock *flags,int slots,const Entry *entries,int n,const Facts &facts) {
    std::memset(index.map,0,sizeof index.map);
    index.groups=0;
    for(int i=0;i<n;++i) {
        auto e=entries[i];
        if(e.x>=slots || e.y>=slots) return false;
        const auto &left=flags[e.x];
        const auto &right=flags[e.y];
        Clock row;
        U64 bad=0, h=0;
        for(int k=0;k<W;++k) {
            const U64 word=left.part[k]&(e.y?right.part[k]:~U64(0));
            row.part[k]=word;
            bad|=word&~facts.quote.part[k];
            h=_mm_crc32_u64(h,word);
        }
        if(bad) return false;
        int b=h&(capacity-1);
        for(;index.map[b]!=0;b=(b+1)&(capacity-1)) {
            if(!std::memcmp(&index.unique[index.map[b]-1],&row,sizeof row)) break;
        }
        if(!index.map[b]) {
            int id=index.groups++;
            index.unique[id]=row;
            index.head[id]=-1;
            index.map[b]=id+1;
        }
        int id=index.map[b]-1;
        index.next[i]=index.head[id];
        index.head[id]=i;
    }
    return true;
}

// Time advances within one instrument. Across exits the same possible
// entry is tested in parallel. A failed entry in an idle lane writes a
// zero gate, which, just like its previous expired gate, admits later dates.
inline void sweep(const Index &index,int group,Count *rows) {
    const Clock &hits=index.unique[group];
    U16 dates[D];
    int n=0;
    for(int k=0;k<W;++k) {
        for(U64 bits=hits.part[k];bits;bits&=bits-1)
            dates[n++]=U16(64*k+__builtin_ctzll(bits));
    }
    if(!n) return; // The exact contribution to every cell is zero.
    alignas(32) U16 sums[chunks*batch], signature[chunks*batch];
    for(int b=0;b<chunks;++b) {
        V gate[vectors]={}, length[vectors]={}, tag[vectors]={};
        const auto &table=index.jump[b];
        for(int k=0;k<n;++k) {
            const int t=dates[k];
            const V date=_mm256_set1_epi16(t+1);
            const auto &e=table[t];
            for(int i=0;i<vectors;++i) {
                const V ok=_mm256_cmpgt_epi16(date,gate[i]);
                gate[i]=_mm256_blendv_epi8(gate[i],load(e.through+i*16),ok);
                length[i]=_mm256_add_epi16(length[i],_mm256_and_si256(ok,load(e.span+i*16)));
                tag[i]=_mm256_add_epi16(tag[i],_mm256_and_si256(ok,load(e.tag+i*16)));
            }
        }
        std::memcpy(sums+b*batch,length,batch*2);
        std::memcpy(signature+b*batch,tag,batch*2);
    }
    for(int i=index.head[group];i>=0;i=index.next[i]) {
        auto &out=rows[i];
        for(int k=0;k<B;++k) {
            out.eligible[k]+=sums[k];
            out.signature[k]+=U32(signature[k])*index.salt;
        }
    }
}
}

extern "C" __declspec(dllexport) std::size_t indexSize4(std::size_t width,std::size_t size) {
    if(width!=A || size!=sizeof(Count)) return 0;
    return sizeof(Index);
}
extern "C" __declspec(dllexport) int prepareIndex4(Index *index,const Clock *flags,int slots,
        const Entry *entries,int n,const Exit *exits,const Facts *facts,const U16 *tags,U32 salt) {
    if(n<1 || n>A || !slots || slots>65535 || facts->quote.part[W-1]>>(D%64)) return 0;
    if(!build(*index,flags,slots,exits,*facts,tags)) return 0;
    if(!partition(*index,flags,slots,entries,n,*facts)) return 0;
    index->salt=salt;
    return index->groups;
}
extern "C" __declspec(dllexport) int sweep4(const Index *index,Count *out,int offset,int step) {
    if(offset<0 || step<=0 || offset>=step) return 0;
    int done=0;
    for(int i=offset;i<index->groups;i+=step) {
        sweep(*index,i,out);
        ++done;
    }
    return done;
}
