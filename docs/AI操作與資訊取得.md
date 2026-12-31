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

## 全市場資料接續

- quant.ps1 daily 查本帳戶排程。明確要求更新時才使用 daily -Json '{"Source":"twse","Enabled":true}'。支援 twse、tpex、massive，關閉用 false。台北 20:00、美東 20:25，啟動時補查最近工作日。休市或過期回應不替換原快照。失敗工作查原因後以 resume 接續。
- GET /api/v1/lab/universe/directory/{twse|tpex|nasdaq} 取當期名冊，Unclassified 保留待辨識項。歷史逐股零列列入 gaps，dataset 缺指定標的會回 missing，禁止自行刪除。逐股匯入、單次更新、研究分開排隊。
- 每日美股需要本機來源授權，與 QuantSaaS 登入分開。先以 dataset 取得 Corporate、ReferenceKey 與行情版本，整組帶入，不要只複製收盤價。非本位幣需 FX。台股檢查 Corporate 的 Audit、Notices 及事件 Official。舊版輸入需重新帶入行情以補官方核對。先查 summary、result 中的 Warnings、Performance.Gaps、ColdStarts，再解讀排名。原價補正與逐市場費率見[全市場回測可信度](全市場回測可信度.md)。

### 全市場操作驗收（bb0e59a 起）

- batch 逐筆 POST 已預估的工作編號。重送前可先 inspect，保留已啟動的工作。compare 與 trace 只讀。trace 同時傳入 Symbol、Date，命中時回傳含日期與股票的網址，交接需保留井字號後的內容。
- scripts/dev/quant-contract.ps1 使用替身驗證命令，不登入、不中斷工作。web-frontend/universe.dom.cjs 需要 jsdom 26，從專案根目錄以 `$env:NODE_PATH="$PWD\.cache\universe-render\node_modules"` 指向已安裝模組後執行 `node web-frontend/universe.dom.cjs`。只驗證隔離 DOM，沒有實際發送研究。
