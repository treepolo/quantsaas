// Included in the Windows capacity ledger only. The plan is immutable
// across every pair, the book and order scratch are private to the caller.
struct DayPlan { Bits actions; double inverse[width]; };

template<bool entering>
inline void planBuy(const Divider &div,const Values &nav,const Values &v,
        const F equalCapital,Values &units,Values &pending,Values &need,
        Book &b,Values &late,const Session &s,F slip,F buyRate,F saleRate) {
    const F limit=broadcast(s.capacity), open=broadcast(s.open);
    auto &cash=s.late?late:b.cash;
    for(int i=0;i<groups;++i) {
        const F old=entering?zero():units.x[i];
        const F capital=i?nav.x[i]*v.x[i]:equalCapital;
        const F change=div.delta(capital,old);
        const F inc=_mm256_min_pd(entering?change:_mm256_max_pd(change,zero()),limit);
        pending.x[i]=inc;
        need.x[i]+=((inc*open)*slip)*buyRate;
        if constexpr(!entering) {
            if(s.sell) {
                const F dec=_mm256_max_pd(_mm256_min_pd(change,zero()),-limit);
                const F gross=dec*broadcast(s.sell), fee=gross*saleRate;
                cash.x[i]-=gross+fee;
                units.x[i]=old+dec;
                b.fees.x[i]+=fee;
                b.trades.x[i]=count(b.trades.x[i],_mm256_cmp_pd(dec,zero(),_CMP_LT_OQ));
            }
        }
    }
}

// With a zero target, fractional holdings from a split are sold too.
// A locked sale leaves the original units untouched.
inline void exitPosition(Book &b,Values &late,Values &units,const Session &s,F saleRate) {
    if(!s.sell) return;
    auto &cash=s.late?late:b.cash;
    const F limit=broadcast(s.capacity), sell=broadcast(s.sell);
    for(int i=0;i<groups;++i) {
        const F old=units.x[i],dec=-_mm256_min_pd(old,limit);
        const F gross=dec*sell, fee=gross*saleRate;
        cash.x[i]-=gross+fee;
        units.x[i]=old+dec;
        b.fees.x[i]+=fee;
        b.trades.x[i]=count(b.trades.x[i],_mm256_cmp_pd(dec,zero(),_CMP_LT_OQ));
    }
}

inline bool live4(const Values &units){
    F any=zero();
    for(auto x:units.x) any=_mm256_max_pd(any,x);
    return _mm256_movemask_pd(_mm256_cmp_pd(any,zero(),_CMP_GT_OQ))!=0;
}

inline int preparedDay(Work &w,const Ranking &scores,const Bits &goal,const Session *tape,
                       const Pair *table,const Terms &terms,Values *audit,const DayPlan &plan) {
    auto &b=w.book;
    Ranked r;
    r.equal=zero(); // liquidation days can have holdings but no targets
    const int n=r.build(scores,goal,b.held,table,w.ids);
    if(n<0) return 1;
    if(!n) {b.equity=b.cash;return 0;}
    // Dividends must all reach cash before the first opening valuation.
    for(int z=0;z<words;++z) for(Word m=plan.actions[z]&b.held[z];m;m&=m-1) {
        const int j=64*z+low(m);
        const auto &s=tape[j];
        auto &units=b.units[j];
        if(s.split>0 && s.split!=1)
            for(auto &x:units.x) x*=broadcast(s.split);
        if(s.dividend)
            for(int i=0;i<groups;++i) b.cash.x[i]+=units.x[i]*broadcast(s.dividend);
    }
    Values nav=b.cash,need{},late{};
    for(int z=0;z<words;++z) for(Word m=b.held[z];m;m&=m-1) {
        const int j=64*z+low(m);
        const F price=broadcast(tape[j].open?tape[j].open:b.last[j]);
        for(int i=0;i<groups;++i) nav.x[i]+=b.units[j].x[i]*price;
    }
    const F slip=broadcast(1+terms.slip), buyRate=broadcast(1+terms.buy);
    const F saleRate=broadcast(-(terms.sell+terms.tax));
    const F equalCapital=nav.x[0]*r.equal;
    Bits next{};
    int buys=0;
    for(int k=0;k<n;++k) {
        const int j=w.ids[k];
        const auto &s=tape[j];
        auto &u=b.units[j];
        const bool wanted=bit(r.wanted,j);
        const bool executable=s.open && s.capacity;
        Values v{};
        if(wanted && (audit || executable)) r.weights(scores.key[j],v);
        if(audit) audit[j]=v;
        if(executable && wanted) {
            const Divider div(s.open,plan.inverse[j]);
            if(bit(b.held,j))
                planBuy<false>(div,nav,v,equalCapital,u,w.add[buys],need,b,late,s,slip,buyRate,saleRate);
            else
                planBuy<true>(div,nav,v,equalCapital,u,w.add[buys],need,b,late,s,slip,buyRate,saleRate);
            // Locked buys consume the same reservation but never settle.
            if(s.buy) {
                w.ids[buys++]=static_cast<std::uint16_t>(j);
                continue;
            }
        } else if(executable) {
            exitPosition(b,late,u,s,saleRate);
        }
        if(live4(u)) set(next,j);
        else b.last[j]=0;
    }
    Values scale;
    bool scaled=false;
    for(int i=0;i<groups;++i) {
        const F shortage=_mm256_cmp_pd(need.x[i],b.cash.x[i],_CMP_GT_OQ);
        scale.x[i]=broadcast(1.);
        if(_mm256_movemask_pd(shortage)) {
            scaled=true;
            const F den=_mm256_blendv_pd(broadcast(1.),need.x[i],shortage);
            const F factor=_mm256_max_pd(zero(),b.cash.x[i]/den);
            scale.x[i]=_mm256_blendv_pd(broadcast(1.),factor,shortage);
        }
    }
    const F rate=broadcast(terms.buy);
    for(int k=0;k<buys;++k) {
        const int j=w.ids[k];
        const F price=broadcast(tape[j].buy);
        auto &u=b.units[j];
        for(int i=0;i<groups;++i) {
            const F inc=w.add[k].x[i];
            const F add=_mm256_floor_pd(scaled?inc*scale.x[i]:inc);
            const F gross=add*price,fee=gross*rate;
            b.cash.x[i]-=gross+fee;
            b.fees.x[i]+=fee;
            u.x[i]+=add;
            b.trades.x[i]=count(b.trades.x[i],_mm256_cmp_pd(add,zero(),_CMP_GT_OQ));
        }
        if(live4(u)) set(next,j);
        else b.last[j]=0;
    }
    for(int i=0;i<groups;++i) {
        if(_mm256_movemask_pd(_mm256_cmp_pd(b.cash.x[i],broadcast(-.01),_CMP_GE_OQ))!=15) return 2;
        b.cash.x[i]+=late.x[i];
        b.equity.x[i]=b.cash.x[i];
    }
    b.held=next;
    for(int z=0;z<words;++z) for(Word m=next[z];m;m&=m-1) {
        const int j=64*z+low(m);
        if(tape[j].close) b.last[j]=tape[j].close;
        const F close=broadcast(b.last[j]);
        for(int i=0;i<groups;++i) b.equity.x[i]+=b.units[j].x[i]*close;
    }
    for(auto x:b.equity.x)
        if(_mm256_movemask_pd(_mm256_and_pd(_mm256_cmp_pd(x,zero(),_CMP_GT_OQ),
                _mm256_cmp_pd(x,broadcast(INFINITY),_CMP_LT_OQ)))!=15) return 3;
    return 0;
}
