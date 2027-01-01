# 星轨 · Orbit for Mira

查看 [插件页预览](listing.html) 可下载离线图文介绍。源码构建请在仓库根目录运行 `node build.mjs`，需要 Node.js 和 Go。通过 Mira 安装请使用审核通过的版本。

**一念起，群星应。**

一张海报，从工作站发出。设计在 Mac 上画图，文案在笔记本上落笔。谁接了任务，谁交了稿？沿着蓝线看派发，沿着绿线找正在工作的设备、助手和会话。

![星轨总览与 Bot 游乐场，演示数据](pro.mira/assets/shot-1.png)

> **0.1.0 组网限制**　Mac 上可能看得到其他电脑在线，却读不到其助手、会话和用量。Mira 要求同步过程具备组网调用身份，Windows 也受此限制。页面每约 30 秒刷新本机数据，跨机详情取自最近一次成功的授权同步。超过 90 秒取消远端运行高亮，超过 1 小时或设备离线停止展示。空白或未同步不计为零。安装和上架都不保证持续刷新远端数据。

## 一次派发，两路回音

全景点进设备、助手和会话。路由里的「实际执行」按记录还原派发和返回。缺少可靠关联的会话单列，允许调用的关系和派发规则另列。跨空间统计只覆盖当前账号获准读取且有有效摘要的电脑。

![星轨跨空间全景，演示数据](pro.mira/assets/shot-2.png)

![协作路由，演示数据](pro.mira/assets/shot-3.png)

## 会员回本了吗？

在首页切换本空间与全部空间，点表情看近 30 天自有账号用量的美元估值、每日趋势与模型明细。打开「设置月费」可以逐家填写美元月费，年付请折算成月均值。同一服务跨空间只计一次，多份订阅填合计。手动金额优先，0 排除，清空恢复可识别的参考价。仅有可比月费的服务参与倍数计算。估值和套餐参考价不代表实际支出。

![用量详情，演示数据](pro.mira/assets/shot-4.png)

## 下一次重置，几点？

按服务和额度池看剩余时间窗口，反重力分开展示 Gemini 与 Claude / GPT。平台、个人和空间余额按需展开。缺失数值留空，不根据百分比猜账号或月费。

![会员额度，演示数据](pro.mira/assets/shot-5.png)

## 收工，去乐园碰个面

协作结束，助手回到环形步道。种花、打游戏、举哑铃，选每页 1–5 位，或按窗口自动分组。可暂停动画，单独隐藏名牌。动画不会向助手发起真实任务。

## 点一下唱片，给星轨配上音乐

点击页头的小唱片，播放或暂停内置乐曲。第一次打开时，音乐默认关闭，音量为 25%。拖动滑杆调节音量，点击喇叭静音或恢复。星轨会记住你的音量偏好，切换页面和刷新数据时音乐接着播放，曲终自动循环。音频随插件提供，无需在线串流。

## 使用与权限

- 支持 Mira 0.1.2 及以上的本地主机，Windows x64 和 Apple 芯片 Mac。由主机所有者批准「在电脑上运行程序」及本机服务，从应用打开。桌面和网页使用同一份页面。
- 安装的 Go 程序通过 Mira 本机 CLI 读取本人可见的设备、助手与路由、会员额度和用量摘要。页面只能调用三项只读工具。星轨不修改助手、路由、付费或账号配置，不添加开机项或定时自动化。
- 远端详情有赖于本人授权。可在本人终端进入插件的 `pro.mira` 目录，在 Windows 执行 `.\orbit.exe sync`，在 Mac 执行 `./orbit sync`。将 `sync` 换成 `watch` 可在前台定期同步，按 Ctrl+C 停止。对端需由本人拥有、已连接且在线，使用 Mira 默认本机端口 4970。Mira 会记录组网操作。
- 程序在本机分析最近的组网操作记录。遇到带明确追踪标识的调用时，读取发起会话对应轮次的本地工具回执来匹配目标。页面不接收完整对话、命令、密钥或绝对路径。个人插件存储保存偏好、设置的月费和最近的远端摘要，界面展示采样时间。审核细节见 [REVIEW.md](REVIEW.md)。
- 在 Mira 停用或卸载星轨即可停止页面和本机服务。若另开了前台同步窗口，也请关闭它。

## Orbit for Mira

Follow assignments, returns and active sessions across your authorized computers. Compare estimated 30-day usage to monthly subscription costs and visit the Bot Playground. Requires local execution and service approval. On Mac, peers can appear online without current details. Windows is subject to the same Mira caller checks. Remote data is sampled, not guaranteed live. See [build and review notes](REVIEW.md).
