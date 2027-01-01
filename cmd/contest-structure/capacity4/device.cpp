// Test-only OpenCL comparison. The input is emitted by DeviceInput after
// all source and training-window checks. No account data is persisted.
#include "../../contest-training/capacity/ocl.hpp"
#include "ledger.cpp"

namespace {
constexpr int tile=8, pairs=256, lanes=32;
struct Record { Session tape[width]; Ranking scores; Bits goal[pairs]; };
struct Plan { double exposure[3],equal; Bits wanted; unsigned start,pad; };
struct Balance { double cash,equity,fees; std::uint64_t trades; };
using Ranks=std::array<std::uint16_t,4>;
static_assert(sizeof(Plan)==256 && sizeof(Balance)==32);
static_assert(sizeof(Record)==width*64+sizeof(Ranking)+pairs*sizeof(Bits));
template<class T> void put(cl::ptr buffer, const T *values, size_t n) {
    cl::ok(cl::EnqueueWriteBuffer(cl::queue,buffer,1,0,n*sizeof(T),values,0,nullptr,nullptr));
}
template<class T> void take(cl::ptr buffer,T *values,size_t off,size_t n) {
    cl::ok(cl::EnqueueReadBuffer(cl::queue,buffer,1,off*sizeof(T),n*sizeof(T),values,0,nullptr,nullptr));
}
void allocate(const Ranking &row,const Bits &goal,Plan &config,Ranks *rank,const Pair *table) {
    Ranked r;
    std::uint16_t ids[width];
    const int n=r.build(row,goal,Bits{},table,ids);
    if(n<0) fail("invalid rank");
    config=Plan{};
    if(!n) return;
    config.wanted=r.wanted;
    config.start=unsigned(n*(n-1)/2);
    config.equal=1./n;
    for(int k=0;k<3;++k) config.exposure[k]=r.exposure[k][0];
    for(int k=0;k<n;++k) {
        const int j=ids[k];
        for(int i=0;i<4;++i) {
            const int p=row.key[j].pos[i], w=p/64;
            const Word before=(Word(1)<<(p%64))-1;
            rank[j][i]=std::uint16_t(r.start[i][w]-population(r.picked[i][w]&before));
        }
    }
}
int probe(int i) {return i*16+(i*7+5)%16;}
struct TestRun {
    int count;
    cl::ptr kernel, market, plan, ranks, table, units, pending, held, balance, daily, actions, failure;
    vector<Pair> weights;
    vector<Plan> orders;
    vector<Ranks> positions;
    vector<Session> tape;
    vector<Balance> output;
    vector<Bits> events;
    double prepare=0,device=0,verify=0;
    std::uint64_t checked=0,holdings=0;
    std::uint64_t allocated=0;
    explicit TestRun(int n):count(n),weights(width*(width+1)/2),orders(tile*n),
        positions(size_t(tile)*n*width),tape(tile*width),output(tile*n*lanes),events(tile) {
        for(int z=1;z<=width;++z) {
            double den=double(z*(z+1)),q=den*(2*z+1);
            for(int k=1;k<=z;++k)
                weights[z*(z-1)/2+k-1]=Pair{2.*k/den,6.*k*k/q};
        }
        kernel=cl::kernel("settle");
        market=cl::buf(tape.size()*sizeof(Session));
        plan=cl::buf(orders.size()*sizeof(Plan));
        ranks=cl::buf(positions.size()*sizeof(Ranks));
        table=cl::upload(weights);
        units=cl::buf(size_t(n)*width*lanes*sizeof(double));
        pending=cl::buf(size_t(n)*width*lanes*sizeof(double));
        held=cl::buf(n*sizeof(Bits));
        balance=cl::buf(n*lanes*sizeof(Balance));
        daily=cl::buf(output.size()*sizeof(Balance));
        actions=cl::buf(tile*sizeof(Bits));
        failure=cl::buf(n*lanes*sizeof(int));
        if(cl::alloc>160*1024*1024) fail("device test budget");
    }
    ~TestRun() {
        for(auto q:{market,plan,ranks,table,units,pending,held,balance,daily,actions,failure})
            cl::ok(cl::ReleaseMemObject(q));
        cl::ok(cl::ReleaseKernel(kernel));
    }
    void run(const char *path,int stripe,int sessions) {
        ifstream data(path,ios::binary);
        data.exceptions(ios::failbit|ios::badbit);
        unsigned head[4];
        Terms terms;
        data.read(reinterpret_cast<char *>(head),sizeof head);
        data.read(reinterpret_cast<char *>(&terms),sizeof terms);
        if(head[0]!=0x34435351 || head[1]!=width || head[2]!=days || head[3]!=pairs)
            fail("invalid input");
        vector<int> selected, ids;
        for(int k=0;k<count;++k) {
            int id=(count==16)?probe(k):stripe*count+k;
            ids.push_back(id);
            if(id==probe(id/16)) selected.push_back(k);
        }
        vector<Work> books(selected.size());
        for(auto &w:books) clear(w.book);
        vector<double> blank(width*lanes,0.);
        for(int k=0;k<count;++k)
            cl::ok(cl::EnqueueWriteBuffer(cl::queue,units,1,size_t(k)*width*lanes*sizeof(double),
                blank.size()*sizeof(double),blank.data(),0,nullptr,nullptr));
        vector<Balance> initial(count*lanes,Balance{1.e6,1.e6,0,0});
        vector<Bits> empty(count);
        vector<int> errors(count*lanes);
        cl::send(held,empty);
        cl::send(balance,initial);
        cl::send(failure,errors);
        vector<Record> block(tile+1);
        data.read(reinterpret_cast<char *>(&block[0]),sizeof(Record));
        vector<double> last(width);
        for(int d=1;d<sessions;d+=tile) {
            const double begin=now();
            int batch=std::min(tile,sessions-d);
            data.read(reinterpret_cast<char *>(&block[1]),batch*sizeof(Record));
            for(int t=0;t<batch;++t) {
                const auto &prior=block[t];
                auto &acts=events[t];
                acts=Bits{};
                for(int j=0;j<width;++j) {
                    Session s=block[t+1].tape[j];
                    if(!s.open) {
                        s.open=last[j];
                        s.capacity=s.dividend=s.split=0;
                    }
                    if(s.close) last[j]=s.close;
                    else s.close=last[j];
                    if(s.split || s.dividend) set(acts,j);
                    std::memset(s.padding,0,sizeof s.padding);
                    tape[t*width+j]=s;
                }
                for(int k=0;k<count;++k) {
                    auto &q=orders[t*count+k];
                    allocate(prior.scores,prior.goal[ids[k]],q,&positions[(t*count+k)*width],weights.data());
                    for(auto m:q.wanted) allocated+=population(m);
                }
            }
            const double ready=now();
            put(market,tape.data(),batch*width);
            put(plan,orders.data(),batch*count);
            put(ranks,positions.data(),batch*count*width);
            put(actions,events.data(),batch);
            cl::run(kernel,count*lanes,lanes,market,plan,ranks,table,units,pending,held,balance,daily,actions,failure,
                batch,terms.buy,terms.sell+terms.tax,terms.slip);
            take(daily,output.data(),0,batch*count*lanes);
            const double complete=now();
            // Compare balances for every date and units at every tile boundary.
            for(size_t a=0;a<selected.size();++a) {
                const int k=selected[a];
                auto &w=books[a];
                const auto &b=w.book;
                for(int t=0;t<batch;++t) {
                    if(day<false>(w,block[t].scores,block[t].goal[ids[k]],block[t+1].tape,weights.data(),terms,nullptr))
                        fail("CPU reference");
                    for(int i=0;i<28;++i) {
                        if(i==3) continue;
                        const auto &v=output[(t*count+k)*lanes+i];
                        if(v.cash!=b.cash.x[i/4][i%4] || v.equity!=b.equity.x[i/4][i%4] ||
                           v.fees!=b.fees.x[i/4][i%4] || v.trades!=std::uint64_t(b.trades.x[i/4][i%4]))
                            fail("device balances differ at day "+to_string(d+t)+" lane "+to_string(i));
                        ++checked;
                    }
                }
                take(units,blank.data(),size_t(k)*width*lanes,blank.size());
                for(int j=0;j<width;++j)
                    for(int i=0;i<28;++i) {
                        if(i==3) continue;
                        if(blank[j*lanes+i]!=b.units[j].x[i/4][i%4]) fail("device holdings differ");
                        ++holdings;
                    }
            }
            block[0]=block[batch];
            prepare+=ready-begin;
            device+=complete-ready;
            verify+=now()-complete;
        }
        cl::recv(failure,errors);
        for(auto v:errors) if(v) fail("invalid device cash or equity");
    }
};
}

