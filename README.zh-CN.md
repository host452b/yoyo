# 🪀 yoyo

> [English](README.md) · **简体中文**

[![PyPI](https://img.shields.io/pypi/v/yoyo-cli.svg?label=pypi%20yoyo-cli)](https://pypi.org/project/yoyo-cli/)
[![Release](https://img.shields.io/github/v/release/host452b/yoyo?label=github%20release)](https://github.com/host452b/yoyo/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](#许可)

**you only yes once** —— 自动批准 AI agent 权限提示的 PTY 代理。

yoyo 坐在你的终端和 AI agent CLI（Claude Code、Codex、Cursor 等）之间，监听 agent 的输出，识别权限提示，在可配置的延迟之后自动发送确认按键——你不再需要盯着屏幕敲 `y`。

**为什么需要它**：agent CLI 每条 shell 命令、文件编辑、网络调用都来问你一次"要不要继续"。长时间无人值守跑任务（`yoyo -afk claude`）时，yoyo 帮你自动"yes"识别到的 prompt，同时留 1 秒倒计时让你拦下看起来不对的那条。**删除类命令**（`rm -rf`、`DROP TABLE`、`kubectl delete`、`terraform destroy` 等）**不自动放行**——强制转手动。详见 [删除命令安全防护](#删除命令安全防护) 段。

---

## 安装

### 一行命令安装（Linux & macOS）

```bash
curl -fsSL https://github.com/host452b/yoyo/releases/latest/download/install.sh | sh
```

脚本自动识别 OS 与架构（linux/darwin × amd64/arm64），不需要本地装 Go。

### pip（PyPI）

```bash
pip install yoyo-cli
```

pip 会选择对应架构的 wheel。每个包都包含编译好的 Go 程序。

### Windows 预览版

使用支持 ConPTY 的 Windows Terminal 和 64 位 Python。先下载对应 Python 架构的 x64 或 ARM64 wheel，再在下载目录运行以下命令。

```powershell
py -m pip install --upgrade --no-index --find-links . --pre yoyo-cli
yoyo -v
yoyo -tasks codex
```

安装后，`yoyo.exe` 位于 Python 的 Scripts 目录。如果找不到命令，请将该目录加入 PATH。使用 npm 的 `.cmd` 或 `.bat` 启动器时，yoyo 会拒绝含 Shell 特殊字符的参数。此时请直接运行原生可执行文件。

---

<details>
<summary>手动安装选项</summary>

### 预编译二进制

```bash
# Linux (amd64)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-linux-amd64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/

# Linux (arm64)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-linux-arm64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/

# macOS (Apple Silicon)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-darwin-arm64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/

# macOS (Intel)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-darwin-amd64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/
```

### go install（需要 Go 1.22+）

```bash
go install github.com/host452b/yoyo/cmd/yoyo@latest
```

> 先 `go version` 检查版本。Go < 1.22 请用上面的一行命令安装。

### 源码构建

```bash
git clone https://github.com/host452b/yoyo.git
cd yoyo
go build -o yoyo ./cmd/yoyo
sudo mv yoyo /usr/local/bin/
```

</details>

### 验证安装

```bash
yoyo -v      # 打印已装版本，例如 "yoyo v2.8.0"
yoyo -h      # 完整用法
```

### 升级 / 卸载

| 通过什么装的 | 升级命令 | 卸载命令 |
|---|---|---|
| `curl ... install.sh` | 重跑同一条 curl（自动覆盖） | `sudo rm /usr/local/bin/yoyo` |
| `pip install yoyo-cli` | `pip install -U yoyo-cli` | `pip uninstall yoyo-cli` |
| `go install` | `go install github.com/host452b/yoyo/cmd/yoyo@latest` | `rm "$(go env GOPATH)/bin/yoyo"` |
| 源码构建 | `git pull && go build -o yoyo ./cmd/yoyo && sudo mv yoyo /usr/local/bin/` | `sudo rm /usr/local/bin/yoyo` |

配置文件（`~/.config/yoyo/config.toml`）、日志（`~/.yoyo/yoyo.log`）、内存中的会话记忆都独立于二进制——升级永远不动它们，卸载也不会自动清。

---

## 快速开始

```bash
# 默认配置（1 秒延迟后自动 approve）包住 claude
yoyo claude

# 立刻 approve，不等
yoyo -delay 0 claude

# 给 codex 留 5 秒检视窗口
yoyo -delay 5 codex
```

---

## 任务队列（Codex 和 Claude）

默认在识别出的单行聊天输入框拦截重复 Enter。要让 yoyo 保存任务，请在提交第一条请求前使用 `-tasks`，或按 **Ctrl+Y** 再按 **t**。

```sh
yoyo -tasks codex
yoyo -tasks claude
# 在相同目录的另一个终端查看任务原文、尝试次数和验收记录
yoyo -task-list codex
```

例如先发 A，再输入 B，等屏幕显示完整草稿后按 Enter。yoyo 先保存 B，然后发 Ctrl+U 清空草稿。状态条显示 `#1->#2 2 open`。以下快捷键都要先按 Ctrl+Y 再松开。

| 按键 | 效果 |
|---|---|
| `p` | 把最后一条任务提到最前，显示 `#2->#1`。等待安全的空闲输入框，不强制中断工具。 |
| `u` | 在 yoyo 粘贴前撤销插队。 |
| `s` | 将可见草稿补充到第一条任务并提交。 |
| `v` | 核对第一条任务的交付物后，在空闲空输入框按此键验收。验收 B 后，yoyo 带上 A 的原始请求，提醒 Agent 先查已有结果再补做。 |
| `r` | 检查现场后继续第一条任务。若手动暂停 Agent 导致队列暂停，可按此键继续。 |
| `x` | 连按两次完整的 Ctrl+Y x 取消第一条记录。不会停止在途工具或回滚外部操作。 |

### 可选自动验收

`yoyo -task-check /绝对路径/检查程序 codex` 会启用队列。在观察到忙碌转空闲后，yoyo 运行你指定的可信程序。程序应放在 Agent 无权改写的位置。两个参数依次为任务编号和尝试次数，标准输入是请求原文。只把原文当数据处理，不要执行它。

只有全部要求都有独立证据时，检查程序才应返回 0。例如用户要求合并时应核对目标分支上的合并结果。返回 0 后自动切换到下一条。检查失败、超过 30 秒、没有观察到状态转换时保留任务。未配置检查程序时需人工按 Ctrl+Y v 验收。屏幕静默或 Agent 自称完成都不会关闭任务。

### 范围与恢复

- macOS、Linux 和 Windows 上按工作目录和 Agent 分开存储，同一队列只允许一个写入会话。原文和历史保存在 `~/.yoyo/tasks/` 的明文文件内。Unix 权限为 `0600`，Windows 使用继承的文件权限。不要提交密码等敏感内容。
- 重启后先查看记录并核对在途操作，再按 Ctrl+Y r 恢复。yoyo 无法还原 Agent 内部会话，也无法仅凭画面判断远端操作结果。
- 仅支持可见的单行输入框和已识别的页脚。多行、其他布局、原生快捷键及其他 Agent 可能绕过记录。请核对任务计数。文字和 Enter 同批到达时可能保留草稿，需核对后再按 Enter。
- 自动提交要求空闲画面上下文不变，且草稿完整回显。换行、回显超时等情况请检查输入框，重试前先清理残留草稿。
- 队列模式暂停 AFK、模糊匹配及自定义响应。仅保留内置审批，Claude 还要求第一项 Yes 高亮且有取消页脚。删除命令防护仍默认开启。队列与 `-dry-run` 分开使用。

---

## 工作原理

```
┌──────────┐   stdin    ┌───────┐   stdin    ┌───────────┐
│  终端    │ ─────────► │ yoyo  │ ─────────► │ AI agent  │
│          │ ◄───────── │ 代理  │ ◄───────── │  (PTY)    │
└──────────┘  stdout    └───────┘  stdout    └───────────┘
                            │
                   检测到 prompt?
                   等 delay 秒
                   发 "yes" 按键
```

1. yoyo 在 PTY（伪终端）里起 agent，让 agent 以为有真人在敲键。
2. 每一帧 PTY 输出经过 VT100 屏幕缓冲，解出可见文本。
3. 文本依次过规则链（自定义规则 → 内置 detector）。
4. 命中后，yoyo 等 `delay` 秒，然后发送 approval 按键。
5. 倒计时期间按任意"真"按键就能取消自动批准。
6. 终端右下角的状态条实时显示当前状态。

---

## 状态条

```
[yoyo: on 1s]           已启用，1 秒延迟，当前无 prompt
[yoyo: on 2s | Claude]  检测到 prompt，倒计时中（剩 2 秒）
[yoyo: on 0s | seen: X] 本会话已批准过同一 prompt，立即发送
[yoyo: off]             已关闭自动批准（手动模式）
[yoyo: ^Y …]            正在等 Ctrl+Y 后面的命令键
[yoyo: dry 1s]          dry-run 模式——只检测不批准
```

- **绿色** = 自动批准生效
- **黄色背景 + 闪烁** = 倒计时中
- **黄色文字** = dry-run / 等待 Ctrl+Y 命令
- **红色** = 自动批准已关闭

---

## 支持的 Agent

yoyo 自带**三个内置 detector**覆盖最常见的 AI agent CLI；超出这三个的，有三层逐级兜底机制可以叠加使用。

### 内置 detector（零配置）

| Agent | 命令 | 识别依据 |
|-------|------|---------|
| [Claude Code](https://docs.anthropic.com/en/docs/agents-and-tools/claude-code/overview) | `claude` | `───` 包围的权限框 + 编号式 `Yes` / `No` 选项 |
| [OpenAI Codex CLI](https://github.com/openai/codex) | `codex` | 审批标题 + 完整编号的批准/拒绝选项 + 唯一选择标记 + 确认/取消页脚；支持命令、网络、终端输入、文件编辑、权限和 MCP 审批 |
| [Cursor Agent](https://cursor.com/agents) | `cursor`、`cursor-agent`、`agent` | `┌─┐` 画框 + `(y)` / `n)` 选项（兼容老式"全部在框内"和新式"命令在框内、选项在框外下方"两种布局）。裸 `agent` 没写进命令级识别（太通用，会和 `ssh-agent` 等冲突）——yoyo 会在前 10 帧输出里根据 Cursor 的 banner 自动识别。 |

Codex 审批选择已识别的单次批准选项：该项已选中且页脚注明 Enter 确认时发送 Enter，否则使用该选项显示的单字母快捷键。带有 `Field 1/1` 和 `Allow` / `Cancel` 选项的 MCP 工具授权表单，无论高亮在哪一项，都发送 `1` 批准本次调用，不追加 Enter。支持菜单文本换行；不完整菜单、普通问题、无法识别或有歧义的选项等待手动输入。自定义 regex 规则及可选 fuzzy/AFK 兜底仍按各自规则工作。

`yoyo claude` / `yoyo codex` / `yoyo cursor` 会自动根据命令名选 detector。如果你是经包装脚本启动（或命令名不匹配），yoyo 会在前 10 帧输出里根据 banner 文本自动识别——所以 `yoyo my-claude-wrapper.sh` 也能跑。

### 其他 agent——三层兜底

没被内置 detector 覆盖的 agent 也能用，按"从具体到泛化"排序：

1. **自定义 regex 规则**（在 `~/.config/yoyo/config.toml` 里写 `[[rules]]`，包含 `pattern` 和 `response`，优先于内置 detector 评估）。适用于 prompt 形状固定但上游没收录的 agent，如 aider、goose、mentat、gemini-cli、devin、OpenHands、sweep 等。详见下面的 [配置文件](#配置文件)。
2. **Fuzzy 保底**（`-fuzzy`）——窄词表 y/n 检测，屏幕稳定 + 出现 `(y/n)` / `[Y/n]` / `yes/no` 这类明确标记时触发。对任意 agent 只要 prompt 里出现这些标记就能识别，不需要了解 agent 细节。
3. **AFK 模式**（`-afk`）——终端 `-afk-idle`（默认 180 秒）无输入输出后，对已识别菜单按 Enter 确认当前高亮项；对 Codex/Claude 空输入框中的明确继续询问，发送一次继续指令。未知界面、草稿、忙碌状态和已完成的回答会跳过。

自定义规则和 fuzzy 可用于其他工具；AFK 当前仅支持已识别的 Codex、Claude 菜单和输入界面，不会盲目回答未识别的提示。

---

## CLI 参考

```
yoyo [flags] <command> [args...]
```

### Flag

| Flag | 默认 | 说明 |
|------|------|------|
| `-h`、`--help` | | 查看功能、参数和快捷键帮助后退出，无需指定 agent 命令。 |
| `-delay int` | `1`（来自 config） | 自动批准前等待的秒数。`0` = 立即；`-1` = 读取 config 值。显式传入总是优先于 per-agent 配置。 |
| `-config string` | `~/.config/yoyo/config.toml` | TOML 配置文件路径，支持 `~/`。 |
| `-log string` | `~/.yoyo/yoyo.log` | 日志文件路径，支持 `~/`。 |
| `-dry-run` | off | 只检测不发送 approval 按键。状态条显示 `dry` 而不是 `on`，用来测试自定义规则。 |
| `-v` | | 打印版本后退出。 |

`yoyo -h` 查看完整帮助。

### 运行时控制

前缀键是 **Ctrl+Y**。先按 Ctrl+Y，松开两个键，再在 **1.5 秒内**按下后一个键：

| 键 | 动作 |
|-----|------|
| `0` | 切换自动批准 开/关 |
| `1`–`5` | 把延迟设为 N 秒（如果之前是关也会重新开启） |
| `a` | 切换 AFK 模式 开/关（与自动批准独立） |
| `f` | 切换 fuzzy 保底检测 开/关 |
| `q` | 强制杀掉子进程（agent 卡死时的逃生门） |
| `d` | 写一份诊断 dump 到 `~/.yoyo/dumps/`（详见 [诊断 dump](#诊断-dump)） |

`Ctrl+Y 0` 是自动批准开关，不是把延迟设为 0 秒。需要立即批准时，用 `yoyo -delay 0 <command>` 启动。运行时调整仅对当前 yoyo 进程生效，不会修改配置文件。

**取消当前倒计时**：倒计时期间按任意非 escape 键即可。

**强杀子进程**：当 agent 自己的 Ctrl-C 处理逻辑卡死（例如 Claude Code 停在 "Press Ctrl-C again to exit" 但再按也没反应），用 `Ctrl+Y  q`，**或**在 **1 秒内连按 3 次 `Ctrl-C`**。两种都是走系统级 `kill(9)` 绕开 PTY 字节流，yoyo 自己也会随后干净退出。

### 诊断 dump

按 `Ctrl+Y  d`，yoyo 会把当前一切运行时状态冻成一份 Markdown 文件写到 `~/.yoyo/dumps/yoyo-<时间戳>.md`，状态栏短暂显示该路径。dump 包含：

- yoyo 版本、Go 运行时、OS/架构、TERM、是否在 tmux 里
- 运行标志（delay、afk/fuzzy/safety 开关、dry-run、本会话已 approve 次数）
- agent 命令、kind、PID、PTY 几何
- **当前屏幕** —— yoyo 看到的完整 vt10x 渲染内容
- detector 诊断 —— 每条当前启用规则的命中/未命中结果、fuzzy 结果、safety 结果，以及带行号的复现屏幕文本
- 配置文件内容（`response = "…"` 字段自动 redact）
- 日志最后 100 行
- 环境变量（key 名含 TOKEN / PASSWORD / KEY / SECRET / API / CREDENTIAL / AUTH / BEARER / SESSION_ID 的都 redact 值）

**使用场景**：自动 y 没按预期触发的时候，立刻按 `Ctrl+Y d` 把 dump 发给维护者。detector 诊断和带行号屏幕文本就是为了把"这个场景不灵"直接转成一个回归测试。

**屏幕段不会 redact**——这是它存在的全部意义。分享前自己过一眼，里面可能有路径、命令输出、聊天片段。

### AFK 模式

AFK 是默认关闭的空闲辅助功能，默认静默时间为 **180 秒**。显式命令行参数或配置仍可覆盖该值：

```
yoyo -afk -afk-idle 180s claude
```

状态栏显示 `afk 180s`、`afk 179s` 等剩余秒数，即使 agent 没有输出也每秒刷新。键盘输入（包括 yoyo 快捷键）或 agent 输出会重新计时；状态栏自身刷新不会重置静默时间。

到期时，若识别到完整菜单且只有一个高亮项，就发送一次 Enter。支持内置 Codex/Claude 审批菜单、Codex 重试/等待菜单和 Codex 单字段选择表单。Enter 确认的就是当前高亮项，包括 Cancel、会话授权或永久授权。已被普通自动批准处理过的提示会跳过。

聊天续写仍要求可见光标位于空输入框、存在已识别的快捷键页脚，且最后一条助手消息以简单继续询问结尾，例如 `Should I continue?` 或 `需要我继续吗？`。未知或不完整菜单、多字段表单、忙碌状态、已有草稿及已完成的回答会跳过；自定义布局或改绑按键可能需要人工处理。

yoyo 先通过 bracketed paste 填入 `Continue the current task within the existing instructions.`，确认同一输入框回显了完整文本，且至少 300 毫秒没有输出后，再单独按 Enter。期间有人工输入、关闭 AFK、界面改变、命中删除命令防护、写入失败，或 2 秒内未确认回显，就取消提交。已填入的草稿留给用户检查，不会自动删除。

同一菜单或问题的哈希在每个 yoyo 进程中最多尝试一次，失败也不重复发送；请求或上下文变化后可再次触发。AFK 遵守 `-dry-run` 和删除命令防护，运行时用 `Ctrl+Y a` 切换。两个开关独立：`Ctrl+Y 0` 关闭自动批准后，AFK 仍可能开启。

Codex 布局依据本地上游源码；Claude 空闲布局使用构造测试覆盖。目前不代表所有已安装 CLI 版本都已实测，也无法据此直接得知 agent 内部的执行状态。

### 删除命令安全防护

默认**开启**。当当前屏幕内容包含**删除/清理类**命令时，yoyo 拒绝自动批准。覆盖范围：

- `rm -rf /`、`rm -rf ~`、`rm -rf *`（顶层或通配，不影响作用域明确的路径）
- `git rm -r`、`git clean -f…`
- `find … -delete`、`find … -exec rm`
- SQL 的 `DROP DATABASE/TABLE/SCHEMA/USER`、`TRUNCATE TABLE`、裸 `DELETE FROM`（无 WHERE，尽力识别）
- `kubectl delete <任何资源>`
- `terraform destroy` / `terraform apply -destroy`
- `docker` / `podman volume rm`、`system prune`、`image prune -a`

命中时状态条变成 `danger: <匹配片段>`，日志也会记原因。你仍然可以手动按 `y` / Enter 自己批准。

若你在受限环境（一次性容器、脚本化清理循环等）里跑、不在乎 `rm -rf`，可用 `-no-safety` 关闭。该防护刻意保持窄——**不会**拦 `mkfs`、`dd`、`chmod`、`chown`、`curl | sh`、`git push --force` 或 fork bomb 这类（容器环境下你常用，不该被挡）。

**配置文件权限**启动时也会检查。如果 `config.toml` 可被 group 或 other 写入，stderr 会警告——可写配置意味着攻击者可以注入 `[[rules]]` 批准任何东西。加固方法：`chmod 600 ~/.config/yoyo/config.toml`。

### Fuzzy 保底

第二层可选 detector，兜住内置 detector 认不出来的 y/n prompt。同时满足两个条件才触发：（1）屏幕在 `-fuzzy-stable`（默认 3 秒）窗口内保持不变；（2）最后 15 行里出现精确词表中的 y/n 标记，如 `(y/n)`、`[Y/n]`、`y/n?`、`yes/no` 等。光是 `Yes`、`enter` 这类常见英文词**不会**触发（防止日志、代码片段里的误报）。

```
yoyo -fuzzy claude
```

Fuzzy 命中后走标准 approval 流程，所以 `-delay` 和 memory 去重照常起效。运行时用 `Ctrl+Y f` 切换。可同时启用 AFK，但 AFK 仅在空闲窗口后处理已识别的继续询问，不覆盖所有未匹配交互。

---

## 配置文件

默认路径：`~/.config/yoyo/config.toml`

```toml
[defaults]
delay        = 1              # 批准延迟秒数（0 = 立即）
enabled      = true           # 启动时就开自动批准
afk          = false          # 启用 AFK 空闲戳
afk_idle     = "180s"          # AFK idle 阈值
fuzzy        = false           # 启用通用 fuzzy 保底
fuzzy_stable = "3s"            # fuzzy 触发前屏幕稳定窗口
log_file     = "~/.yoyo/yoyo.log"

# 按 agent 覆盖延迟（显式 -delay flag 会覆盖这里）
[agents.claude]
delay = 0                     # claude 的 prompt 立刻批准

[agents.codex]
delay = 5                     # 给 codex 的 prompt 5 秒检视时间

# 全局自定义规则——优先于内置 detector，按顺序命中
[[rules]]
name     = "my-tool-confirm"
pattern  = "Continue\\? \\[y/N\\]"   # Go regexp，匹配整屏可见文本
response = "y\r"                      # 命中后发给 agent 的按键

# 指定 agent 的自定义规则——优先于该 agent 的全局规则
[[agents.claude.rules]]
name     = "claude-custom"
pattern  = "Are you sure you want to"
response = "y\r"
```

### 规则字段

| 字段 | 必填 | 说明 |
|------|------|------|
| `name` | 否 | 命中时状态条显示的标签（默认 `"custom"`） |
| `pattern` | 是 | Go 正则，匹配整屏可见文本 |
| `response` | 是 | 发给 agent 的按键。`\r` = Enter、`\t` = Tab，以此类推。 |

### 规则链顺序

对某个 agent，规则按此优先级评估，第一个命中就生效：

1. 该 agent 的自定义规则（`agents.<name>.rules`）
2. 全局自定义规则（`rules`）
3. 该 agent 的内置 detector
4. Fuzzy 保底（如果 `-fuzzy` 开启且屏幕稳定窗口满足）

---

## 会话记忆

yoyo 会记住当前会话中批准过的每一个 prompt（用 SHA-256 哈希 cleaned body 做 key）。同一 prompt 再次出现时，无视 `-delay` 直接批准，状态条显示 `seen: <rule>`。记忆只在当前进程内有效，yoyo 退出即清空。

---

## 退出行为

- 子进程退出时 yoyo 跟着退出。
- `SIGINT`、`SIGTERM`、`SIGHUP`、`SIGQUIT` 都会恢复终端然后干净退出。
- 即使 yoyo 内部 panic，也通过 recover 保证终端被恢复。
- 退出时 stderr 会打印汇总：`yoyo: 42 prompt(s) auto-approved`。

---

## 日志

yoyo 写日志到 `~/.yoyo/yoyo.log`（可用 `-log` 或 config 里的 `defaults.log_file` 改路径）。

```
[INFO]  2026-04-02 14:32:15.123 started claude (kind=claude, delay=3s)
[INFO]  2026-04-02 14:32:20.456 prompt detected: Claude
[INFO]  2026-04-02 14:32:23.456 approval timer fired, sending response for: Claude
[ERROR] 2026-04-02 14:32:24.789 vt10x panic recovered: index out of range
```

实时跟日志：

```bash
tail -f ~/.yoyo/yoyo.log
```

---

## 常见问题

**我的 prompt 没被识别出来**

1. 加 `-dry-run` 看看 yoyo 是否能识别（但不会真发 approval）：
   ```bash
   yoyo -dry-run my-agent
   ```
   状态条能显示规则名说明检测正常，问题可能在 delay 或 enabled 配置上。

2. 盯日志看检测事件：
   ```bash
   tail -f ~/.yoyo/yoyo.log
   ```

3. 自定义 agent 可以在 config 里加 `[[rules]]`，正则匹配屏幕上的可见文本（不是带 ANSI 转义的原始字节）。

4. 打不通可以试试 `-fuzzy` 保底，或者 `-afk` 空闲兜底。

**yoyo 退出后终端是坏的**

跑 `reset` 恢复终端。这种情况一般是 yoyo 被 `SIGKILL`（无法捕获），panic recovery 才没机会还原终端。

**状态条闪烁或根本不显示**

- 确认终端支持 ANSI 转义（绝大多数支持）。
- 有些终端会忽略 ANSI 闪烁；倒计时仍会显示黄色背景。
- 终端太窄、放不下状态标签时，状态条会自动隐藏。
- 有 SIGWINCH 监听，终端缩放时状态条会重定位。

**升级 yoyo 之后 `Ctrl+Y` 前缀键没反应**

yoyo 是常驻进程：升级二进制**不会**影响已经在跑的会话——它们仍然用内存里的旧
二进制。`go install` / `pip install -U` 之后，要先**重启会话**（退出被包裹的
agent 再重新 `yoyo …`），再下结论"修复没生效"。

```bash
# 确认正在跑的会话是上次升级之后才启动的
ps -eo pid,lstart,command | grep '[y]oyo'
```

如果在**重新启动**的会话里、在 Kitty 协议终端（Ghostty、kitty、WezTerm）上
`Ctrl+Y` 仍然没反应：该转义编码（`\x1b[121;5u`）自 v2.5.0 起已在内部归一化，
请抓取原始字节并提 issue。

---

## 平台支持

| 平台 | 状态 |
|------|------|
| Linux | 完全支持 |
| macOS | 完全支持 |
| Windows | x64 和 ARM64 预览版，支持 ConPTY，待原生验证。 |

源码构建需要 Go 1.22+。

---

## 安全

### 内置防护（默认开启，除非显式关闭）

| 层 | 作用 | 关闭方式 |
|---|---|---|
| **删除命令防护**（默认开） | 屏幕上出现删除类命令（`rm -rf`、`git rm -r`、`git clean -f…`、`find -delete`、SQL 的 `DROP`/`TRUNCATE`、`kubectl delete`、`terraform destroy`、`docker/podman volume rm` / `system prune`）时拒绝自动批准，状态条变成 `danger: <片段>`。详见 [删除命令安全防护](#删除命令安全防护)。 | `-no-safety` |
| **Config 文件权限检查** | 启动时如果 `~/.config/yoyo/config.toml` 可被 group 或 other 写入，stderr 发警告——可写的 config 意味着攻击者能塞 `pattern=".*" response="y\r"` 这种全通规则批准任何东西。 | `chmod 600 ~/.config/yoyo/config.toml`（消除警告） |
| **批准延迟** | 默认 1 秒倒计时，期间按任意非 escape 键都能取消自动批准，留给你人眼检视。 | `-delay 0` |
| **强杀逃生口** | `Ctrl+Y q` 或 500ms-1s 内连按 3 次 `Ctrl-C` → SIGKILL 子进程。针对 agent 自己把 Ctrl-C 处理卡死的情况。 | 总是开启 |
| **会话去重** | 同一会话内相同 prompt 不会重复走 delay——"看过一次就算看过"的语义。 | 只在进程内，不跨会话持久化 |

### Prompt 注入（残余风险）

即使开了上面这些防护，agent 处理的恶意程序或文件仍可能伪造"像权限提示"的文本，诱导 yoyo 批准你本意不想批准的操作。防护做了删除类的底线，其他注入点仍需注意：

- agent 要处理不可信输入之前，`Ctrl+Y 0` 关掉 yoyo
- `pattern` 规则越严越好——越宽泛注入面越大
- 防护词表刻意保持窄（只覆盖删除类，**不**拦 `mkfs`/`dd`/`curl | sh`/fork bomb 这些——容器开发里常用）。要用 `-no-safety` 前先读一下 [internal/detector/danger.go](internal/detector/danger.go) 搞清楚放弃的是什么

yoyo 是为你信任 agent 及其环境的开发工作流设计的，不是为对抗性环境设计的。

---

## 变更日志

参见 [CHANGELOG.md](CHANGELOG.md)。

---

## 许可

MIT
