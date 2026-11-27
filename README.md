# 多網站管理後端 (全雲端架構：Cloud Run + Cloud Firestore + Ably)

這是一個專為**管理多個網站**設計的 Go 語言後端服務，針對 **全雲端開發與部署** 最佳化：
- **後端託管**：Google Cloud Run（免費額度：每月 200 萬次請求、180,000 vCPU-秒、360,000 GiB-秒；亦可使用 Google AI Pro 每月 \$10 美元雲端額度折抵）
- **資料庫**：Google Cloud Firestore（免費額度：1 GiB 儲存、每日 5 萬次讀取 / 2 萬次寫入）
- **即時通訊**：Ably（Free 方案永久免費：每月 500 MAU，提供 Pub/Sub 與 Token Auth）
- **免本機裝環境**：可用 **Firebase Studio**（Google AI Pro 內含 30 個工作區）或 **Google Cloud Shell**（免費瀏覽器終端機）直接編譯、測試與部署。

---

## 功能架構

1. **多網站管理 (Admin REST API)**
   - 新增、查詢、更新、停用/啟用與刪除多個網站
   - 每個網站自動配發獨立的 `X-Site-Key`（支援金鑰輪替 `rotate-key`）
   - 更新設定時同步寫入 Firestore 並透過 Ably 即時推播給目標網站
2. **即時指令與全域廣播 (Ably Pub/Sub)**
   - 單站指令：`POST /api/v1/sites/{id}/commands` → 推播至 `site:{id}:commands` 並寫入 Firestore 子集合 `sites/{id}/commands`
   - 全域廣播：`POST /api/v1/sites/broadcast` → 推播至 `sites:broadcast`
3. **網站端 Agent 介面 (`X-Site-Key` 驗證)**
   - `GET /api/v1/agent/config`：拉取最新網站設定
   - `POST /api/v1/agent/heartbeat`：回報在線狀態與監控指標，並透過 `admin:events` 即時更新管理面板
   - `GET /api/v1/agent/ably-token`：核發最小權限的 Ably `TokenRequest`（僅限存取自己網站的頻道與全域廣播）
4. **內建管理面板**
   - 部署後直接打開 Cloud Run 產生的 HTTPS 網址，即可進行操作與即時事件監看。

---

## 全雲端零本機安裝部署步驟

### 步驟 1：啟用 Cloud Firestore 與 Ably
1. 前往 [Firebase Console](https://console.firebase.google.com/) 建立專案，啟用 **Firestore Database**（標準版，選單一區域例如 `us-central1` 或 `asia-east1`）。
2. 前往 [Ably Dashboard](https://ably.com/) 建立免費 App，複製 **API Key**（格式：`appId.keyId:keySecret`）。

### 步驟 2：用雲端終端機一鍵部署到 Cloud Run（免在本機安裝 Go / Docker）
1. 將本專案上傳至 GitHub（或直接壓縮上傳至 **Google Cloud Shell** / 在 **Firebase Studio** 開啟）。
2. 在 Google Cloud Shell（或 Firebase Studio 終端機）進入專案目錄，執行：

```bash
# 1. 指定您的 GCP 專案
gcloud config set project 你的-GCP-PROJECT-ID

# 2. 啟用 Cloud Run、Cloud Build 與 Firestore API
gcloud services enable run.googleapis.com cloudbuild.googleapis.com firestore.googleapis.com

# 3. 雲端建置並部署至 Cloud Run（使用 Dockerfile 在雲端跑 go mod tidy / go test / build）
gcloud run deploy multi-site-manager \
  --source . \
  --region us-central1 \
  --allow-unauthenticated \
  --set-env-vars "STORAGE_DRIVER=firestore,ADMIN_TOKEN=請改成高強度密碼,ABLY_API_KEY=你的-ABLY-API-KEY"
```

> **說明**：
> - 在 Cloud Run 上執行時，後端會透過預設服務帳戶（ADC）與 `firestore.DetectProjectID` **自動連線到同專案的 Firestore**，完全不需要下載或管理 `service-account.json` 金鑰檔。
> - `us-central1` 為 Cloud Run 免費額度適用區域之一；若想將免費額度最大化，建議 Firestore 與 Cloud Run 都放在 `us-central1`。

---

## 被管理的網站如何接入（JavaScript 範例）

```javascript
import Ably from 'ably';

const BACKEND_URL = 'https://你的-cloud-run-網址.run.app';
const SITE_API_KEY = 'sk_site_建立網站時取得的值';

const ably = new Ably.Realtime({
  authCallback: async (_, callback) => {
    try {
      const res = await fetch(`${BACKEND_URL}/api/v1/agent/ably-token`, {
        headers: { 'X-Site-Key': SITE_API_KEY }
      });
      const tokenRequest = await res.json();
      callback(null, tokenRequest);
    } catch (err) {
      callback(err, null);
    }
  }
});

// 訂閱專屬頻道（設定變更、單站指令）
ably.channels.get('site:你的site_id:commands').subscribe((msg) => {
  console.log('收到後台指令:', msg.name, msg.data);
});

// 訂閱全域廣播
ably.channels.get('sites:broadcast').subscribe((msg) => {
  console.log('收到全域廣播:', msg.name, msg.data);
});
```
