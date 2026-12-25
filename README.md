# IPinfo / iplark 双源对比 CLI

本仓库基于上游 [ipinfo/cli](https://github.com/ipinfo/cli)（`3.3.4`）改造，用于**同时并发查询 `iplark` 与 `IPinfo Lite` 两个 API**，将 8 个重叠字段并排对比、将 `iplark` 独有的 24 个字段单独展示，并完整保留了原版全部离线 IP / CIDR / MMDB 工具。

- 默认并发双源对比（`compare`），支持单源降级（任一接口异常时不阻断另一源输出）。
- 自动检测终端宽度：宽屏（≥ 110 列）左右双栏并排，窄屏或重定向时上下分块。
- 内置 ANSI 颜色码剥离与东亚宽字符（中文）宽度对齐，中英文混排时表格竖线严格对齐。
- 支持轻度归一化与差异高亮，区分硬差异（`≠`）与软差异（`~`）。
- 完整保留 `iplark` 全部 32 个字段，并支持 `pretty` / `json` / `yaml` / `csv` / `--raw` / `-f` 字段提取。
- 按 `iplark:<ip>` 与 `lite:<ip>` 独立使用 BoltDB 本地缓存（24 小时过期）。
- 本地跳过私网与保留地址（bogon），不消耗 API 请求。
- `myip` 通过 IPinfo Lite `/lite/me` 获取本机公网 IP，再补查 `iplark` 形成完整对比（节省一次请求）。
- `bulk` / 管道输入采用有限并发池并自动去重（默认 `--concurrency 5`）。

> 本仓库为公开 fork，**未硬编码任何私有 `iplark` 接口地址或密钥**；查询 `iplark` 前需自行通过环境变量 `IPLARK_API_URL` 或配置文件指定端点。

---

## 与上游 `ipinfo/cli` 的差异

- **新增 / 改造**：`<ip>`、`<domain>`、`myip`、`bulk`、stdin 管道默认查询、`cache`、`config`、`logout`。
- **完整保留（离线工具）**：`prips`、`grepip`、`grepdomain`、`matchip`、`cidr2range`、`cidr2ip`、`range2cidr`、`range2ip`、`splitcidr`、`randip`、`mmdb`、`calc`、`tool`、`completion`、`version`。
- **已移除（依赖 IPinfo 官方专有端点）**：`<ASN>`、`asn`、`summarize`/`sum`、`map`、`quota`、`download`、`init` 以及 `ipinfo/api/` 目录。

---

## 安装

### 方式一：Homebrew（推荐，macOS / Linux）

```bash
brew install xiaoxizi-lyx/tap/ipinfo-dual
```

或者先添加 Tap 再安装：

```bash
brew tap xiaoxizi-lyx/tap
brew install ipinfo-dual
```

> 通过 Homebrew 安装的命令名为 `ipinfo-dual`（避免与官方 `ipinfo-cli` 的 `ipinfo` 冲突）。

### 方式二：下载预编译二进制

前往 [Releases](https://github.com/xiaoxizi-lyx/cli/releases/tag/ipinfo-3.3.4-dual) 下载对应平台的归档文件或 `.deb` 包：

- **Linux (`.deb`)**：`amd64`、`386`、`arm`、`arm64`
  ```bash
  curl -LO https://github.com/xiaoxizi-lyx/cli/releases/download/ipinfo-3.3.4-dual/ipinfo_3.3.4-dual_linux_amd64.deb
  sudo dpkg -i ipinfo_3.3.4-dual_linux_amd64.deb
  ```
- **通用归档**：Windows 为 `.zip`，其余平台为 `.tar.gz`：
  ```bash
  # 将 PLAT 替换为下方支持的平台标识
  PLAT=linux_amd64
  curl -LO https://github.com/xiaoxizi-lyx/cli/releases/download/ipinfo-3.3.4-dual/ipinfo_3.3.4-dual_${PLAT}.tar.gz
  tar -xvf ipinfo_3.3.4-dual_${PLAT}.tar.gz
  sudo mv ipinfo_3.3.4-dual_${PLAT} /usr/local/bin/ipinfo
  ```

支持的 OS 与架构组合：

```text
darwin_amd64     darwin_arm64     dragonfly_amd64
freebsd_386      freebsd_amd64    freebsd_arm      freebsd_arm64
linux_386        linux_amd64      linux_arm        linux_arm64
netbsd_386       netbsd_amd64     netbsd_arm       netbsd_arm64
openbsd_386      openbsd_amd64    openbsd_arm      openbsd_arm64
solaris_amd64
windows_386      windows_amd64    windows_arm64
```

### 方式三：从源码编译

需要 Go 1.20 及以上版本（仓库自带 `vendor/`，支持离线编译）：

```bash
git clone https://github.com/xiaoxizi-lyx/cli.git
cd cli
go build -mod=vendor -o ipinfo ./ipinfo
```

也可以直接安装到 `$GOPATH/bin`：

```bash
go install -mod=vendor ./ipinfo
```

---

## 配置与认证

两个数据源均采用 `Authorization: Bearer <token>` 认证。

### 环境变量

| 变量名 | 说明 |
| --- | --- |
| `IPLARK_API_URL` | `iplark` 接口根地址（查询时自动拼接 `?ip=<ip>`）；未在配置中设置 `iplark_base_url` 时**必填** |
| `IPLARK_KEY` | `iplark` API Bearer Token |
| `IPINFO_KEY` | IPinfo Lite API Bearer Token（优先于 `IPINFO_TOKEN`） |
| `IPINFO_TOKEN` | IPinfo Lite API Bearer Token（回退兼容） |
| `IPINFO_LITE_URL` | 可选，覆盖 IPinfo Lite 接口根地址（默认 `https://api.ipinfo.io`） |
| `NO_COLOR` | 非空时禁用终端彩色输出 |

**Token 读取优先级**：
- `iplark`：`--iplark-token` → `IPLARK_KEY` → `config.json` 中的 `iplark_token`
- `IPinfo Lite`：`--ipinfo-token` → `IPINFO_KEY` → `IPINFO_TOKEN` → `config.json` 中的 `token` → 系统钥匙串
- `-t` / `--token` 为快捷参数：在 `--only lite` 时作为 IPinfo Token，其余模式作为 `iplark` Token

示例：

```bash
export IPLARK_API_URL="https://your-iplark-endpoint.example.com"
export IPLARK_KEY="your_iplark_token"
export IPINFO_KEY="your_ipinfo_lite_token"
```

### 配置文件（`ipinfo config`）

配置文件位于系统用户配置目录下的 `ipinfo/config.json`（权限 `0600`），可用 `ipinfo config` 修改：

```bash
ipinfo config iplark_base_url=https://your-iplark-endpoint.example.com
ipinfo config iplark_token=<tok> token=<ipinfo_tok>
ipinfo config default_mode=compare lang=both layout=auto concurrency=5 cache=enable
```

支持的配置键：

| 配置键 | 可选值 / 说明 |
| --- | --- |
| `cache` | `enable` / `disable`，是否启用本地 BoltDB 缓存 |
| `default_mode` | `compare`（默认）/ `iplark` / `lite` |
| `lang` | `both`（默认）/ `zh` / `en`，控制 `iplark_only` 地名显示语言 |
| `layout` | `auto`（默认）/ `side` / `stack` |
| `concurrency` | 正整数，批量查询最大并发数（默认 `5`） |
| `iplark_base_url` | `iplark` 接口根地址（优先级低于 `IPLARK_API_URL`） |
| `ipinfo_lite_base_url` | 覆盖 IPinfo Lite 根地址（优先级低于 `IPINFO_LITE_URL`） |
| `iplark_token` | 将 `iplark` Token 写入 `config.json` |
| `token` | 保存 IPinfo Lite Token（优先存入系统钥匙串，不可用时回退至 `config.json`） |

清除已保存的 Token 或本地缓存：

```bash
ipinfo logout
ipinfo cache clear
```

---

## API 契约说明

### `iplark` 接口

- **请求**：`GET <IPLARK_API_URL>?ip=<ip>`
- **请求头**：`Authorization: Bearer <IPLARK_KEY>`、`Accept: application/json`
- **期望 JSON 结构**（共 32 个字段）：

```json
{
  "ip": "8.8.8.8",
  "geo": {
    "rir": "ARIN",
    "continent": "北美洲",
    "continent_en": "North America",
    "continent_code": "NA",
    "country": "美国",
    "country_en": "United States",
    "country_code": "US",
    "region": "加利福尼亚州",
    "region_en": "California",
    "city": "芒廷维尤",
    "city_en": "Mountain View",
    "district": "",
    "district_en": "",
    "longitude": "-122.118",
    "latitude": "38.009",
    "timezone": "America/Los_Angeles",
    "carrier": "",
    "org": "Google LLC",
    "org_en": "Google LLC",
    "isp": "Google LLC",
    "asn": "AS15169",
    "domain": "google.com",
    "is_anycast": true
  },
  "privacy": {
    "type": "hosting",
    "is_datacenter": true,
    "is_anonymous": false,
    "is_relay": false,
    "is_tor": false,
    "is_known_bot": false
  },
  "threat_intelligence": {
    "is_threat": false
  },
  "proxy_intelligence": {
    "is_proxy": false
  }
}
```

### `IPinfo Lite` 接口

- **单 IP 查询**：`GET <IPINFO_LITE_URL>/lite/<ip>`
- **本机 IP 查询（`myip`）**：`GET <IPINFO_LITE_URL>/lite/me`
- **请求头**：`Authorization: Bearer <IPINFO_KEY>`
- **JSON 结构**（共 8 个字段）：`ip`、`asn`、`as_name`、`as_domain`、`country_code`、`country`、`continent_code`、`continent`。

---

## 快速上手

### 查看帮助

```bash
ipinfo
ipinfo 8.8.8.8 --help
```

### 单 IP / 域名双源对比

```bash
ipinfo 1.1.1.1
ipinfo example.com
```

宽屏下双栏对比输出示例（`1.1.1.1`）：

```text
IP: 1.1.1.1  |  iplark: 251ms  |  lite: 140ms  |  Match: 3/8
──────────────────────────────────────────────────────────────┬─────────────────────────────────────────────────────
Shared (iplark vs lite)                                       │ iplark Only
──────────────────────────────────────────────────────────────┼─────────────────────────────────────────────────────
  field          iplark                 lite                  │ [Geo]
= ip             1.1.1.1                1.1.1.1               │ ZH Geo    北美洲 / 美国
≠ country_code   US                     AU                    │ ZH Loc    -
~ country        United States          Australia             │ EN Loc    -
≠ continent_code NA                     OC                    │ Coord     37.750, -97.820
~ continent      North America          Oceania               │ Timezone  America/Chicago
= asn            AS13335                AS13335               │ RIR       APNIC  |  Anycast: true
~ as_name        APNIC Research and D…  Cloudflare, Inc.      │ [Network]
= as_domain      cloudflare.com         cloudflare.com        │ ISP       Cloudflare, Inc.
                                                              │ Org       APNIC Research and Development
                                                              │ Carrier   -
                                                              │ [Privacy & Risk]
                                                              │ Type      hosting
                                                              │ datacenter  true     proxy       false
                                                              │ anonymous   false    relay       false
                                                              │ tor         false    known_bot   false
                                                              │ threat      false
```

状态符号含义：

| 符号 | 含义 |
| --- | --- |
| `=` | 两源精确一致（淡绿） |
| `≈` | 归一化后一致，例如忽略大小写、尾点或 `Netherlands` ↔ `The Netherlands`（绿） |
| `~` | 软差异：`country`、`continent`、`as_name`、`as_domain` 不一致（黄） |
| `≠` | 硬差异：`ip`、`country_code`、`continent_code`、`asn` 不一致（红） |
| `•` | 单源模式或仅一侧有数据 |

### 常用参数组合

```bash
# 强制左右双栏 / 上下分块
ipinfo 8.8.8.8 --layout side
ipinfo 8.8.8.8 --layout stack

# 只看存在差异的共享字段（右侧独有与风险字段仍保留）
ipinfo 1.1.1.1 --diff-only

# 控制右侧地名语言：both / zh / en
ipinfo 8.8.8.8 --lang zh

# 仅查询单个数据源
ipinfo 1.1.1.1 --only iplark
ipinfo 1.1.1.1 --only lite

# 查询本机公网 IP（先调用 /lite/me，再补查 iplark）
ipinfo myip

# 输出结构化 JSON / YAML / CSV 或原始两源 JSON
ipinfo 8.8.8.8 -j
ipinfo 8.8.8.8 -y
ipinfo 8.8.8.8 -c
ipinfo 8.8.8.8 --raw

# 只提取指定字段（逗号分隔）
ipinfo 8.8.8.8 -f summary.match,shared.country_code.match,iplark_only.geo.city,iplark_only.threat_intelligence.is_threat
```

### 批量查询（`bulk` 与管道）

支持 IP、IP 段、CIDR、文件路径和 stdin 管道；重复 IP 会自动去重：

```bash
# 并发查询并以 CSV 输出（包含 match 与 diff_fields 列）
ipinfo bulk -c --concurrency 5 8.8.8.8 1.1.1.1

# 传入 CIDR 并以 pretty 模式逐个展示
ipinfo bulk -p 8.8.8.0/30

# 从管道输入提取对比与风险字段
printf "8.8.8.8\n1.1.1.1\n" | ipinfo bulk -f summary.match,summary.diff_fields,iplark_only.geo.city

# 直接通过管道触发默认 bulk 模式（输出 JSON）
cat ips.txt | ipinfo
```

### 离线工具示例

```bash
ipinfo prips 192.0.2.0/30
ipinfo cidr2range 8.8.8.0/24
ipinfo grepip access.log
ipinfo mmdb read GeoLite2-Country.mmdb 8.8.8.8
```

> 提示：上游 `lib/iputil/utils_input.go` 在非交互且 stdin 为未关闭管道时会等待 EOF；`bulk` 已做修复（未传 `-` 且带参数时不读取 stdin），其余离线命令在普通交互终端下不受影响，在特殊管道脚本中可加 `< /dev/null`。

---

## 命令行选项一览

- **查询**：`--only <compare|iplark|lite>`、`--iplark-token <tok>`、`--ipinfo-token <tok>`、`-t/--token <tok>`、`--concurrency <n>`、`--nocache`、`-h/--help`
- **显示**：`--layout <auto|side|stack>`、`--lang <both|zh|en>`、`--diff-only`、`-f/--field <fields>`、`--nocolor`
- **格式**：`-p/--pretty`、`-j/--json`、`-c/--csv`、`-y/--yaml`、`--raw`

---

## 字段说明

### 1. 摘要字段（`summary.*`）

`ip`、`bogon`、`summary.mode`、`summary.matched`、`summary.compared`、`summary.match`、`summary.all_match`、`summary.diff_fields`、`summary.latency_ms.iplark`、`summary.latency_ms.lite`、`summary.errors.iplark`、`summary.errors.lite`

### 2. 重叠对比字段（`shared.*`，共 8 组）

每组均支持 `.iplark`、`.lite`、`.match` 子字段：

| 字段 | `iplark` 来源 | `IPinfo Lite` 来源 | 差异级别 |
| --- | --- | --- | --- |
| `shared.ip` | `ip` | `ip` | 硬差异 |
| `shared.country_code` | `geo.country_code` | `country_code` | 硬差异 |
| `shared.country` | `geo.country_en` | `country` | 软差异 |
| `shared.continent_code` | `geo.continent_code` | `continent_code` | 硬差异 |
| `shared.continent` | `geo.continent_en` | `continent` | 软差异 |
| `shared.asn` | `geo.asn` | `asn` | 硬差异 |
| `shared.as_name` | `geo.org_en` | `as_name` | 软差异 |
| `shared.as_domain` | `geo.domain` | `as_domain` | 软差异 |

### 3. `iplark` 独有字段（`iplark_only.*`，共 24 个）

- **地理位置（`iplark_only.geo.*`）**：`rir`、`continent`、`country`、`region`、`region_en`、`city`、`city_en`、`district`、`district_en`、`latitude`、`longitude`、`timezone`、`is_anycast`
- **网络信息（`iplark_only.network.*`）**：`isp`、`org`、`carrier`
- **隐私属性（`iplark_only.privacy.*`）**：`type`、`is_datacenter`、`is_anonymous`、`is_relay`、`is_tor`、`is_known_bot`
- **威胁情报**：`iplark_only.threat_intelligence.is_threat`
- **代理情报**：`iplark_only.proxy_intelligence.is_proxy`

---

## 自动补全

支持 `bash`、`zsh`、`fish`：

```bash
ipinfo completion install
# 或单独导出补全脚本：
ipinfo completion bash
ipinfo completion zsh
ipinfo completion fish
```

---

## 彩色输出

- 使用 `--nocolor` 参数或环境变量 `NO_COLOR=1` 禁用彩色输出。
- 在 Windows 命令提示符中如需启用 ANSI 颜色支持，可运行：
  ```cmd
  REG ADD HKCU\CONSOLE /f /v VirtualTerminalLevel /t REG_DWORD /d 1
  ```
  如需关闭：
  ```cmd
  REG DELETE HKCU\CONSOLE /f /v VirtualTerminalLevel
  ```

---

## GitHub Actions 编译与发布

[`.github/workflows/cd_github.yaml`](.github/workflows/cd_github.yaml) 已适配 fork 环境：

- 使用内置 `GITHUB_TOKEN`，无需原仓库的私有 GitHub App 密钥。
- 支持推送 `ipinfo-*` tag 或通过 `workflow_dispatch` 手动触发（可选填 `cli_name`、`version`、`create_release`）。
- 兼容带 `-` 的版本号（如 `3.3.4-dual`），发布前会自动执行 `go test -mod=vendor ./ipinfo/... ./lib/...` 并交叉编译全部 23 个平台归档与 4 个 Linux `.deb` 包。

---

## 许可与致谢

- 本项目基于 [ipinfo/cli](https://github.com/ipinfo/cli)（Apache-2.0 License）修改，保留原仓库许可协议与离线工具实现。
- 感谢 [iplark.com](https://iplark.com) 提供的 API。
