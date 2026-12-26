# iOS Location (MyGo Native GPU UI)

<p align="center">
  <img src="resources/icon.png" width="108" height="108" alt="iOS Location Logo" />
</p>

<p align="center">
  基于纯 Go（<code>CGO_ENABLED=0</code>）+ <a href="https://github.com/egoist/mygo">MyGo 原生 GPU UI</a>（<code>mygo/ui</code> + <code>plugins/glass</code> Liquid Glass，<b>零 WebView / 零 HTML / 零 JS</b>）实现的 macOS iOS GPS 模拟定位桌面应用。<br/>
  支持 <b>iOS 17+ / 27+ 纯 Wi-Fi 无线定位模拟</b>（独立 RemotePairing 隧道、免 <code>sudo</code>）与 USB 有线 <code>xcrun devicectl</code> 模式。
</p>

## 应用截图

### 深色外观 · Liquid Glass · 简体中文 · 谷歌地图
![Dark Mode Liquid Glass Chinese Google Maps](docs/screenshots/main-dark-zh.png)

### 浅色外观 · Liquid Glass · English · Google Maps
![Light Mode Liquid Glass English Google Maps](docs/screenshots/main-light-en.png)

### 谷歌卫星图层 · 东京塔
![Google Satellite Tokyo Tower](docs/screenshots/satellite-tokyo.png)

## 核心特性

- **100% 纯 Go 原生 GPU 渲染（零 WebView）**：
  - 使用 `github.com/egoist/mygo/ui` 直接通过 macOS Metal GPU 绘制全部界面，配合 `plugins/glass` 原生 Liquid Glass 折射磨砂着色器，无 WebView 启动开销与内存负担。
  - Go 瓦片地图引擎使用 6 个下载协程，优先加载当前视野，支持拖拽平移、点击选点、滚轮定焦缩放以及 MacBook 触控板双指捏合缩放（`ui.InputZoom`）。
- **三通道设备发现与内置无线配对**：
  - 独立 **iOS 17+ / 27+ RemotePairing 隧道**（`pymobiledevice3 remote browse` / `--remotepairing`），彻底摆脱 macOS `usbmuxd` 空闲掉线。
  - 内置 **Wi-Fi 无线配对向导**（`pymobiledevice3 remote pair-host`），支持 6 位 PIN 码局域网直连配对。
  - 自动兼容 `usbmux` 与 Xcode `xcrun devicectl` 有线模式，单隧道防冲突冷却重试与真实 GPS 一键恢复。
- **多图源与 WGS-84 ↔ GCJ-02 自动纠偏**：
  - 支持高德、Google、Esri、OpenStreetMap、USGS 和可选的 MapTiler。自动模式按位置选择图源，加载失败会切换到备用图源。
  - 选点和收藏始终使用 WGS-84。图层切换时，按当前图源和所在区域处理 GCJ-02 坐标偏移。
- **全栈中英双语 i18n（`zh-Hans` / `en`）**：
  - 基于 MyGo 原生 `locales/*.json` + `mygo generate` 类型安全词条，标题栏一键切换 `EN` / `中`，实时同步全部原生 UI、macOS 顶部菜单栏、Go 后端日志/状态、Google 地图瓦片语言及 Nominatim 地点搜索语言，并自动持久化语言偏好。
