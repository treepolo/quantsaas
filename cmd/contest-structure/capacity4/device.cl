// Each group advances one portfolio pair. Lanes 0..2 are equal weights,
// lanes 4..27 use one of the four ranks. All 32 lanes reach each barrier.
#pragma OPENCL EXTENSION cl_khr_fp64 : enable
#pragma OPENCL FP_CONTRACT OFF
#define WIDTH 1707
#define WORDS 54
typedef struct {double open,close,capacity,buy,sell,split,dividend; ulong late;} Session;
typedef struct {double exposure[3],equal; uint target[WORDS],start,pad;} Plan;
typedef struct {double cash,equity,fees; ulong trades;} Balance;
#define EACH(mask) for(int w=0;w<WORDS;++w) for(uint m=(mask);m;m&=m-1)
#define ITEM (w*32+31-(int)clz(m&-m))
#define SLOT (((p*WIDTH+j)<<5)+lane)

__kernel __attribute__((reqd_work_group_size(32,1,1)))
void settle(__global const Session *market,__global const Plan *plan,
            __global const ushort4 *rank,__global const double2 *table,
            __global double *units,__global double *pending,__global uint *carry,
            __global Balance *balances,__global Balance *daily,
            __global const uint *actions,__global int *failure,
            int days,double buyRate,double sellRate,double slip) {
    const int lane=get_local_id(0), p=get_group_id(0), count=get_num_groups(0);
    const int account=p*32+lane;
    const int exposure=lane<3?lane:((lane-4)>>3);
    const int kind=lane<3?0:1+(((lane-4)>>2)&1);
    const int method=lane&3;
    const int used=lane<3 || (lane>=4 && lane<28);
    __local uint held[WORDS],active[WORDS],next[WORDS];
    for(int w=lane;w<WORDS;w+=32) held[w]=carry[p*WORDS+w];
    Balance b=balances[account];
    barrier(CLK_LOCAL_MEM_FENCE);
    for(int day=0;day<days;++day){
        const int at=day*count+p;
        __global const Plan *q=plan+at;
        __global const Session *prices=market+day*WIDTH;
        for(int w=lane;w<WORDS;w+=32) {
            active[w]=q->target[w]|held[w];
            next[w]=0;
        }
        barrier(CLK_LOCAL_MEM_FENCE);
        if(used) {
            EACH(held[w]&actions[day*WORDS+w]) {
                const int j=ITEM;
                double x=units[SLOT];
                double split=prices[j].split;
                if(split>0.) x*=split;
                units[SLOT]=x;
                b.cash+=x*prices[j].dividend;
            }
            double capital=b.cash;
            EACH(held[w]) {
                const int j=ITEM;
                capital+=units[SLOT]*prices[j].open;
            }
            double late=0., need=0.;
            const double e=q->exposure[exposure];
            EACH(active[w]) {
                const int j=ITEM;
                __global const Session *s=prices+j;
                if(s->capacity==0.) continue;
                double weight=0.;
                if(q->target[w]&(m&-m)){
                    double base=q->equal;
                    if(kind) {
                        ushort4 rr=rank[at*WIDTH+j];
                        const int pos=method==0?rr.x:method==1?rr.y:method==2?rr.z:rr.w;
                        double2 v=table[q->start+pos-1];
                        base=kind==1?v.x:v.y;
                    }
                    weight=e*base;
                }
                const double x=units[SLOT];
                const double want=(capital*weight)/s->open;
                const double diff=want==x?0.:floor(want)-x;
                const double inc=fmin(fmax(diff,0.),s->capacity);
                pending[SLOT]=inc;
                need+=((inc*s->open)*(1.+slip))*(1.+buyRate);
                if(diff<0. && s->sell>0.) {
                    const double delta=fmax(diff,-s->capacity);
                    const double gross=delta*s->sell,fee=gross*(-sellRate);
                    if(s->late) late-=gross+fee;
                    else b.cash-=gross+fee;
                    units[SLOT]=x+delta;
                    b.fees+=fee;
                    ++b.trades;
                }
            }
            const double scale=need>b.cash?fmax(0.,b.cash/need):1.;
            EACH(q->target[w]) {
                const int j=ITEM;
                __global const Session *s=prices+j;
                if(!s->capacity || !s->buy) continue;
                const double add=floor(pending[SLOT]*scale);
                if(add>0.) {
                    const double gross=add*s->buy,fee=gross*buyRate;
                    b.cash-=gross+fee;
                    units[SLOT]+=add;
                    b.fees+=fee;
                    ++b.trades;
                }
            }
            if(!(b.cash>=-.01)) failure[account]=1;
            b.cash+=late;
            b.equity=b.cash;
            for(int w=0;w<WORDS;++w) {
                uint have=0;
                for(uint m=active[w];m;m&=m-1) {
                    const int j=ITEM;
                    const double x=units[SLOT];
                    b.equity+=x*prices[j].close;
                    if(x>0.) have|=m&-m;
                }
                if(have) atomic_or(next+w,have);
            }
            if(!(b.equity>0.) || !isfinite(b.equity)) failure[account]=2;
            daily[at*32+lane]=b;
        }
        barrier(CLK_LOCAL_MEM_FENCE);
        for(int w=lane;w<WORDS;w+=32) held[w]=next[w];
        barrier(CLK_LOCAL_MEM_FENCE);
    }
    for(int w=lane;w<WORDS;w+=32) carry[p*WORDS+w]=held[w];
    if(used) balances[account]=b;
}
