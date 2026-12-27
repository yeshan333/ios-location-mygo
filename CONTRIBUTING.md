# 参与开发

在 macOS 上使用 `go.mod` 指定的 Go 工具链。首次检出后执行 `make check`，然后运行 `make run`。自动化测试使用临时数据目录、回环 HTTP 服务和测试钥匙串，可以在没有 iPhone、地图密钥或 Xcode 完整安装的环境下运行。第一次构建需要下载 Go 模块。

## 代码放在哪里

项目只有一个可执行程序。`main.go` 从打包工具使用的 `mygo.json` 读取名称和版本，然后进入 `desktop.Run`。业务代码和测试放在所属的 `internal` 包里，保持从根目录执行 `go run .` 的开发方式。

| 位置 | 职责 |
| --- | --- |
| [desktop](internal/desktop) | 应用生命周期、窗口、快捷键和各功能视图。界面专用图标在 `assets/`。 |
| [device](internal/device) | 合并设备发现结果，管理配对、定位、隧道与子进程退出。 |
| [geo](internal/geo) | 校验和解析经纬度，处理区域边界、WGS-84、GCJ-02 和世界像素坐标。 |
| [maps](internal/maps) | 代理与限流、地点和邮编搜索、地址反查、图源选择、视口和瓦片缓存。 |
| [address](internal/address) | 账单表单字段、复制格式及钥匙串记录的序列化。 |
| [favorites](internal/favorites) | 读写 `favorites.json`，保留收藏顺序和既有记录。 |
| [keychain](internal/keychain) | macOS 钥匙串账户名和 MyGo 凭据存储适配。 |
| [atomicfile](internal/atomicfile) | 在目标文件所在目录写入临时文件，成功关闭后再替换。 |
| [locales](internal/locales) | 中英文词条、语言选择和 MyGo 生成的 Go 访问器。 |
| [testutil](internal/testutil) | 仅供测试使用的 HTTP 响应、离线传输和瓦片样本。 |
| [resources](resources) | MyGo 打包用的应用图标。界面截图在 [docs/screenshots](docs/screenshots)。 |

## 常见改动

- **界面**　从 [window.go](internal/desktop/window.go) 的 `view` 找到对应视图。用 `ui.Signal` 绑定可变状态，输入框要在编辑过程中保持挂载。后台任务启动前取得当前窗口的更新函数，回到 UI 线程再写状态。可以参考 [搜索请求](internal/desktop/search.go) 对取消和迟到结果的处理。
- **地图服务**　从 [network.go](internal/maps/network.go) 和 [search.go](internal/maps/search.go) 开始。新增服务要遵守代理、备用搜索开关、自定义服务隔离和超时预算。图源切换只改变显示投影，锁定位置和收藏始终保留 WGS-84。
- **设备与数据**　设备子进程和地图 HTTP 客户端相互独立。改动数据结构时，用旧格式样本验证读取和回写。账单地址只在确认后写入六个字段。请勿提交真实设备标识、配对码、密钥、个人地址、运行日志或缓存文件。
- **翻译**　同时更新 `internal/locales/en.json` 和 `zh-Hans.json`，执行 `make generate`，一并提交 `catalog_gen.go`。界面测试可用 `MYGO_LOCALE=zh-Hans make test` 验证中文路径。

## 验证改动

```bash
make fmt
make check
make race
make verify-build
```

`make check` 检查格式、`go mod tidy -diff` 和模块校验，运行 `go tool mygo vet .` 及 `CGO_ENABLED=0` 的全量测试。竞态检测单独启用 cgo。也可以用 `go test -count=1 -run TestProxyDialogSaveAndRetry ./internal/desktop` 只跑一次代理超时后的保存重试。

修改交互时，用 MyGo 测试器触发点击、输入或手势，检查屏幕内容和实际副作用。HTTP 测试请使用 `httptest` 或 `internal/testutil`，避免依赖公共地图服务。涉及真实配对、USB 或定位的改动，请在提交说明中区分模拟测试和真机验证。

## 构建与分发 DMG

[macOS CI](.github/workflows/ci.yml) 在拉取请求、推送到 `main` 或 `release/**`、手动运行及推送 `v*` 标签时检查翻译、依赖、测试和竞态，再构建通用应用。成功后在 Actions 保存 DMG 和同名校验文件 14 天。构建摘要提供下载入口和 SHA-256。

`make verify-build` 检查 arm64、x86_64、应用签名、版本、第三方声明和磁盘映像，并在 DMG 同目录生成 `.sha256`。[许可脚本](scripts/third-party-notices.sh) 从两种架构的 Go 应用依赖生成 `Contents/Resources/THIRD_PARTY_NOTICES.txt`。新增依赖使用其他许可文件名或包含独立许可的子目录时，请同步检查脚本。

发布预览版前，先更新 `mygo.json` 的 `version`，确认目标提交已通过检查，再从该提交推送同名版本标签（以 0.4.0 为例）。

```bash
git tag v0.4.0
git push origin v0.4.0
```

只有推送匹配版本的标签才会触发发布。发布任务按本次运行的产物 ID 下载已验证的安装包，复核校验和及标签指向后创建 GitHub 预览版。请勿移动已发布的标签。修订包应递增版本号。当前产物采用临时签名，未做 Apple 公证。

## 升级 MyGo

运行库和 CLI 来自同一个 Go 模块。先查看 [上游发布说明](https://github.com/egoist/mygo/releases)，明确选择版本。Go 的 `@latest` 可能优先选择较早的正式版。下面的命令使用本仓库当前版本。

```bash
go get -tool github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17
go tool mygo version
make generate
go mod tidy
```

完成接口迁移后重跑以上验证。若应用版本需要调整，只编辑 [mygo.json](mygo.json) 的 `version`。保持应用标识和原有数据目录稳定，避免升级后读不到已有设置或钥匙串记录。