- **离线收藏与快捷键**：
  - 收藏夹保存在 `~/Library/Application Support/iOS Location/favorites.json`，支持 `⌘K` 聚焦搜索、`⌘\` 收起/展开控制面板查看全屏地图。

## 地图与图源

在右上角切换「街道」或「卫星」，点旁边的图源名称可以手动指定首选服务。默认的「自动」模式无需密钥。

| 模式 | 图源尝试顺序 |
| --- | --- |
| 街道 | 高德（中国大陆）→ Google → MapTiler（已配置时）→ Esri → OpenStreetMap |
| 卫星 | 高德卫星（中国大陆）→ Google 卫星 → [USGS 航拍](https://basemap.nationalmap.gov/arcgis/rest/services/USGSImageryOnly/MapServer)（美国）→ MapTiler 卫星（已配置时）→ 街道图源 |

每次先加载中心瓦片。中心加载失败、收到已知的空白占位图，或大面积瓦片缺失时，整幅地图切换到下一图源。右上角会提示实际使用的图源，可以点「重试」恢复首选服务。切换不会修改所选经纬度或向 iPhone 写入位置。

按 `⌘,`，在「MapTiler」页签粘贴[自己的 API 密钥](https://cloud.maptiler.com/account/keys/)，即可启用街道图、卫星图和备用搜索。密钥保存在 macOS 钥匙串，可在同一页面替换或移除。请求计入你的 [MapTiler 账户用量](https://www.maptiler.com/cloud/pricing/)。MapTiler 瓦片仅缓存在内存中。其他图源的有效瓦片默认在 `~/Library/Caches/iOS Location/tiles/` 复用 7 天，服务端指定 `no-store` 时不写盘。

## 用邮编选点

按 `⌘K`，输入邮编后按回车。选中结果会把地图移到邮区内的参考点，缩放到区域视图。邮编通常覆盖多处地址，请先核对国家和城市，再按需拖动地图、点击「锁定定位」。只搜索或选点不会改变 iPhone 的定位。

| 输入示例 | 搜索行为 |
| --- | --- |
| `19121`、`100000` | 列出不同国家的同号邮编。五位数优先展示美国结果，六位数优先展示中国结果。 |
| `US 19121`、`CN 100000` | 用两位国家代码限定范围，例如美国费城、中国北京。 |
| `02108`、`02108-1234` | 保留前导零。单独输入美国 ZIP+4 时，只用前五位查邮区。 |
| `SW1A 1AA`、`K1A 0B1`、`100-0001` | 识别英国、加拿大及日本的常见邮编格式，结果取决于服务覆盖。 |
| `Clifford Street, Philadelphia, PA 19121` | 保留街道、城市和邮编，按完整地址查询。 |

邮编查询沿用地点搜索的代理与备用服务设置。应用会核对邮编、结果类型和指定的国家代码，过滤不相符的地址和商户。

## 查地址与填写 Apple 账单

- **从地图查地址**　搜索邮编或地点后，放大地图，点选具体建筑，再点经纬度下方的「查地址」。如果 iPhone 已锁定在另一个位置，也可直接点「查锁定地址」。这两项操作不会改变定位。
- **从本地填表**　点「我的账单地址」，可以直接填写或读取自己保存的地址。此表单不会向地图服务发送内容，也不会登录或修改 Apple 账户。请按 [Apple 的说明](https://support.apple.com/zh-cn/118429) 核对金融机构留存的账单邮寄地址。
- **复制到表单**　街道地址、地址第 2 行、城市、州或省、邮编、国家或地区可逐项编辑和复制。美国地址可点州名旁的[两字母缩写](https://pe.usps.com/text/pub28/28apb.htm)单独复制。点「复制整段地址」会自动分行并跳过空项。
- **留待下次使用**　默认不保存。点「存入钥匙串」并确认后，应用只将这六个字段保存为一条 macOS 钥匙串记录。在「我的账单地址」中可替换或移除，操作均需确认。关闭表单会丢弃未保存的改动，不会清空系统剪贴板。

只有主动查地址时，应用才将选点的 WGS-84 坐标发送给地址查询服务，沿用下方的代理和备用服务设置。请勿向公共服务提交敏感位置。[反查结果](https://nominatim.org/release-docs/latest/api/Reverse/)可能对应附近另一栋楼，窗口会显示数据来源和近似距离。地图缺少门牌号时会提示补充。最近一次成功的原始结果在内存中复用 5 分钟，手工改动不会进入缓存。

## 地点搜索与代理

点击控制面板顶部的齿轮，或按 `⌘,` 打开「代理设置」。这里的设置只影响地点搜索、查地址和地图加载。iPhone 发现、配对和定位连接保持原有方式。

| 模式 | 连接方式 |
| --- | --- |
| 自动（默认） | 从 Finder 启动时跟随 macOS 系统代理和例外规则。若启动进程设置了代理环境变量，MyGo 优先使用环境配置。面板会显示搜索服务的连接地址或「直连」。 |
| 手动代理 | 填入 `127.0.0.1:7890`、`http://127.0.0.1:7890` 或 `socks5://127.0.0.1:7890` 等地址。请按实际端口填写。支持 HTTP、HTTPS 和 SOCKS5，不接受内嵌账号密码。代理失败时不会回退到直连。 |
| 直连 | 跳过应用内的系统代理和环境代理设置。 |

