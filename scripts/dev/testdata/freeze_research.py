import sqlite3,json,pathlib,os,hashlib
d=pathlib.Path(os.environ['S6ROOT'])
import zipfile
source=pathlib.Path('.cache/stage6')
for row in (source/'hashes.txt').read_text().splitlines():
    name,digest=row.split()
    if name not in ('base.db','base.zip'):raise ValueError('unexpected snapshot')
    with (source/name).open('rb') as f:
        if hashlib.file_digest(f,'sha256').hexdigest()!=digest:raise ValueError('snapshot changed')
c=sqlite3.connect((source/'base.db').resolve().as_uri()+'?mode=ro&immutable=1',uri=True)
c.execute('pragma query_only=on')
models=[dict(id=i,kind=t,key=k,params=json.loads(p)) for i,t,k,p in c.execute("select id,asset_target,instrument_id,params_json from resonance_saved_models where interval='1d' and spec_type='legacy' order by id")]
assert len(models)==33
with zipfile.ZipFile(source/'base.zip') as frozen:
    g=json.loads(frozen.read('data/tx_roll_gaps.json').decode('utf-8-sig'))
series={}
for key in sorted({x['key'] for x in models}):
 bars=[]
 for ts,o,h,l,z,v in c.execute("select open_time,open,high,low,close,volume from k_lines where instrument_id=? and interval='1d' order by open_time",(key,)):
  b=dict(time_ms=ts,open=o,high=h,low=l,close=z,volume=v)
  if key=='TX_DAY' and str(ts) in g:b.update(rolled=True,roll_gap=g[str(ts)])
  assert not bars or ts>bars[-1]['time_ms']
  bars.append(b)
 series[key]=bars
 print(key,len(bars),sum(b.get('rolled',False) for b in bars))
data=json.dumps(dict(series=series,models=models),allow_nan=False).encode()
if hashlib.sha256(data).hexdigest()!='e09889386d04f7380233b39d2d0095b8293be1cbcf4fb54004475970a024ccdf':raise ValueError('different historical data')
(d/'input.json').write_bytes(data)
print(hashlib.sha256(data).hexdigest())
(d/'overlay.json').write_text(json.dumps({'Replace':{str(pathlib.Path('internal/resonance/stage2_audit_test.go').resolve()):str(pathlib.Path('scripts/dev/testdata/freeze_research_test.go').resolve())}}))
