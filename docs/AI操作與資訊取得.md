# AI 操作與資訊取得

2026-12-27｜全軟體設計要求已確認。全市場研究介面方案已確認，已有 API 與 CLI，bb0e59a 已通過本機正式登入及部分 API 驗證。其他模組仍依各自規劃。

## 已確認

AI 必須能極容易、極低額度地操作軟體與取得資訊，包括跨聊天室接手。不得依賴電腦操作技能操控人類前端。遵守 [AGENTS](../AGENTS.md) 的認證、背景執行、通知、資料保存及研究範圍規則。

## 全市場研究（已確認）

AI 大量參與構思、觀察與判斷。正式 API 與 CLI 須能查詢證據、提出或修訂假設、設計比較實驗、保存判斷與未解問題，並能雙向引用[獨立研究頁籤區](全市場個股研究軟體規劃.md)的同一研究脈絡。新聊天室能直接看見已知結果、反例、曾查看的資料區間與尚未驗證的推論。

## 實現與驗收

- 人類工作台與 AI 共用正式服務、權限、資料、計算與結果。提供可直接呼叫的 API／CLI，按任務列出簡短能力與參數說明，避免每次讀原始碼、猜端點或重寫腳本。
- 以穩定編號引用既有方法、資料版本、工作、事件、成品與驗證結果。可沿用舊設定只提交差異。新聊天室可按名稱或編號取得目的、設定、狀態、結果與未完成處，不需前一輪對話。
- 一次提交完整批次，本機負責計算、彙整、保存及完成或異常通知。重送同一請求應可辨識既有工作，失敗提供原因、位置與可接續方式。
- 預設傳回精簡結構化摘要。支援指定欄位、分頁、比較、按編號追查細節。保留期間、基準、單位、資料角色、實際覆蓋、異常與未計算數量。限制單次回傳量不得改變研究範圍或丟棄結果。
- 驗收以新聊天室完成真實任務為準，記錄所需呼叫次數、傳輸文字量、人工介入及是否需讀取長日誌。驗證能直接取得摘要並追到原始證據，與人類工作台指向同一份結果。

## 全市場命令入口（版本依 capabilities 判斷）

PowerShell 執行 scripts/dev/quant.ps1 help 查用法。自動使用本機登入。正式路由 /api/v1/lab/universe，研究連結 /universe?tab=records&run=17&step=0 對應 R17/C0。候選自零開始，研究編號與舊工作台分開。

- data 查來源，dataset 按 Runs、Symbols、Benchmark 組合既有行情。代號以 TW/2330 或 US/AAPL 表示。estimate 接受 JSON，Kind 可用 fetch、inventory、portfolio、events、method、replay、product。Parent 可引用同類型原工作並覆寫 Input 頂層欄位。
- run -Id 預估編號才提交。summary -Id 研究編號取狀態、範圍及首選，compare 加 -Other 第二個編號。result 分頁、trace -Offset 候選編號取已存明細。replay 和 product 建立重播與成品預估，另用 run 執行。查詢不重算。
- notes、note 讀寫研究脈絡，保留 Author（AI 或 human）、Kind、Body、Evidence、Candidate、Symbol、Date。跨對話先讀摘要及必要筆記。
- CLI 不提供行情授權。缺金鑰不得改抓不同市場冒充原工作。正式驗收涵蓋範圍見[整合紀錄](全市場個股研究軟體規劃.md)，不含全市場全量回測。

universe-4 使用 capabilities 查能力，legacy -Id 舊成品編號 只轉換受支援的訊號，batch -Json '[12,15]' 依序提交既有預估。trace -Id 研究編號 -Offset 候選編號 可加 -Symbol、-Date、-From、-Limit 分頁查已存明細。估算的 Changed 是相對父設定的頂層變動，Space 為母體，Total 為本次覆蓋量。

