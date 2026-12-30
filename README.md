# Rex / Keel 原生终端

`github.com/dyike/keel-rex` 是使用 Keel / Gio 构建的原生终端 App，提供 macOS PTY 和 Windows ConPTY 后端。0.3.x 参考 [GoRex](https://github.com/egoist/gorex) 补齐工作区恢复、命令搜索、标签操作和键盘导航，保留真实终端会话、Git 操作与 macOS 原生 NSWindow 交通灯。

直接打开 `dist/Rex Keel.app`，或在项目目录运行：

```sh
CGO_ENABLED=0 go tool keel run -- -dir /path/to/project
```

Windows 在 PowerShell 中运行 `go run .`。需要 Go 1.26 和 [Windows 10 1809 或更新版本](https://learn.microsoft.com/en-us/windows/console/createpseudoconsole)；默认使用 `pwsh.exe`，未安装时依次选择 `powershell.exe`、`COMSPEC` 和 `cmd.exe`。后台服务使用 Windows 文件锁和独立进程，终端使用 ConPTY；界面加载 Segoe UI、Consolas 和可用的微软雅黑，缺失字体时使用 Go 字体。macOS 保留 `SHELL` 指定的自定义路径；当它为空、`/bin/bash` 或 `/bin/sh` 时，自动读取账号配置的登录 shell，避免 Finder 启动 App 时误用系统 bash。新会话的 `SHELL` 同步为实际选择的路径；已有会话继续保留原环境。

## 使用

### macOS 窗口与工作区

- 按 ⇧⌘N 新建窗口。将标签向下拖到出现蓝色提示时松开，或在标签右键菜单中选择 Move to new window，原有进程会继续运行。横向拖动可排序，双击标签可改名。双击顶部空白区执行 macOS 设置的标题栏操作。
- 点击顶部会话名直接切换，右键可重命名或关闭。按 ⌘N 立即新建会话，按 ⌘K 搜索，输入新名称后按 ⌘N 可直接创建命名会话。每个会话保留独立的标签、分屏、焦点和运行中的程序。旧版标签会归入同一个会话。按 ⌘B 在标签栏和侧边栏之间切换。悬停侧栏分组标题，点击 Move out 将整个工作区移到独立窗口。关闭一个窗口时，标签会并入仍打开的窗口。退出后再次启动时，所有标签在一个窗口内恢复。
- 按 ⌘, 打开 Settings，选择配色、外观、终端字体、字号和面板不透明度。Appearance 页中 Glass 的 Clear 档透明度最高，Solid 为不透明。快捷键栏使用 `mod+shift+y` 这样的写法，`mod` 表示 Command。回车保存，Reset shortcuts 恢复默认绑定。
- 在命令面板中选择 Quick Terminal 打开快捷终端。Settings → Terminal 中的 Global ⌃⌥Space 默认关闭，开启后可用 Control + Option + Space 在其他应用中呼出或收起快捷终端。macOS 版通过 Keel 注册全局热键，使用 purego 调用 AppKit 实现原生菜单和 Finder 文件拖入，均支持 `CGO_ENABLED=0`。
- 把文件拖到终端面板可插入带引号的路径。按住 ⌘ 点击 HTTP(S) 网址或 OSC 8 网页链接可在默认浏览器打开。
- 内联图片支持 iTerm2 OSC 1337 单段 `File=inline=1`，可显示 PNG、JPEG 和 GIF 首帧。单张图片的 Base64 数据最多 3 MiB，像素总数最多 4194304，每个会话最多保留最近 8 张，并受总缓存限制。不支持 Kitty 和 Sixel。已经运行的旧版会话服务需更新后才能解析图片。

### Agent 集成（macOS）

在 Settings → Integrations 中按需安装。Codex 和 Claude Code 会写入本机 Skill 和状态 hooks，OpenCode 与 Pi 仅使用共享 Skill。重启 Agent，在 Codex 的 `/hooks` 审核并启用。Remove 会清理本应用添加的规则。已有同名且无法识别的 Skill 会阻止安装。安装前请把 App 放到稳定路径，移动后可用 Repair 更新命令路径。

按 ⇧⌘A 或点顶部的波形图标打开 Activity，按会话、Agent 或状态搜索，回车跳到对应窗口和分屏。终端解析 [OSC 7501](https://www.superlogical.com/rex/docs/build/program-status)，每个分屏最多保留 64 条记录。百分比来自发送端。没有明确报告时，Detected 表示根据进程和屏幕文字估算。Completed 表示一轮交互或进程结束，任务结果需自行核对。后台任务等待、完成或失败时可以在设置中开启通知和提示音。

持久会话的 shell 获得 `REX_BLOCK`、`REX_SERVER` 及私有 `bin/rex`。遇到不支持状态上报的旧版协议 3 服务，桌面端会为新分屏自动启动配套服务，原有终端保持运行。更新应用后请用 ⌘T 新建标签，在新终端运行 `rex status demo` 可直接验证 OSC 7501。每两秒切换一个状态，演示结束时自动清除。按 ⌘B 查看带状态描述和进度的侧边栏。CLI 通过当前用户的 Unix 套接字访问本地工作区，读取和发送前请核对分屏 ID。分屏操作要求应用在运行。

```sh
rex skill status
rex ls
rex session inspect
rex split --down
rex status working --id build --progress 42 --message '编译中'
rex status done --id build
rex status clear --id build
rex help
```

#### 会话和任务恢复

Settings → Integrations 的 Auto-name 默认开启。启用 Codex 或 Claude Code 的 hooks 后，首条有效提示词会合并空白并取前 28 个字符作为未命名会话和标签的名称。自动标题会保存到本机布局文件，并显示在窗口内。手动命名优先。处理敏感内容前可关闭 Auto-name，已有名称可手动修改。

窗口关闭后优先重新连接原来的 PTY。如果服务已丢失，打开工作区后可点 Resume，或在命令面板运行 Resume disconnected agent。接收到有效的会话 ID 后，Rex 可以启动 `codex resume ID`、`claude --resume ID` 或 `opencode --session ID`。会话历史和 Agent 可执行文件需仍在原机器上。正常结束并发出清除事件后不会继续保留该记录。OpenCode 需要程序主动上报。

[OSC 7577](https://www.superlogical.com/rex/docs/build/program-resume) 接收端校验每个 PTY 的独立令牌、SHA-256 摘要、60 秒时间窗和进程 ID，仅支持上述三种恢复参数。应用不会自行执行未审核的任意恢复命令。主动结束全部会话会清理布局。

#### CLI 和远程工作区

在持久终端内运行 `rex ls` 查找分屏 ID。用 `-b ID` 指定其他分屏。调整布局、切换会话和新建窗口会改变焦点。结束分屏或会话需要显式的 `--confirm`。

```sh
rex session new review
rex session switch review
rex split --down
rex resize -b ID right
rex equalize -b ID
rex detach -b ID
rex run -b ID --wait --timeout 2m 'go test ./...'
rex wait -b ID
```

`run` 在目标分屏目录中新建一个独立的命令标签，使用 /bin/sh。指定 `--wait` 时，JSON 返回 ExitCode 和 Text。Text 为 PTY 合并输出的前 1 MiB，超限后 Truncated 为 true。超时会返回分屏 ID，进程仍在运行。

普通 SSH 连接只要求本地有 OpenSSH。以下命令会在新标签连接 SSH 配置中的 dev 主机，转发本机回环端口 8080 到对端回环端口 3000。在远端 tmux 中启动或重新连接名为 review 的会话。远端需有 tmux 和对应 Agent。断开后点 Reconnect 或执行 `rex reconnect -b ID`。省略 `--tmux` 时重新连接会启动新进程。

```sh
rex ssh --agent codex --tmux review -L 8080:3000 dev
```

需要跨主机列出、控制后台终端时，将 `dist/remote/linux-amd64/rex` 或 `dist/remote/macos/rex`（Apple Silicon）放在远端非交互 SSH 的 PATH 中，命名为 rex。独立构建可使用 `go build -o rex ./cmd/rex-server`。确认 SSH 使用的 rex 是同版本程序。远端 CLI 通过本机 Unix 套接字访问同一用户的服务。无界面模式支持 ls、new-tab、block inspect、capture、send、run、wait 和 block close，首次列出或创建时启动服务。图形布局操作需要远端运行桌面工作区。

```sh
rex remote dev ls
rex remote dev run --wait 'pwd'
rex remote dev capture -b ID
```

#### Lua 扩展

在当前工作区数据目录的 `init.lua` 中配置，macOS 正式版默认为 `~/Library/Application Support/Rex Keel/init.lua`。可在终端查看 `$REX_SERVER` 获取实际目录。启动时加载，修改后从命令面板运行 Reload init.lua。加载失败会保留上一版。只加载自己信任的配置。

```lua
rex.command("Show tasks", "mod+shift+y", function()
  rex.action("activity")
end)
rex.on("status", function(e)
  if e.state == "Failed" then rex.notify(e.session .. " failed") end
end)
```

支持 startup、focus、status 事件，以及 session、block、state 字段。命令可以用空字符串省略快捷键。可调用 activity、sessions、sidebar、split-right、split-down、new-tab、new-window、zoom、equalize、next-tab、previous-tab 和 settings。此版本使用 GopherLua，未开放系统命令和文件库，与官方 Lua API 仅部分兼容。

### 终端和分屏

每个终端连接独立的登录 shell，可以运行 Vim、SSH、Codex 和其他命令。左右、上下和嵌套分栏都可拖动分隔条调整大小，悬停或拖动时显示深灰色手柄，平时隐藏；双击分隔条恢复等分。点击面板标题切换焦点，右侧按钮用于分屏、放大和关闭。

标签栏、分屏和侧边栏按前台程序显示 Agent 图标，支持 Antigravity（`agy`）、Codex、Claude Code、OpenCode、Pi、Gemini CLI、Cursor Agent（`agent` 或 `cursor-agent`）、GitHub Copilot、Qwen Code、Kimi Code、TRAE CLI 和 Modu Code（自绘 M 标记）。图标识别独立于 Agent Hooks 配置。

内部按钮使用与 GoRex 同源的 Lucide SVG，程序标识使用 Simple Icons 和 [Lobe Icons](assets/brands/LOBEHUB-LICENSE.md)。工具栏、Git 操作、右键菜单和命令面板保持一致，支持浅色、深色与 Retina；悬停显示底色，面板放大后切换为还原符号。

终端支持系统中文输入法：选词前的拼音和候选文字显示在光标处，确认后将最终文字发送给当前程序。候选框跟随终端光标，Codex、Claude Code 等备用屏幕程序使用相同输入路径。

标签随数量增加自动缩窄，不显示横向滚动条；支持拖动排序、双击重命名和右键菜单。名称留空时显示当前程序和目录，空闲终端显示实际的 `bash`、`zsh`、`fish` 等 shell 名称。标签与面板标题使用粗体；标签图标带浅色描边和轻微旋转，重叠显示该工作区的面板，当前面板在最前。绿色圆点表示最近有输出，橙色圆点表示后台程序结束或响铃后等待查看。

⌘ 按钮打开命令面板，模糊搜索所有动作和已打开面板。方向键选择、Enter 执行、Esc 关闭；关闭后键盘焦点回到终端。目录输入支持 `~`，无效路径会显示错误。

终端支持 ANSI 样式、备用屏幕、最多 10000 行历史、中文输入和显示。滚轮查看历史，按住鼠标拖选时可用滚轮继续跨屏扩选，双击选词、三击选行，⌘A 选中保留的历史和当前屏幕，⌘C 复制、⌘V 粘贴。TUI 的鼠标协议收到左右键、修饰键和滚轮；按 Shift 可以改为选择文本。⌘F 查找终端和历史中的文本，再次查找会前进到下一处并循环。

在启用鼠标协议的 TUI 里，按住 Shift 拖选可从鼠标落点新建 Rex 选区，松开后按 ⌘C 或 Ctrl+Shift+C 复制。滚轮仍由应用处理。

使用 SSH 运行 modu_code 时，也可以直接拖选或按 Ctrl+Y，再按 ⌘C 确认。Rex 只接受最多 64 KiB 的 UTF-8 OSC52 文本，暂存内容 30 秒内可领取一次。终端输出不会自动改写或读取系统剪贴板。普通拖选时，若旧后台或跳板机无法返回 OSC52 文本，窗口会使用松开鼠标时可见选区的快照。快照保留屏幕折行，只覆盖当前屏幕。Ctrl+Y 复制代码块仍需要支持 OSC52 的后台。

Git 面板将文件分为冲突、工作区变更和已暂存三组；同一文件暂存后再次修改，会同时出现在后两组，点击各组查看对应的 diff。支持单个或全部暂存、取消暂存和提交，重命名显示新旧路径。首次提交前取消暂存也会保留工作文件；取消全部暂存保留未解决的冲突。解决冲突后点击 `Stage resolution`，所有冲突暂存后才能提交。

提交只包含已暂存内容，并运行仓库配置的 Git hooks。提交失败时显示错误、保留提交信息和暂存内容，修正后可重试。长路径单行截断，代码按原始行显示，Tab 展开为空格，两个方向均可滚动；二进制文件显示提示，符号链接显示目标路径。

原生菜单和命令面板提供浅色、深色、跟随系统和字号设置。在 macOS 上点击侧边栏 Sessions 旁的设备图标，或从命令面板选择 Show host and session server，可查看型号、芯片、内存、系统版本与会话服务。系统通知默认关闭；在命令面板选择 `Enable system notifications` 后请求权限，后台响铃或程序结束可通知，点击通知返回对应面板。

| 快捷键 | 操作 |
| --- | --- |
| ⌘T | 新建标签 |
| ⌘D / ⇧⌘D | 左右 / 上下分屏 |
| ⌘W / ⇧⌘W | 关闭面板 / 标签 |
| ⇧⌘Enter | 放大 / 恢复面板 |
| ⌥⌘方向键 | 切换焦点 |
| ⌃⌘方向键 / ⌃⌘= | 调整分隔条 / 等分 |
| ⌘1…⌘9 | 切换标签，⌘9 到最后一个 |
| ⇧⌘[ / ⇧⌘] / ⌃Tab | 前后切换标签 |
| ⇧⌘R | 重命名标签 |
| ⇧⌘P / ⌘P | 命令面板 |
| ⌘O / ⌘F / ⇧⌘K | 打开目录 / 查找 / 清屏与历史 |
| ⌘= / ⌘+ / ⌘− / ⌘0 | 增大 / 增大 / 缩小 / 重置字号 |
| ⌥⌘Q | 确认结束所有会话并退出 |
| Ctrl+C / Ctrl+D | 交给前台程序：中断 / EOF |

## CPU 和内存监控

在另一个终端运行监控工具，需要 Python 3，支持 macOS 和 Linux，无需安装依赖：

```sh
python3 tools/monitor.py
# 每秒采样，监控 60 秒并保存 CSV（文件必须尚不存在）
python3 tools/monitor.py --duration 60 --csv /tmp/keel-rex-usage.csv
# 连同终端里的 shell、命令子进程一起统计
python3 tools/monitor.py --children
# 可执行文件改过名时指定 PID；多个进程可重复传入 --pid
python3 tools/monitor.py --pid 12345 --pid 12346 --interval 2
```

默认自动识别 `Rex Keel`、`Rex Keel Dev`、`keel-rex`、`rex-server` 和 `keel run` 使用的 `rex-keel`（含带数字后缀的临时程序），分别显示窗口与服务进程及合计；启动前或退出后会继续等待，新进程启动后自动加入。按 Ctrl+C 停止，并输出采样期间的合计峰值。

CPU 是两次采样间累计 CPU 时间的增量，100% 表示占满一个核心，多线程可超过 100%；首次采样显示 `--`。Linux 的 `ps time` 精度通常为秒，短间隔的 CPU 数值会跳动，可用 `--interval 5` 延长采样间隔。内存显示 RSS（MiB），合计是各进程 RSS 相加，共享页可能重复计入；它与 macOS 活动监视器的内存口径不同。默认不包含 shell 和终端内运行的命令，使用 `--children` 才计入。

## 代码结构

UI 和后端分别位于 `internal/ui`、`internal/backend`。UI 对象保存焦点、选区、输入法和绘制缓存，通过 `Session`、`WorkspaceService` 接口操作后端；PTY、仿真器、锁和 Unix socket 由后端对象封装。后端通过订阅通道报告状态变化，UI 在自己的事件循环中安排重绘。

| 位置 / 对象 | 职责 |
| --- | --- |
| `main.go` | 解析启动参数，选择桌面或兼容的 `-server` 模式 |
| `internal/ui` 的 `app`、`terminal` | 工作区、交互、菜单和终端绘制 |
| `backend.Service` | 创建 / 接回会话、保存布局、查询状态和管理服务 |
| `backend.Session` | 统一的本地 / 远程会话接口：输入、屏幕、搜索、复制和生命周期 |
| `backend.Repository` | Git 查询、操作和文件预览 |
| `backend.HostInspector`、`SettingsStore` | 主机信息读取和设置文件存储 |
| `cmd/rex-server` | 独立服务入口，构建依赖中不包含 Gio 或 Keel UI |

```mermaid
flowchart LR
    Launcher[main.go] --> UI[internal/ui]
    UI --> Contracts[Session / WorkspaceService 接口]
    Contracts --> Backend[internal/backend]
    Server[cmd/rex-server] --> Backend
    Backend --> PTY[PTY / VT / Unix socket]
```

Go 使用结构体的方法封装对象，通过接口和组合组织职责。`ui.Options.Service` 可以注入服务实现；UI 测试使用模型替身或真实 PTY，无需访问后端私有字段。

`go run .` 继续自动启动同一可执行文件的 `-server` 模式。需要独立服务时，构建服务并指定其路径；目录参数继续决定会话和布局存放位置：

```sh
go build -o dist/rex-server ./cmd/rex-server
KEEL_REX_SERVER="$PWD/dist/rex-server" go run . -dir /path/to/project
```

也可以先手动运行服务，再让桌面连接同一个目录：

```sh
./dist/rex-server -state-dir /tmp/rex-separated-state
# 在另一个终端运行：
go run . -state-dir /tmp/rex-separated-state
```

本次拆分保持会话协议和布局格式，已有服务可继续连接。

## 会话恢复

点击侧边栏的设备图标可查看型号、芯片、内存、系统、用户，以及会话服务器的 PID、运行时长和会话统计。浮层打开时每秒刷新状态；会话总数来自服务器，包含未显示在当前窗口中的会话。旧版服务器继续保留现有会话，浮层标注当前窗口计数；服务器下次启动后提供总数。使用 `-ephemeral` 时显示本地会话状态，并说明退出 App 会结束会话。

关闭窗口或正常退出 App 会保存标签顺序、名称、分屏比例、焦点和放大状态。桌面持久工作区分为三个进程，桌面端负责交互与布局，终端服务（`-server`）解析屏幕、滚动历史和 OSC52，PTY 守护进程（`-pty-keeper`）持有终端和子进程。默认由应用自动启动，也可以通过 `KEEL_REX_SERVER` 指定配套的独立 `rex-server` 程序。

### 桌面端升级和恢复

正常退出并重新打开更新后的 App。协议兼容时，Rex 按可执行文件的构建指纹更新终端服务。新版接回同一批 PTY，原有 shell、SSH 和前台程序继续运行。打开设备面板可核对终端服务 PID、构建指纹和 PTY keeper PID。升级时终端服务 PID 会变，守护进程和 shell PID 保持不变。

- 终端服务意外退出时，已连接的窗口自动尝试重启服务并接回原会话。没有窗口时，下次打开工作区会触发恢复。无法确认是否送达的输入不会自动重发。
- 守护进程在内存中为每个终端保存约 8 MiB 的近期输出和尺寸变化，用于恢复画面。更早的历史和超出范围的终端模式可能无法完整还原。回放会丢弃历史设备查询的回复、响铃和剪贴板请求。
- 首次从单进程后台升级时，原有终端仍由原后台托管。要立即使用新版 OSC52，请新建标签连接 SSH。支持自动退出的旧后台在最后一个终端进程结束后退出，更早的后台没有安全退出接口，会继续保留。
- 请勿用 `-end-sessions` 升级。它会结束所有版本的会话并清空布局。

关闭面板或标签会结束对应会话，前台有程序运行时先确认。需要全部结束时使用 `Quit and end all sessions`。结束后的面板提供 Restart；服务断开也可重建 shell。

状态位置：

- 打包 App：`~/Library/Application Support/Rex Keel/`。
- `go run` 开发版：`~/Library/Application Support/Rex Keel Dev/`。
- `KEEL_REX_DIR` 或 `-state-dir` 可指定独立目录；`-ephemeral` 禁用持久服务。

目录中保存 `layout.json`、`settings.json`、私有 Unix socket 和服务日志。`.terminal/` 和 `.pty-keeper/` 分别存放终端服务与守护进程的运行文件。机器重启或 PTY 守护进程结束后，只能按保存布局在原目录创建新 shell。

如果启动时报 `session server protocol differs`，说明后台服务仍在使用旧协议。需要保留旧会话时，可用独立目录启动新版：

```sh
go run . -state-dir "$HOME/Library/Application Support/Rex Keel Dev-v2"
```

确认旧会话可以结束后，执行以下命令，再重新运行 `keel run`。该操作会结束旧服务中的所有 shell 和前台程序，并清空保存的工作区布局：

```sh
go run . -end-sessions
```

若启动时使用了 `KEEL_REX_DIR` 或 `-state-dir`，结束会话时也应指定同一个目录。

## 开发与验证

需要 Go 1.26；macOS 还需要 Xcode Command Line Tools。Keel 依赖固定为正式发布的 v0.6.7，构建不需要同级 Keel 仓库。macOS 的 `keel run` 使用带图标资源的临时应用包，退出时清理；热重载和 `-watch=false` 使用同一启动方式。

macOS 零 CGO 打包请运行 `./tools/build-macos.sh`。脚本调用 `CGO_ENABLED=0 go tool keel build -target darwin -o dist`，再检查成品的构建标记和签名。Keel v0.6.7 会沿用环境中的 `CGO_ENABLED`，手动打包时请显式设为 `0`。

`go tool keel` 使用 `go.mod` 固定的 CLI 版本。本地修改 Keel CLI 后，在 Keel 仓库执行 `go install ./cmd/keel`，再在本项目运行 `keel run`。

终端保留格子排布和行缓存，字形图片、位置处理与复杂文字回退通过 Keel 的 `theme.GlyphRenderer` 完成。关闭面板、重启会话、转为 Git 面板或关闭窗口时释放绘制资源。[滚动渲染基准](tools/bench/README.md#终端渲染回归)记录 CPU、Go 堆和物理内存，公共缓存回归位于 Keel 的 `ui/theme`。

```sh
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go vet ./...
python3 tools/qa_workspace.py
REX_QA_STANDALONE_SERVER=1 REX_QA_DIR=/tmp/rex-qa python3 tools/qa_workspace.py
./tools/build-macos.sh
```

`REX_QA_STANDALONE_SERVER=1` 让回归脚本构建并使用独立服务；`REX_QA_DIR` 指定截图输出目录。UI 回归测试位于 `internal/ui`，PTY、通信和性能测试位于 `internal/backend`；依赖回归测试会阻止独立服务引入 UI 包。

`tools/qa_workspace.py` 和涉及 `/bin/zsh` 的测试在 macOS 运行。Windows CI 构建桌面与独立服务，并运行 ConPTY 输入、尺寸调整、中文输出、退出状态、后台服务重连、文件锁和 Git 提交测试：

```powershell
go test ./internal/backend -run 'TestWindows|TestSessionServerLock|TestShellNames|TestRepositorySeparatesIndex' -count=1 -timeout=120s
go test ./internal/ui -run TestGitCommitInputKeepsFocusDuringRefresh -count=1
```

回归脚本使用 Keel 的内存窗口，在隔离目录启动会话服务和临时 Git 仓库，结束后清理。它检查实际 shell 名称、命令面板与焦点、中文、分屏、导航、关闭确认、历史查找，以及关闭再打开的恢复。Git 检查使用真实仓库，覆盖暂存与取消暂存、工作区和暂存区 diff、只提交暂存内容，以及提交失败后保留输入并重试。不会显示 AppKit 测试窗口，也不操作你正在使用的会话或仓库。

PTY 测试另覆盖 Ctrl+C、尺寸同步、ANSI、备用屏幕、会话隔离、Vim 保存中文、大段输入、服务重连和布局恢复。截图：[浅色](evidence/gorex-light.png)、[深色](evidence/gorex-dark.png)、[历史查找](evidence/gorex-search.png)、[恢复会话](evidence/gorex-restored.png)。内存截图不包含系统绘制的交通灯；原生菜单与通知需要在实际 App 中使用。

终端使用 [creack/pty](https://github.com/creack/pty) 和 [Charmbracelet VT](https://github.com/charmbracelet/x/tree/main/vt)。字体加载当前 Mac 的 Menlo、Helvetica Neue 和可用的 PingFang，未分发 Apple 字体。当前没有内建 SSH 连接管理；SSH 可直接在 shell 中运行。

原始视觉参考：[Rex public testing beginning](https://www.superlogical.com/updates/public-testing-beginning)。包图标使用文章公开的 `rex-icon.png`；UI 图标使用矢量绘制，交通灯使用 AppKit 原生控件。Rex / Superlogical 标识属于原作者。`design-qa.md` 中的旧截图记录保留历史实现，不代表当前终端内容。
