# 应急恢复：没有应用、后台服务不在、命令行也用不了时

这份文档给最坏的情况用：Claude 出国的应用打不开，后台服务（abroadd）没有运行或连不上，命令行 `abroad` 也用不了，而这台 Mac 断网了，或者你想彻底回到原样。

**能用正常途径时先用正常途径**，按顺序试：

1. 应用里点“回国”（恢复本机网络），或“设置 → 高级 → 卸载”；
2. 终端里执行 `abroad restore`（回国）或 `sudo abroad uninstall`（卸载）；
3. 应用被删掉时，另存的命令行还在：`sudo "/Library/Application Support/claude-abroad/bin/abroad" restore`。

## 原地升级失败、退回旧版本也没有完成时（v0.71）

`sudo scripts/m6/install/install.sh --upgrade` 报“退回旧版本也没有完成”（退出码 21）时：旧版本的程序、镜像、清单和 plist
留在 `/Library/Application Support/claude-abroad/prev/`，状态目录没有被动过。

1. 先再执行一次 `sudo scripts/m6/install/install.sh --upgrade`：它看到上一次没走完，会先接着退回旧版本（不会再升级）。
2. 还是不行、而网络有异常时，按下面“应急程序”一节用 `sudo abroad-rescue` 恢复网络（它在 `prev/bin/` 里也有一份：
   `sudo "/Library/Application Support/claude-abroad/prev/bin/abroad-rescue"`）。
3. 想彻底回到原样时执行卸载脚本 `sudo scripts/m6/install/uninstall.sh`（会连同 `prev/` 一起删掉）。

## 应急程序：后台服务不在、或状态文件损坏时

正常途径不行（命令行说连不上后台服务，或说“状态文件已损坏”）时，用应急程序 `abroad-rescue`。它以 root 按固定顺序做：
先列出要结束的 Claude 进程、你确认后结束它们（结束不了就停下，不碰网络）→ 把状态写成“已回国” → 清空 Claude 出国自己的
断网规则 → 删 DNS 设置和接管路由 → 按记录恢复 IPv6、时区和语言。每一步都打印出来；中途停下时处理后再执行一次即可。
它不删 Claude 域名解析锁和 Claude Code 的托管设置（那是“回国后 Claude 连不上”的管控，只有卸载才解除；托管设置只有 v0.68–v0.77 打开过第四道“管所有”的旧安装才有，v0.78 起后台启动时会按记录自己删掉）。打开了启动管控的
安装（首次准备做过、没卸载）里，第 4 步不是清空，而是换成“回国拦截”（只拦 Anthropic 的地址段，也是管控的一部分）。

1. 后台服务还在运行（哪怕卡住）时应急程序会拒绝，先停掉它（开发安装的服务名；会结束它管着的虚拟机，不会结束 Claude）：

   ```sh
   sudo launchctl bootout system/com.claude-abroad.dev.abroadd
   ```

2. 执行应急程序，看过清单后输入 `rescue` 确认：

   ```sh
   sudo "/Library/Application Support/claude-abroad/bin/abroad-rescue"
   ```

3. 之后要彻底卸载时，再按开发安装的说明执行卸载脚本；只想先恢复网络的话到这里就可以了。后台服务下次被拉起来时看到“已回国”，不会重新接管。

应急程序也用不了（程序被删了、报错走不下去）时，才按下面手动恢复。下面每一条都只撤 Claude 出国自己加的东西，可以重复执行。

## 第一步：先退出 Claude

**必须先做这一步**：网络恢复的那一刻，还开着的 Claude 会立刻用本机的 IP、时区和语言重新连接。

- Claude 桌面版：切到它，按 ⌘Q；没反应就在“活动监视器”里选中它，点“强制退出”。
- Claude Code：在运行它的每个终端里退出（输入 `/exit` 或按 Ctrl+D），然后关掉这些终端窗口；IDE 里的 Claude Code 插件一并关掉 IDE。
- 浏览器里打开的 claude.ai 页面：关掉。
- 确认：“活动监视器”里搜 `claude`，没有 Claude 相关的进程了再继续。

## 第二步：撤掉断网规则

```sh
sudo pfctl -a com.apple/250.abroad -F all
```

