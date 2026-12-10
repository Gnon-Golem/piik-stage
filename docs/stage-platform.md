# Piik 联机与共看测试站

房主创建房间后，点击右上角共享者菜单切换模式。朋友通过同一个房间邀请加入。站点采用 IP 白名单时，新设备需从已放行的公网出口接入。

| 模式 | 房主 | 成员 |
| --- | --- | --- |
| 单人共享 | 在菜单中选择一名共享者，可随时换人 | 被指定者选择自己的窗口或屏幕，决定系统声音和远控授权 |
| 多人共享 | 在任一小窗点击「设为主画面」 | 点击「共享我的窗口」，在自己的共享位选择来源。点击「收起我的共享位」即可退出 |
| 视频共看 | 从 B 站 BV、ss、ep 或完整链接解析选集，管理房间片单和动态片单，控制播放、暂停、换集和跳转。兼容原有 HTTPS 视频直链 | 查看片单、聊天与成员；独立切换 B 站原站弹幕与房间聊天弹幕 |

每个房间最多有四个共享位。成员的播放器只输出主画面的系统音轨。共享者自己电脑上的游戏仍通过操作系统正常发声。房间语音独立运行。多人切回单人时保留当前主画面；转入共看时结束屏幕共享和对应的远控会话，再次共享需要重新选源授权。模式、画面授权和播放进度属于本次活动房间，会在服务重启后重置。

## 实现与部署

Piik 父房间持有房主、成员、文字和语音。每路屏幕使用一个临时 Piik 媒体房间，复用窗口采集、发布订阅、远控、P2P 及嵌入式 SFU。媒体房间按当前成员签发凭据。切换主画面只更新布局与本地声音输出，已经建立的媒体连接和远控授权继续属于各自的共享者。当前测试站使用强制 SFU，服务器下行随共享路数和观众数增加。

共看沿用 SyncTV 的播放基准时间与媒体代次模型。B 站番剧通过 PGC 季度与单集接口取源，普通视频按分 P 的 CID 取源。房主在添加媒体面板扫码或输入 SESSDATA 连接账号，并单独为添加的媒体启用共享。房间标题栏没有账号入口。验证接口仅返回成功标记，观众界面只展示媒体资料。Stage 用当前条目授权请求 B 站播放信息，按成员和播放代次代理 CDN 数据。浏览器优先使用 DASH，支持时也可播放单文件。B 站弹幕按 CID 获取，浏览器依据视频当前时间绘制滚动和固定弹幕。房主设置全房播放速度，各端分别控制弹幕、音量、清晰度与画中画。无账号的普通 BV 可回退官方嵌入播放器。单独授权的媒体凭证随条目或房间清理，断开账号会撤销共享。

三模式需要开启 `PIIK_DELEGATED_SHARING=true`，前端与信令服务应同时升级。测试实例沿用原测试站的 HTTPS、站点口令、防火墙和 SFU 设置。Piik 和 SyncTV 均按 MIT 协议使用；SyncTV 原始声明随源码与网页第三方许可清单提供。

## 星空共赏的美术来源

大厅借鉴花菱百货屋顶星象馆的空间关系，将星野梦美与双球光学星象仪置于画面右侧，左侧留作标题。界面沿用 Piik 的语义状态色，暖金用于大厅主操作与放映厅导视。影片和共享画面使用独立的深色画框。大厅星光和入厅过渡响应系统减少动态效果的设置。

视觉参考包括 [Key 原作及各版封面](https://key.visualarts.gr.jp/product/planetarian/)、[梦美角色介绍](https://key.visualarts.gr.jp/product/planetarian/character/)、[AstroArts 对动画投影与耶拿星象仪的介绍](https://www.astroarts.co.jp/article/hl/a/8664_planetarian) 和 [Kazamatsuri 的同人作品集](https://forum.kazamatsuri.org/t/planetarian-fanart/475)。网站随附的主题插画由内置 ImageGen 为这次改版生成。作品及角色源自 VisualArt’s / Key，主题素材另参见 [Key 二次创作指引](https://key.visualarts.gr.jp/guideline)。Piik、SyncTV 和网页依赖的许可继续随项目保留。

主图位于 `src/client/assets/planetarium.webp` 和 `planetarium-small.webp`。生成提示词如下。

> Create a single finished cinematic 2.4:1 panoramic illustrated background for a private planetarium lobby website inspired by the gentle Japanese kinetic novel planetarian. No typography, lettering, logo, interface or border. Hand-painted 2000s Japanese animation background art, restrained delicate cel rendering. Inside an aging municipal planetarium auditorium, curved rows of muted indigo seats and warm aisle lamps on the bottom, deep midnight-blue ribbed projection dome filled with silver stars, a modest dusty Milky Way, elegant fine constellation lines. On the RIGHT HALF, the large historic Zeiss Jena dumbbell-shaped mechanical star projector with two spherical, lens-studded ends, antique metal trunnion mount, tiny amber brass details. Beside it on the far right, Hoshino Yumemi, a modest blue-haired android usher with long pale blue twin tails, distinctive white-blue ear ribbons, blue and white planetarium attendant uniform and tiny red tie, at waist height next to the mechanism, quietly welcoming the guests. Keep faces and key subjects within the central vertical 65% and right horizontal 55%. LEFT THIRD spacious and dark navy, with only subtly visible seats and a few stars, for later title overlay. Beautiful melancholy, blue reflected light, grain of painted cinema backgrounds, night in an abandoned department store, warm and hopeful rather than scary. Wide establishing shot with eye-level intimacy, meticulously detailed mechanical subject. No giant moon, no futuristic holograms.
