# iOS Location

<p align="center">
  <img src="resources/icon.png" width="96" height="96" alt="iOS Location" />
</p>

在 Mac 上为开发中的 iPhone 应用模拟 GPS 位置。通过 USB 或 Wi-Fi 连接设备，在地图上选点、查地址、收藏常用位置，测试完成后恢复真实定位。界面使用 [MyGo](https://github.com/egoist/mygo) 原生 GPU 渲染，支持简体中文和英文、浅色和深色外观。

[快速开始](#快速开始) · [地图与图源](#地图与图源) · [用邮编选点](#用邮编选点) · [账单地址](#查地址与填写-apple-账单) · [代理设置](#地点搜索与代理) · [开发指南](CONTRIBUTING.md)

![中文深色主窗口，左侧为设备、搜索和定位控件，右侧为洛杉矶街道地图](docs/screenshots/main-dark-zh.png)

<details>
<summary>查看英文图源菜单和东京卫星图</summary>

![英文浅色外观下的图源选择菜单](docs/screenshots/main-light-en.png)

![收起面板后查看东京塔附近的卫星图](docs/screenshots/satellite-tokyo.png)

</details>

## 快速开始

支持 macOS 13 及以上版本，Apple Silicon 和 Intel 共用一个安装包。

### 下载安装包

从 [Releases](https://github.com/yeshan333/ios-location-mygo/releases) 下载同一版本的 `.dmg` 和 `.dmg.sha256`。测试构建也可登录 GitHub，在 [Actions](https://github.com/yeshan333/ios-location-mygo/actions) 选择一次成功的 macOS 构建，下载并解压 **Artifacts** 中的 `ios-location-版本-macos-universal`。

在两个文件所在的目录执行校验（以 0.4.0 为例），确认显示 `OK` 后打开 DMG，把 iOS Location 拖入「应用程序」。

```bash
shasum -a 256 -c ios-location-0.4.0.dmg.sha256
```

**当前预览版使用临时签名，未经 Apple 公证。** macOS 可能阻止首次打开，请先核实来源并阅读 [Apple 安全提示](https://support.apple.com/zh-cn/102445)。安装包已包含应用本身，无需安装 Go。连接 iPhone 所需的工具见下文。

### 从源码运行

使用 Go 1.27.3 或更高版本。仓库内的 `go.mod` 同时固定了 MyGo 运行库和命令行工具。

```bash
git clone https://github.com/yeshan333/ios-location-mygo.git
cd ios-location-mygo
make run
```

### 连接 iPhone

可以先浏览地图和搜索地址。需要在 iPhone 上模拟位置时，请开启设备的开发者模式，并按连接方式准备工具。

| 连接方式 | 准备工作 |
| --- | --- |
| USB | 安装提供 `xcrun devicectl` 的 Xcode，连接 iPhone 并信任这台 Mac。 |
| Wi-Fi | 用 `uv tool install pymobiledevice3` 安装 [pymobiledevice3](https://github.com/doronz88/pymobiledevice3)。让设备和 Mac 连接同一 Wi-Fi，在面板打开配对向导，按提示完成配对。 |

设备列表合并 `devicectl`、`usbmux` 和 `remote browse` 的发现结果。无线模式支持 iOS 17+ 的用户空间隧道，以及 iOS 27+ 的 RemotePairing 配对流程。

选中设备后，拖动地图或点击选点，按「锁定定位」应用坐标。滚轮和触控板捏合会围绕指针所在位置缩放。用「恢复真实」结束模拟。选点和收藏均使用 WGS-84，地图显示按图源和地区处理 GCJ-02 偏移。

| 快捷键 | 操作 |
| --- | --- |
| `⌘K` | 展开面板并聚焦搜索框 |
| `⌘,` | 打开代理和 MapTiler 设置 |
| `⌘\` | 收起或展开控制面板 |

收藏保存在 `~/Library/Application Support/iOS Location/favorites.json`。点收藏名称只移动地图，使用旁边的定位按钮可直接应用到设备。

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
| `公寓名 + 英国邮编` | 一起输入楼名和完整邮编，保留邮编相符的地点。点击楼名定位到建筑，单搜邮编只定位到邮区。 |
| `Clifford Street, Philadelphia, PA 19121` | 保留街道、城市和邮编，按完整地址查询。 |

邮编查询沿用地点搜索的代理与备用服务设置。应用会核对邮编、结果类型和指定的国家代码，过滤不相符的地址和商户。

## 查地址与填写 Apple 账单

- **从地图查地址**　搜索邮编或地点后，放大地图，点选具体建筑，再点经纬度下方的「查地址」。如果 iPhone 已锁定在另一个位置，也可直接点「查锁定地址」。这两项操作不会改变定位。
- **填写地址第 2 行**　地图明确提供楼名时，应用会自动填入这一行。可按需修改或清空。具体房号和楼层请按实际地址填写，应用不会根据坐标推测。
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

输入经纬度可在本地跳转。地名搜索在按回车后提交给 [Nominatim](https://operations.osmfoundation.org/policies/nominatim/)。超时、出错或没有匹配结果时，依次尝试已配置的 MapTiler 和 [Photon](https://github.com/komoot/photon)，总时限 12 秒。未匹配到指定的英国邮编或附近的同名公寓也会触发备用搜索。可以在「代理设置」中关闭「启用备用搜索服务」，避免将查询转交给其他服务。请勿在公共服务中输入敏感地址。

搜索英文公寓名时，`Apartment` 和 `Apartments` 都能匹配。地图放大到城市范围后，应用在本机优先排列地图中心附近的同名公寓，不向搜索服务发送地图中心坐标。结果下方标注来源。如果只找到部分匹配的地点，请核对楼名、街道和邮编后再选点。

Nominatim 搜索、查地址和连接测试共用每秒一次的上限。Photon 公共实例仅适合偶尔查询。[OpenStreetMap 公共瓦片](https://operations.osmfoundation.org/policies/tiles/) 仅按可见区域加载，不用于批量下载。高频使用请自建服务，可用以下启动环境变量指定兼容服务的根地址。

| 变量 | 请求路径与行为 |
| --- | --- |
| `IOS_LOCATION_NOMINATIM_URL` | 请求 `/search`、`/reverse` 和 `/status`。自定义主服务默认关闭所有公共备用搜索，即便已配置 MapTiler。 |
| `IOS_LOCATION_PHOTON_URL` | 普通搜索请求 `/api/`，邮编查询请求 [`/structured`](https://github.com/komoot/photon/blob/master/docs/api-v1.md)，查地址请求 `/reverse`。与自定义主服务同时指定时，仅使用该 Photon 作为备选。 |
| `IOS_LOCATION_OSM_URL` | 请求 `/{z}/{x}/{y}.png`，与公共图源分开缓存。 |

区域判断使用 [Natural Earth v5.1.2](https://github.com/nvkelso/natural-earth-vector/blob/v5.1.2/geojson/ne_50m_admin_0_countries.geojson) 的 [公有领域](https://www.naturalearthdata.com/about/terms-of-use/) 1:50m 边界数据，提取 CHN 和 USA 外环并保留四位小数，仅用作图源及投影选择的近似范围。MapTiler 图层使用[官方标志](https://api.maptiler.com/resources/logo.svg)及[署名](https://www.maptiler.com/copyright/)。

## 开发、测试与打包

项目使用 [MyGo v1.0.0-beta.17](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.17)。这是 1.0 的测试版。单个应用入口保留在根目录，`go run .` 仍可直接运行。

```bash
make generate      # 修改 internal/locales/*.json 后重新生成访问器
make check         # 格式、依赖、Go 与 MyGo 静态检查、全量测试
make race          # 启用 Go 竞态检测，需本机 C 工具链
make verify-build  # 构建通用应用，验证架构、签名和磁盘映像
```

本地的 `.app`、`.dmg` 和 `.dmg.sha256` 输出到 `build/release/darwin-universal/`。本地构建不会安装、发布或公证应用。目录职责、测试策略和发布步骤见 [CONTRIBUTING.md](CONTRIBUTING.md)。

历史版本保留在标签 `v0.1.0-mygo`（WebView）和 `v0.2.0-rust-gpui`（Rust GPUI 实验版）。