这只清空 Claude 出国自己的规则锚点，不碰系统和别的软件的规则。执行后网络应当立刻恢复（如果 pf 是 Claude 出国打开的，它会保持打开但锚点为空，无害，重启后消失）。

## 第三步：撤掉 DNS 设置

```sh
printf 'remove State:/Network/Service/claude-abroad/DNS\nquit\n' | sudo scutil
```

## 第四步：恢复 IPv6

Claude 出国启用时会关掉 IPv6。在“系统设置 → 网络 → 你正在用的网络 → 详细信息 → TCP/IP”里把“配置 IPv6”改回“自动”，或者在终端里（把“Wi-Fi”换成你的网络服务名）：

```sh
networksetup -listallnetworkservices
sudo networksetup -setv6automatic "Wi-Fi"
```

## 第五步：重启电脑

重启会清掉 Claude 出国的虚拟网卡和路由。开机后如果后台服务又起来了、又断网，说明它还注册着：

- 应用还在：打开应用，按提示回国或卸载；
- 应用不在了：在“系统设置 → 通用 → 登录项”里关掉 Claude 出国的后台服务，再重启。

## 第六步（只在要彻底卸载时）：解除 Claude 启动管控

下面这些会让 Claude 在本机网络下能正常连接。只删内容是 Claude 出国写的文件（打开看一眼再删）。

- 回国拦截（打开了启动管控的安装，回国后 Claude 出国自己的锚点里留着这两行，拦本机到 Anthropic 地址段的连接）：

  ```sh
  sudo pfctl -a com.apple/250.abroad -s rules
  # 看到的应当只有：block return out quick inet from any to 160.79.104.0/21
  #               block return out quick inet6 from any to 2607:6bc0::/32
  sudo pfctl -a com.apple/250.abroad -F all
  ```

  只想去掉这组拦截、别的都不动时，执行这一条清空就够了（只清 Claude 出国自己的锚点，不碰系统和别的软件的规则）。后台服务
  还在时它每隔几秒会重新加载这一组：先按上面“应急程序”第 1 步停掉后台服务，或者执行一键卸载。开机时的 guard 也会加载它；
  彻底去掉的办法是一键卸载，或者按本节把下面几项也删掉后，再删掉状态目录里的 `prepared` 标记
  （`/Library/Application Support/claude-abroad/state/abroadd/prepared`）。pf 如果是 Claude 出国打开的，会保持打开但锚点为空，无害，
  重启后消失。

- Claude 域名解析锁：`/etc/resolver/claude.ai`、`/etc/resolver/claude.com`、`/etc/resolver/anthropic.com`、`/etc/resolver/claudeusercontent.com`、`/etc/resolver/claudemcpcontent.com`，内容是 `nameserver 198.18.0.2`（或 `nameserver 127.0.0.1` 加 `port`）和 `timeout 1`：

  ```sh
  cat /etc/resolver/claude.ai /etc/resolver/claude.com /etc/resolver/anthropic.com /etc/resolver/claudeusercontent.com /etc/resolver/claudemcpcontent.com
  sudo rm -f /etc/resolver/claude.ai /etc/resolver/claude.com /etc/resolver/anthropic.com /etc/resolver/claudeusercontent.com /etc/resolver/claudemcpcontent.com
  ```

- Claude Code 的托管设置（只有 v0.68–v0.77 打开过第四道“管所有”的旧安装才有；v0.78 起后台启动时按记录自己删掉）：`/Library/Application Support/ClaudeCode/managed-settings.d/claude-abroad.json`（内容是指向已经取消的 `http://127.0.0.1:47821` 的代理变量，留着会让所有 Claude Code 连不上）：

  ```sh
  cat "/Library/Application Support/ClaudeCode/managed-settings.d/claude-abroad.json"
  sudo rm -f "/Library/Application Support/ClaudeCode/managed-settings.d/claude-abroad.json"
  ```

- 时区和语言：在“系统设置 → 通用 → 日期与时间”“语言与地区”里改回你原来的设置。

## 还是不行

把下面两条命令的输出（会显示网络和规则状态，不含账号）发给维护者：

```sh
sudo pfctl -a com.apple/250.abroad -s rules
scutil --dns | head -40
```
