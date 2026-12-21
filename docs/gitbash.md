# 从 Git Bash 迁过来

这份清单回答一件事：**日常在 Git Bash 里做的事，在 Germ 里怎么做。**

## 1. 启动

| 你以前做的 | 现在做的 |
| --- | --- |
| 开始菜单 → Git Bash | 开始菜单 → Germ（或桌面快捷方式） |
| 右键文件夹 → Git Bash Here | `germ .`，或将来加进右键菜单 |
| 固定某个仓库目录 | 配置文件里写 `"dir": "C:/src/project"` |
| 用 `git-bash.exe --cd-to-home` | 默认就是家目录 |

## 2. 交互式程序

Git Bash 的老大难：`vim`、`top`、`python` 的 REPL、`ssh` 在 MinTTY 下要 `winpty` 包一层，否则要么没输出要么按键失灵。

Germ 走 ConPTY，**程序看到的是一个真正的控制台**，所以：

```sh
vim notes.md        # 不需要 winpty
python              # REPL 正常
ssh user@host       # 正常
top                 # 正常
```

如果哪个程序仍要求 `winpty`，说明它依赖 MSYS 的伪终端层；在 Germ 里通常直接跑即可。

## 3. 复制粘贴与选择

| MinTTY | Germ |
| --- | --- |
| 选中即复制 | 默认选中即复制（`copyOnSelect`），也可 Ctrl+Shift+C |
| Ctrl+Insert 复制 / Shift+Insert 粘贴 | Ctrl+Shift+C / Ctrl+Shift+V |
| 右键＝粘贴（可配） | 右键＝菜单：新建/关闭标签、复制、粘贴、全选、清屏、字号项、设置，菜单项可配置；也可以配成粘贴/复制/忽略 |
| 拖选按字符 | 拖选按字符；双击选词 |

## 4. 中文、宽字符与字体

- 输入法直接进终端，不走 `chcp` 的手工切换。
- 宽字符（中文、emoji）按 Ghostty 的宽度规则占两格，`vim` 里的对齐不会散。
- 字体在 `font.family` 里指定（例如 `Cascadia Mono`、`Sarasa Term SC`），缺失时回退到内置 Go Mono。
- 需要强制某个编码时，程序里 `LANG=zh_CN.UTF-8` 之类照旧生效（写进 `env`）。

## 5. 路径

- bash 内部仍然是 MSYS 路径（`/c/Users/...`、`/mingw64/bin`），Germ 不做任何改写，所以 `/etc/profile` 和 `pacman` 的脚本不用动。
- 传给 Windows 程序的参数由 MSYS 运行时自己转换，行为和 Git Bash 一致。

## 6. 和 Git Bash 的差异（诚实的部分）

| 项 | 差异 |
| --- | --- |
| 主题 | Ghostty 的 617 个主题任选（`germ -themes`），浅色/深色可分设；不读 `.minttyrc` |
| 窗口 | 原生单窗口 + 标签；暂无分屏 |
| 鼠标上报 | 程序请求时可用；Shift 可强制本地选择 |
| 滚动缓冲 | 默认 10000 行，可在配置里改 |
| 通知音 | 有铃铛回调，暂未接系统提示音 |

## 7. 验收清单（在一台普通 Windows 上）

```sh
go run . -shells                                       # 应当看到 Git Bash 排第一
go run . -selfcheck                                    # console ok + timings
go run .                                               # 窗口里出现 bash 提示符
# 窗口内：
echo 你好 && ls /
vim /tmp/x        # 全屏程序
python -c "print(1)" 2>/dev/null || true
```

若 `-selfcheck` 在 console 一步失败，先看屏幕快照：把 `-selfcheck` 输出的 `screen:` 段落连同
`bash.exe -lc "echo hi"` 在 cmd.exe 里的结果一起对比——如果两者都以同样的 MSYS 错误退出，
问题在 MSYS 运行时而不是终端。