int main(int argc,char **argv) {
    protect();
    if(argc!=3 || (string(argv[2])!="pilot" && string(argv[2])!="probe")) fail("arguments");
    const bool small=string(argv[2])=="pilot";
    auto start=now();
    ifstream kernel("cmd/contest-structure/capacity4/device.cl");
    if(!kernel) fail("device source");
    string source((istreambuf_iterator<char>(kernel)),istreambuf_iterator<char>());
    cl::init(source);
    {
        TestRun test(small?16:128);
        int batches=small?1:2, sessions=small?81:days;
        for(int i=0;i<batches;++i) test.run(argv[1],i,sessions);
        if(test.checked!=std::uint64_t(16*27*(sessions-1))) fail("check coverage");
        printf("pairs=%d dates=%d target_slots=%llu balance_checks=%llu position_checks=%llu differences=0\n",
            test.count*batches,sessions,(unsigned long long)test.allocated,(unsigned long long)test.checked,(unsigned long long)test.holdings);
        printf("vram_MiB=%.1f prepare_s=%.6f transfers_and_kernel_s=%.6f verify_s=%.6f wall_s=%.6f\n",
            cl::alloc/1048576.,test.prepare,test.device,test.verify,now()-start);
    }
    cl::ok(cl::ReleaseProgram(cl::prog));
    cl::ok(cl::ReleaseCommandQueue(cl::queue));
    cl::ok(cl::ReleaseContext(cl::ctx));
    peaks();
}