「测试连接」使用当前填写的配置检查 Nominatim 的 `/status`，不会查询其他服务、发送搜索词或改动已保存的设置。点「保存」后，新请求立即生效。配置写入 `~/Library/Application Support/iOS Location/proxy.json`。搜索超时时可以直接点「代理设置」调整并「保存并重试」。

输入经纬度可在本地跳转。地名搜索在按回车后提交给 [Nominatim](https://operations.osmfoundation.org/policies/nominatim/)。超时、出错或无结果时，依次尝试已配置的 MapTiler 和 [Photon](https://github.com/komoot/photon)，总时限 12 秒。结果下方标注来源，请核对街名后再选点。可以在「代理设置」中关闭「启用备用搜索服务」，避免将查询转交给其他服务。请勿在公共服务中输入敏感地址。

Nominatim 搜索、查地址和连接测试共用每秒一次的上限。Photon 公共实例仅适合偶尔查询。[OpenStreetMap 公共瓦片](https://operations.osmfoundation.org/policies/tiles/) 仅按可见区域加载，不用于批量下载。高频使用请自建服务，可用以下启动环境变量指定兼容服务的根地址。

| 变量 | 请求路径与行为 |
| --- | --- |
| `IOS_LOCATION_NOMINATIM_URL` | 请求 `/search`、`/reverse` 和 `/status`。自定义主服务默认关闭所有公共备用搜索，即便已配置 MapTiler。 |
| `IOS_LOCATION_PHOTON_URL` | 普通搜索请求 `/api/`，邮编查询请求 [`/structured`](https://github.com/komoot/photon/blob/master/docs/api-v1.md)，查地址请求 `/reverse`。与自定义主服务同时指定时，仅使用该 Photon 作为备选。 |
| `IOS_LOCATION_OSM_URL` | 请求 `/{z}/{x}/{y}.png`，与公共图源分开缓存。 |

区域判断使用 [Natural Earth v5.1.2](https://github.com/nvkelso/natural-earth-vector/blob/v5.1.2/geojson/ne_50m_admin_0_countries.geojson) 的 [公有领域](https://www.naturalearthdata.com/about/terms-of-use/) 1:50m 边界数据，提取 CHN 和 USA 外环并保留四位小数，仅用作图源及投影选择的近似范围。MapTiler 图层使用[官方标志](https://api.maptiler.com/resources/logo.svg)及[署名](https://www.maptiler.com/copyright/)。

## 前置依赖

- macOS 13.0+（Apple Silicon / Intel）
- Go 1.27.3+（`GOTOOLCHAIN=auto` 会自动拉取，纯 Go `CGO_ENABLED=0`）
- [`pymobiledevice3`](https://github.com/doronz88/pymobiledevice3)：`uv tool install pymobiledevice3`
- iPhone 已开启「开发者模式」（无线模式需与 Mac 处于同一 Wi-Fi，可在应用内点击 Wi-Fi 配对图标完成无线配对）

## 开发、测试与打包

```bash
# 运行单元测试
CGO_ENABLED=0 go test -count=1 ./...

# 更新多语言类型安全访问器（修改 locales/*.json 后）
go run github.com/egoist/mygo/cmd/mygo@v0.10.0 generate .

# 本地直接运行
go run .

# 打包 macOS 原生 .app 与 .dmg 安装包（自动生成 AppIcon.icns 与 .lproj 本地化包）
go run github.com/egoist/mygo/cmd/mygo@v0.10.0 build .
```

> 历史版本留档：WebView 版位于 Tag `v0.1.0-mygo`，Rust Zed GPUI 实验版位于 Tag `v0.2.0-rust-gpui`。