### 台股大漲與停滯（segments）
先檢查 capabilities 的 tasks。正式紀錄編號、來源及證據見[第一階段](台股大漲與停滯第一階段.md)。研究紀錄可依代號定位；這類工作沒有績效首選、重播或成品操作。
- `summary -Id N` 只取總數。需要代號定位時才加 `-Members`，members 的值為從 0 起算的步號。用 `result -Id N -Offset 步號 -Limit 1` 取該股摘要。
- `trace -Id N -Offset 步號 -View rallies -Limit 5` 取區間。其他視圖為 pauses、highs、path、flags、actions；positions 加 `-Date YYYY-MM-DD` 取 24 個相對位置。支援 -From、-Limit。path 的 S、O、X、M 分別為上市、上櫃、名冊內缺報、未入名冊，outside 表示期間外。
- 啟動新研究才使用 `estimate -Json '{"Kind":"segments","Input":{"Source":"已核准的資料雜湊"}}'` 及 `run -Id N`。不接受自訂日期、路徑、縮小股票池或替換分期。已完成的工作直接查詢，禁止重跑。

## 台股大漲與停滯第二階段

[研究證據與限制](台股大漲與停滯第二階段.md)記錄正式工作編號和資料指紋。直接開[正式紀錄 #2](http://127.0.0.1:8080/universe?tab=records&run=2)，或以 `& .\scripts\dev\quant.ps1 reverse -Id 2` 加以下選項。預設摘要，必要時才加 `-Detail`。所有日期限 2013–2017，工作只接續 #1 的授權帳戶。這些工作不評績效，不轉成交易成品。查歷史證據不重算。移機須連同資料庫與 `data/contest-training/1/reverse-v1/` 一起保留。

| 選項 | 內容 |
|---|---|
| `-View column -Column 495 -Role 0 -Way 0` | RSI(20) 上穿 50。角色 0 起漲低點、1 波段峰值、2 停滯首日。方向 0 轉為成立、1 轉為不成立。詳細版有 24 個位置、近鄰、案例及反例。 |
| `-View family -Family 9` | 整組週期的雙向統計。家族編號從 0 起，在工作 summary 的 reverse.Names 取名稱。 |
| `-View trace -Symbol 2330 -Date 2016-01-04 -Column 495 -Limit 5` | 該股該欄的觸發流水及指定日附近資料。可省略日期只取流水。 |
| `-View match -Symbol 2330 -Date 2016-01-04 -Limit 5` | 反查一天全部轉換，依實體欄號排列。可選家族及方向。與 trace 同樣用 -From、-Limit 翻頁。 |
| `-View scale -Period 20` | 2–240 的共同條件與先後。詳細版含逐年、兩端配對與完整 60 日對照。 |
| `-View stalls -Days 20 -Level 5` | 新高後 20 日未漲 5% 的確認與後續。詳細版含分組，省略天數或幅度可查多組。 |

API 為 `GET /api/v1/lab/universe/runs/:id/reverse?view=...`，週期用 n，其餘同名小寫。欄號 0–5 固定，單期為家族 + 27 × (N−2)。雙線從 6459 起，每對依慢線、快線遞增占 480 欄。前兩欄為 SMA 差、DIF，其餘為每個 G 的 MACD 訊號線、柱體。帶入指定訊號日查 match，比事後挑極值更適合找反例。

## 全市場資料接續

- quant.ps1 daily 查本帳戶排程。明確要求更新時才使用 daily -Json '{"Source":"twse","Enabled":true}'。支援 twse、tpex、massive，關閉用 false。台北 20:00、美東 20:25，啟動時補查最近工作日。休市或過期回應不替換原快照。失敗工作查原因後以 resume 接續。
- GET /api/v1/lab/universe/directory/{twse|tpex|nasdaq} 取當期名冊，Unclassified 保留待辨識項。歷史逐股零列列入 gaps，dataset 缺指定標的會回 missing，禁止自行刪除。逐股匯入、單次更新、研究分開排隊。
- 每日美股需要本機來源授權，與 QuantSaaS 登入分開。先以 dataset 取得 Corporate、ReferenceKey 與行情版本，整組帶入，不要只複製收盤價。非本位幣需 FX。台股檢查 Corporate 的 Audit、Notices 及事件 Official。舊版輸入需重新帶入行情以補官方核對。先查 summary、result 中的 Warnings、Performance.Gaps、ColdStarts，再解讀排名。原價補正與逐市場費率見[全市場回測可信度](全市場回測可信度.md)。

### 全市場操作驗收（bb0e59a 起）

- batch 逐筆 POST 已預估的工作編號。重送前可先 inspect，保留已啟動的工作。compare 與 trace 只讀。trace 同時傳入 Symbol、Date，命中時回傳含日期與股票的網址，交接需保留井字號後的內容。
- scripts/dev/quant-contract.ps1 使用替身驗證命令，不登入、不中斷工作。web-frontend/universe.dom.cjs 需要 jsdom 26，從專案根目錄以 `$env:NODE_PATH="$PWD\.cache\universe-render\node_modules"` 指向已安裝模組後執行 `node web-frontend/universe.dom.cjs`。只驗證隔離 DOM，沒有實際發送研究。

## 台股交易結構第三階段

[第三階段檢核與進度](台股交易結構第三階段.md)記錄本機正式替換與驗證狀態。原帳戶的 [正式工作 #3](http://127.0.0.1:8080/universe?tab=records&run=3&st=report) 可查研究判斷、結構清單與批次來源。下方 N 代入 3。只有正式版 capabilities 含 `structure` 時才可使用。查既有工作不用重跑。只讀已驗證的 #2 後續訓練研究，沒有組合年化、績效首選或驗收成績。移機保留原資料庫及整個 `data/contest-training/1/`，私人研究庫不可推上 GitHub。

- `& .\scripts\dev\quant.ps1 structure -Id N` 查整體判斷。加 `-View sources` 查批次來源。以 `result -Id N -Offset 1 -Limit 10` 查結構清單，步號從 1 起算，0 是總報告。
- `structure -Id N -Offset K` 查一件。搭配 `-View rule` 取得可解析設定，`-View nearby` 查鄰近設定，`-View pairs` 查與其餘結構的重疊。預設精簡，查完整統計、反例及個別定義才加 `-Detail`。
- `structure -Id N -Offset K -View scale -Axis 0 -From 0 -Limit 10` 查指定尺度，編號依單件報告 axes 順序，從 0 起算。尺度與鄰點是變動後的獨立重播。先漲差、先跌差以比例儲存，顯示成百分點。單件摘要的對照排除了當日有目標的股票，尺度對照僅扣除本人，不能混用。
- 單股完成路徑從下一開盤依成交限制起算，含手續費、交易稅與滑價。群組擷取比較同段調整價的價差參與比例，未扣費，未參與記零，可能為負或大於一。事後區間只能用於診斷。

- 先後比較的尺度 0 是同一收盤日，大於 0 是此前連續交易日的視窗長度，不含當天。共同退出時同日兩個方向共用一份結果。另標「原退出」時採後發條件原有的退出及期限，不能共用對稱值。每件的尺度列數含重用，整體設定總數剔除重複。

### 查第三階段原始證據

私人目錄為 `data/contest-training/1/structure-v1/`。接手查詢依任務取一項，無須重跑研究。禁止把私人公式、逐檔資料和判讀推上 GitHub。

| 需要的資訊 | 最小入口 |
|---|---|
| 人看結論、反例與操作連結 | 本機 `第三階段判讀.md`，按主題或案例跳至正式工作。 |
| 定位一件結構 | `outlook-final.json` 的 `Index` 以代碼索引，值含 `step`、批次與名稱。以步號查 `-View rule`，不可拿清單篩選後的列號代替。 |
| 有無機會重複 | `-View pairs`，同股同日的目標重疊與兩邊實際參與同一波漲勢須分開。互補性不能直接當成組合損益。 |
| 為何有不同的兩端數字 | 清單「進出皆近」與同股等長原統計先挑最近賣單，會漏掉部分完整交易。單件「進出皆近請用逐筆數」列差異。以 `TimingAudit[代碼].Paired` 為可觀察段逐筆數，`NearBoth` 是原數，`Added` 是補計，`Matched` 僅含同日起訖可比分組。 |
| 核對完成範圍 | `confirmed-final.json` 對照正式工作編號、摘要、逐頁數量和設定數。`catalog-proof-final.json` 的 `pages` 指向各件內容指紋。`build-final.json` 列批次順序，假說形成過程見私人 `輪次.md`。 |

進場與退出的固定期間試單是兩個不同問題。相近對手按當時強度、波動分層，進場對當日無目標者，退出對持續有目標者。兩件直接比較時只取互斥事件，先算同日同層各側均值，再按較少一側的檔數加權。區間與時段移除只供訓練內診斷，不能替代測驗或開獎。
