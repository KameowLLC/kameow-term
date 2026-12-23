# kameow-term（繁體中文）

> 本文件是 [README.md](../README.md) 的中文摘要，內容以英文版為準。

給手機用的網頁終端機：瀏覽器裡的真實 shell，螢幕鍵盤上方有一排**可以自己定義的按鍵**
（`Ctrl+C`、`Esc`、連續按鍵、整段指令）。手機不用安裝任何東西，桌面瀏覽器也能用。

kameow-term 只聽 127.0.0.1，應該放在 Cloudflare Access 這類會驗證身分的代理後面。
它自己也會驗證每個請求：開了 Access 驗證時看 Access token，否則看自己的登入權杖。
登入的人就拿得到 shell，對外開放前請先讀[安全性](#安全性)。

## 特色

- 在網頁上直接新增、修改、排序、刪除按鍵
- 按鍵可以是單一組合鍵（`Ctrl+C`）、連續按鍵（`Esc` 之後打 `:wq`），或一段文字指令
- 所有按鍵都可以自訂：Esc、Tab、鎖定式 Ctrl 與 Alt、方向鍵都是一般按鈕，可以修改、移動或刪除，排成一到三排
- 每個連線就是你的 login shell（`$SHELL -l`），重新整理或斷線時這個 shell 就會結束
- 手指滑動可往回捲動；使用滑鼠的程式會收到滾輪事件
- 點 **複製** 可以在手機上選取並複製終端機的文字，包含往回捲的內容
- 內附的英文字型寬度剛好是中文字的一半，中英文不必縮放就能對齊，字和字之間不會有空隙；點 **⚙** 可以換字型和大小
- 按鍵設定存在伺服器，所有裝置共用；另一台裝置已經改過時，儲存會被拒絕並重新載入
- 單一執行檔，支援 Linux 與 macOS（amd64、arm64），執行時不需要其他套件
- 介面有英文和繁體中文，預設依瀏覽器語言顯示，也可以點 **⚙** 自己選

## 快速開始

從 [Releases](https://github.com/KameowLLC/kameow-term/releases) 下載對應平台的壓縮檔
（可以用 [GitHub CLI](https://cli.github.com) 確認檔案是由這個 repo 編譯的：
`gh attestation verify <檔案> --repo KameowLLC/kameow-term`。
macOS 版沒有 Apple 簽章，用瀏覽器下載的話可能會被擋下，請在複製到別的位置之前先執行
`xattr -d com.apple.quarantine kameow-term_*/kameow-term`；用 `curl -LO` 下載則不會被擋），
或用 Go 1.24 以上安裝（目前還沒有 Homebrew tap）：

```sh
go install github.com/KameowLLC/kameow-term/cmd/kameow-term@latest
kameow-term
```

Debian、Ubuntu、Fedora 和 RHEL 系統也可以從同一個頁面下載 `.deb` 或 `.rpm` 安裝
（`sudo apt install ./kameow-term_*_amd64.deb` 或 `sudo dnf install ./kameow-term-*.x86_64.rpm`）。
套件會把執行檔放在 `/usr/bin`、裝好 systemd 單元 `kameow-term@.service`，但不會自動啟動；
要啟動自己的服務請執行 `sudo systemctl enable --now kameow-term@$USER`，細節見 [Deployment](deployment.md#running-as-a-service)。

執行 `kameow-term -login-url` 取得登入連結並開啟它，瀏覽器之後會記住登入狀態。參數和按鍵編輯方式見 [Usage](usage.md)，
要從手機連線請照 [Deployment](deployment.md) 設定。

## 已知問題

問題以檔案形式記錄在 [`issues/`](../issues)：尚未解決的在
[`issues/things-that-do-not-work/`](../issues/things-that-do-not-work)，
已修好的在 [`issues/things-that-now-work/`](../issues/things-that-now-work)。

## 安全性

- 每個請求都由 kameow-term 自己驗證：開了 Access 驗證時看 Access JWT；沒開時，瀏覽器必須持有登入權杖。
  權杖存在 `<config dir>/kameow-term/token`（權限 0600），不會寫進 log。即使只聽 loopback 也需要它，
  因為本機的任何帳號和程式都能連到 127.0.0.1。
- 登入 cookie 會被同一主機上其他 port 的服務收到：瀏覽器的 cookie 只分主機名稱、不分 port，而 `kameow_auth`
  cookie 裡就是登入權杖本身。如果你用 `http://127.0.0.1:7681`（或區網 IP）開 kameow-term，同一個位址上任何
  port 的其他網頁服務，只要瀏覽器造訪它就會收到權杖，進而能開你的 shell。經由 `term.example.com` 這類 Tunnel
  主機名稱使用時不受影響。在多人共用的機器上，請開 Access 驗證或使用專屬主機名稱，並且不要用已登入的瀏覽器瀏覽其他本機服務。
- `-no-auth` 會關掉登入權杖，只允許搭配 loopback 位址，也不能和 `-allowed-host` 一起用（否則連得到那個主機名稱的人都能拿到你的 shell），
  經由代理轉來的請求也一律拒絕。
  這時本機任何帳號或程式仍然能拿到你的 shell，只適合在單人機器上測試。
- WebSocket 連線和寫入只接受同一個網站的頁面。經由 HTTPS 使用時，同一個主機名稱的 `http://` 頁面也算別的網站，
  因為同一個網路上的人都能冒充它；瀏覽器也會被要求以後只用 HTTPS 開這個主機名稱（HSTS）。
  放在代理後面時需要 `X-Forwarded-Proto` 標頭，Cloudflare 會送；其他代理見
  [Behind another proxy](deployment.md#behind-another-proxy)。
- 預設只聽 loopback，也就是只有本機連得到；要聽其他位址必須加 `-allow-remote`。
  這時可以用 `-allow-ip` 設定 IP 白名單（例如 `-allow-ip 192.168.1.0/24,10.0.0.5`），
  其他位址連進來一律 403，連登入頁都看不到，名單內的位址仍然要登入。只檢查連線本身的位址，
  不看 `X-Forwarded-For` 這類標頭；放在同一台機器的代理（如 cloudflared）後面時，所有連線都來自代理，
  白名單分不出用戶端。這些設定可以寫進 `<config dir>/kameow-term/flags`，見
  [On a local network](deployment.md#on-a-local-network)。
- 建議開啟 Cloudflare Access JWT 驗證（`-access-team`、`-access-aud`）。
- 沒開 JWT 驗證時，`Host` 標頭只接受 `localhost`、IP 位址和 `-allowed-host` 列出的名稱，
  用來防範 DNS rebinding。經由 Tunnel 使用時要加上 `-allowed-host term.example.com`。
- 不能用 root 執行：每個終端機 session 都以 kameow-term 的執行身分運行，所以它以 root 啟動時會直接拒絕。

回報漏洞請見 [SECURITY.md](../.github/SECURITY.md)，不要開公開的 issue。

## 回報問題與貢獻

本專案不接受 pull request。所有修改都由維護者搭配 AI coding agent 完成，規則寫在
[AGENTS.md](../AGENTS.md)。請改為開 issue，詳見 [CONTRIBUTING.md](../.github/CONTRIBUTING.md)。

## 授權

MIT，見 [LICENSE](../LICENSE)。
