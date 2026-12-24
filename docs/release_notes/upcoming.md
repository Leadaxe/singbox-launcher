# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights

#### AI chat
- **AI chat** in the tray menu and on the **Help** tab: write what does not work or what you want to set up, and the assistant looks at the state of the launcher and changes the settings. It needs a promo code, one code works on one device, or your own model.
- **Your own model.** Connect your Google API key in place of a promo code: the requests to the model go from your computer, the key does not go to the L×Box server. Choose the intelligence, and the launcher picks a model that answers; its name is under the answer. The chat shows how many requests and tokens were spent today, **Check connection** checks the server and the model and says whether they are reached via the VPN. Your own model asks before every change until you allow it more.
- **Your own model from any service.** Next to Google there is **Custom address**: your own proxy or a model on your computer, anything with an API of the OpenAI format. Choose the models from the list of the service or type their names, for each level; **Check connection** says for every model whether it fits. Each key stays with its address and is never sent to another service. If you go back to an earlier version of the launcher, the Google key stays, and the keys of the other services have to be entered again.
- **You see everything it does:** checks as lines, changes as cards with a status on every line. Click a line to see the request and the answer. Before deleting data, stopping the VPN or changing a remote machine it always asks. The gear in the chat sets what else it asks about, sending a key to a new address too.
- **Disable instead of deleting.** When the assistant wants to delete a rule, a server, a subscription or another thing that can be switched off, there is a third button, **Disable**. Deletions stand in a red block among the other changes and are asked about separately.
- **It changes exactly what is needed.** One server, folder, subscription, chain, Direction, rule or DNS record is switched on or off or deleted without rewriting the rest. A DNS server in use is not switched off or deleted without a replacement.
- **A server or a folder is copied without its keys leaving this computer:** the assistant asks the launcher for a copy, and the copy appears right under the original, switched off.
- **Undo all.** Before the first change of the assistant the launcher saves your settings; the **Undo all** button in the chat brings them back, what was deleted too.
- **Stop.** While the assistant is at work, **Stop** stands in place of **Send**: the answer is dropped at once, the next actions do not begin, what is done stays. You can also just write: the message is taken while the assistant is at work.
- **Select, copy and quote.** The text of the messages can be selected with the mouse. **Quote** in the right-click menu or under an answer puts the selected text, or the whole answer, into the message field.
- **A change that cuts the connection is undone by itself.** If the chat server stops answering after a change, the launcher puts the settings back and says so. When a set of changes turned the VPN off and stopped on an error, the launcher turns it on again. If the launcher runs the core itself, not through the service, it leaves the VPN to you: the system may ask for a password.
- **Your other machines too.** The assistant knows which routers and servers you manage from the launcher and can check the same things there as on this computer: whether a site opens, which country an exit is in, which hop of a chain is slow.
- **The chat works where its server does not open directly.** A request without an answer in 60 seconds goes through a relay, and the conversation stays on it to the end. After 150 seconds without an answer the chat says that there is no connection.
- **Checks run at the same time.** When the assistant looks at several things at once or checks exits on several machines, you wait for the slowest check, not for all of them one after another. Changes still go strictly in order.
- **When the chat is turned off on the server,** it shows the server's message. The changes already made stay, and what was not accepted goes with your next message.
- **Keys, passwords and the secret part of subscription links are cut out** of the settings and of your messages before they are sent. The assistant sees the site of a subscription and the host, port and name of a server. A card names each key: **Liberty VPN, key 1**. Logs are sent as they are. Without a code or your own model nothing leaves the computer. More: [AI chat](https://github.com/Leadaxe/singbox-launcher/blob/main/docs/AI_CHAT.md).

#### Starting and stopping the VPN
- **The window does not freeze** in the classic engine while the VPN starts, stops or restarts, during **Rebuild config only**, when the log level is changed, and while subscriptions update from the keyboard (Cmd/Ctrl+U).
- **"Starting…" shows what is really going on.** It stays for as long as the VPN is starting, wherever the start came from: Start, **Rebuild & start sing-box** or the tray. **Stop** cancels the start. If the start does not go through — the password prompt is cancelled, the config cannot be built — the Start button comes back at once.
- **Quitting while the administrator password window is open** closes the app at once, and the core does not start afterwards. A cancelled restart does not make the core start again after a later failure. The Portable switch and **Remove all data…** ask to stop the VPN first while it is still starting.
- **The VPN does not start on the old settings unnoticed.** **Switch to proxy mode**, **Start without IPv6** and a log level change stop if the core rejects the new config.
- **The VPN starts from your own servers** when the only subscription has never loaded; the build report warns about that subscription.
- **A change saved while another config build is running** gets into the config; it used to be lost.

#### Servers the core rejects
- **The app no longer hangs when the core rejects more than 10 servers:** the question whether to keep checking appears and can be answered.
- **The list of servers turned off after a rejection** names the folder or subscription each one comes from.
- **The Final tab turns off a chain or an auto group of your own** that the core rejects, and goes on; the check used to stop with an error.
- **An XHTTP server whose session id settings the core rejects** (for example `Base62` with length 4) is dropped from the subscription with a warning; it used to stop the whole config from starting.

#### Core
- **Core `sing-box-lx 1.14.10-lx.60`** (was 1.14.10-lx.59). A WARP server over WireGuard no longer hangs for good after the network changes, and the VPN stops normally after that. WireGuard and AmneziaWG servers that do not answer go silent after about 100 seconds without traffic and do not drain the battery. Sites and downloads over IPv6 through WARP over HTTP/3 no longer hang in a narrow network. One slow TrustTunnel connection no longer closes the others, and XHTTP does not lose data sent right before the close. The new core refuses a SOCKS4 server set to UDP only and an AmneziaWG server with junk sizes that crashed the core before; the launcher turns such a server off and the VPN starts without it.
- **The core downloaded for this computer is checked** against the checksums of its release, as it already was for remote machines. On a mismatch it is not installed and the working core stays.
- **A failed core installation does not leave the app without a core:** the previous one comes back.
- **The window does not slow down when the installed core cannot start or does not answer.** The core is asked in the background, the status shows "Core Status Checking..." meanwhile.
- **WARP MASQUE servers work on core 1.15** without being added again: that core has a new type for them, and the config gets it by itself. With core 1.14 nothing changes. On core 1.15 all such servers share one idle timeout. A server with a setting that core no longer has (only TCP or only UDP, keep-alive switched off) is left out of the config, and the build report names it.
- **A core that got fixed while the app is open** — made executable, released from quarantine, let go by an antivirus — is noticed within a minute, without restarting the app.

#### Settings and saved data
- **Settings are not lost when several changes meet:** when you save in the Configurator, tick a box, switch a server on or off while subscriptions update or while the app checks servers one by one after the core rejected some of them.
- **A damaged settings file is not wiped.** The app starts with default settings, tells you so in a window and keeps the old file next to the new one as `settings.json.bad`.
- **When a setting cannot be saved, the app says so** and the control goes back; it used to stay switched until the next start.
- **Windows:** a subscription update, a changed setting or a newly built config is not lost when its file is being read at the same moment.

#### Subscriptions
- **Import rules: Create the field if the node has none.** The checkbox is on by default, as before. Turned off, the rule only replaces the field where the node already has it.
- **The first update of a new subscription builds the config at once;** it used to end with "no nodes parsed from any source" and work only on the second try.
- **A failed update is shown as a failure.** When no subscription answered, or the core rejected the new config, you see an error with the reason instead of a green "Subscriptions refreshed".
- **A subscription that failed to update** is tried again after 15 seconds, and if it still fails, every hour; it used to wait for its full update period, up to a day or more. Subscriptions of remote machines with auto-deploy are also tried every hour.
- **Updating by hand does not switch Auto-update subscriptions back on** after you switched it off.
- **A filter or server limit saved while the subscription is loading** is applied at once, not at the next update.
- **Cancel in the subscription window** discards edits of User-Agent and HWID; they used to stay and get written by the next Save.
- **Refreshing a subscription whose address you changed but have not saved** does not put the servers of the new address under the old one.
- **Rule sets download** even when the config is rebuilt at the same moment.

#### Mixins
- **Your own edits of the finished config** — the new **Mixins** tab of the Configurator, as in L×Box on Android. A mixin is a path, an action and a JSON value: add an inbound, change a field of a server or of all servers of a type, remove a rule. Mixins are applied last on every build, so a subscription update or a changed setting does not wipe them.
- **The window of a mixin** suggests the path as you type, counts the matches and shows what the config becomes before you save.
- **A mixin that cannot be applied** stops the build with the reason, and the previous config stays in use. A server changed by a mixin is not switched off when the core rejects it.
- **They travel in LX Backup** between the computer and the phone; every remote machine has its own list. More: [Mixins](https://github.com/Leadaxe/singbox-launcher/blob/main/docs/MIXINS.md).

#### Configurator
- **The Final tab says when the core rejected the config** and shows the reason; it used to show "Build OK", and the refusal came only after Save.
- **URLTest URL, interval and tolerance on Settings now work** in the auto groups of Directions and folders. Until now those groups always used the built-in check address, 5 minutes and 100 ms. If you had changed these settings, servers will be checked at your interval after the next build.
- **A mistyped URLTest setting no longer breaks the config.** A value the core cannot use, such as "abc" for the tolerance, is replaced with the default, and **Final** names the setting.
- **Final DNS and Default domain resolver from an imported backup now take effect.** They could be lost, and the defaults were used instead. If you imported a backup earlier and its choice was lost, it starts working after the update without any action: check **Default domain resolver** and **Final DNS** on the **DNS** tab.
- **The Final tab shows the same config that Save writes** when the DNS server chosen as **Default domain resolver** has been deleted: the resolver of the template is used in both.
- **Settings without a single Direction no longer stop the VPN from starting:** the Directions of the template are used, as the Configurator already did.
- **Save keeps what came while the window was open:** servers that a subscription update brought stay, and servers the core rejected in the meantime are not switched back on.
- **Edits made while Save is running are not lost.** Closing the window after Save asks about them, and a machine's config does not pick them up before they are saved.
- **Changes made outside the open window are not overwritten silently.** When you pick another saved state on **Local**, change the log level, save a Tailscale exit node or copy settings to a machine whose Configurator is open, the window asks whether to reload the settings or keep its own.
- **The Configurator does not close or save while its own editor window is open** (a source, a Direction, a rule, a DNS record, Add server, Get WARP): that window comes to the front instead. Its changes used to be lost.
- **Save in a source window does not overwrite another source** when the settings were reloaded meanwhile. If the source is gone, the window says so.
- **The Final tab names everything left out of the config,** removed detours included, the same as after Save. It uses the URL test settings you have just changed on **Settings**, before Save.
- **A rule whose target is a subscription node, is switched off or no longer exists is left out of the config,** and the **Final** tab names it. Opening the Configurator used to switch such a rule to `direct-out`, and its traffic went directly, past the VPN. Now the rule keeps its target, marked "⚠ (missing)" in the list, and its traffic goes by the remaining rules and the default direction until you choose another target. Rules already saved with `direct-out` stay as they are: check them if you did not choose that yourself.
- **Default direction keeps your choice.** If it was a subscription node, a switched-off Direction or something that no longer exists, opening the Configurator used to replace it with `proxy-out` or `direct-out`; on `direct-out` all unmatched traffic went directly, past the VPN. Now the choice stays, marked "⚠ not used, traffic goes to proxy-out", and the **Final** tab names the reason. Switch the Direction back on, and it is in use again. If `proxy-out` is switched off too, the config is not built: the app says so, and the previous config stays until you choose another Default direction. A saved `direct-out` is not changed: check it if you did not choose it yourself. The list now opens in the same window as rule targets.
- **Check Default direction if it is a subscription node and `proxy-out` is switched off.** This traffic used to go through that node. Now the config is not built until you choose another Default direction on the **Rules** tab or switch `proxy-out` on.
- **`reject` and `drop` are gone from the Default direction list:** the core does not accept them there, and the config was not built. To block unmatched traffic, choose `block-out`. If `reject`, `drop` or `block` is already saved, for example from a backup, that traffic is blocked through `block-out`; with a saved `direct` it goes directly through `direct-out`. The **Final** tab says so. Rules can still use both.
- **A rule whose rule set is not downloaded** is left out of the config, the same as when the VPN starts.
- **A new chain, group or server** appears among the rule targets at once.
- **A server is listed under the name it has in the config.** When its name is already taken by a folder or subscription folded into a group or by a server higher in the list, the folder and subscription lists and **Preview** show it as `Name #2`. It used to be shown there as plain `Name`, so a Direction filter or a chain could point at something else. On **Servers** such a server also gets its own warnings and its own source in the filter. In the top list of **Sources** its row keeps the name you gave it and adds `in config: Name #2`.
- **Node counts next to sources** do not end up on the wrong rows after a source is deleted or moved.
- **With two Configurators open,** a click on a machine's one does not bring this computer's to the front.
- **The final DNS server follows the template if you never pressed Save in the Configurator** (for example, only imported a backup): it is now the one set in the template (`direct_dns_resolver`), not the first in the list. To choose another one, open Configurator → DNS → **Final DNS** and press Save.
- **DNS: a group left with no servers no longer stops the VPN.** A DNS server that resolves its own address through such a group, with the reference written as an object, kept the reference, and the core rejected the config. The reference is now removed, as it already was for the short form.
- DNS tab: the row of a group shows the change at once when one of its servers is switched off or on.
- DNS server window: **Resolve name via** written as an object in the JSON is shown in the form and stays an object after Save. The form used to show "none" and Save removed the setting.
- **Rules:** a preset switched on after its rule sets were downloaded shows its group on the Directions tab and in the target lists at once; the group of a deleted preset leaves them at once if no rule or other Direction uses it.
- **Rules:** "Convert to user rule(s)" keeps where the traffic goes. With the default settings, rules made from "Russia-only services", "Russian domains & IPs" and "Games" went direct, past the VPN, whatever target was picked; so did some of the rules made from "Tg => ipv6". If you converted one of them before, check the target of its rules. The question before converting now lists what is not carried over, and the button is gone from presets that cannot become rules: Traffic Processing, FakeIP, Block HTTPS/SVCB records, Tailscale networks, Tunnel ingress and Tunnel routes.
- **Rules:** a rule keeps its target when the preset that added this group is switched off or deleted: the group stays as your own Direction. Such a rule used to switch to direct without a word. If a target does disappear while you edit, the Final tab says so.
- **Directions:** your changes to a preset's group are kept when you switch the preset off and on again; they used to be erased. If an app update changed that group while the preset was off, the previous values stay too; **Reset** brings back the preset's own.
- **Directions:** a change made on the **JSON** tab of a preset's group — a deleted `options` key, another `type` — is kept too when you switch the preset off and on; it used to come back from the preset. While the preset is on, that tab shows the link to it and your changes instead of the whole group: a field you write next to `ref` replaces the preset's one, so `"options": {}` deletes all its options. Save from the **JSON** tab no longer clears the node filter of a Direction that comes from a preset or the template.
- **Directions:** a node filter you cleared in a preset's group stays cleared when settings saved by an old version or a backup are opened with that preset switched on. A launcher backup made before v1.6.0 has only the name of such a group; its filter comes from the preset.
- **Directions:** **Preview** of a Direction with saved changes shows what is in the form now, not the filter saved before; a `urltest` Direction has no `[default]` mark there, since that type has no default. A `type` changed on the **JSON** tab stays when you save the Direction again, and options the new type does not have are left out of the config, so the core accepts it.
- Directions: the **Default node** field is unavailable for a Direction of type `urltest`, which has no default.
- **Configurator:** numbers like "#2" in server names are up to date right after a preset is switched on or off.
- **Directions:** a Direction turned off in an earlier version can be turned on again in the list; it used to look turned on while the config left it out.

#### Remote machines
- **The warning about a chain that did not get into the config** names the reason from the last build for this computer; after building the config of a machine it could show the reason of that machine.
- **After Save, a machine's config is always built from what was saved,** including servers that a subscription update brought while the window was open. An edit made meanwhile does not fail the Save. The window with the config path lists what was left out, such as dropped rules and removed detours.
- **The ⓘ window of a machine lists the rules left out of its config** because of their target, also when auto-deploy built it.
- **Rule sets of a machine are downloaded before its config is built.** One that did not download is tried again on the next Save, and with auto-deploy on, every hour; once it downloads, the rule reaches the machine by itself.
- **Auto-deploy: new servers reach the machine** even if another subscription of that machine fails or the machine was not ready at that moment; they used to wait for the next change.
- **Auto-deploy: a config that the core rejected is never sent to the machine.** The previous one stays, and the notification says so.
- **A server the core rejected while a machine's config was being built** stays switched off after the Configurator is closed; it used to be checked and rejected again every time.
- **A machine's config rebuilt without the Configurator** (auto-deploy, Debug API) does not keep a rule aimed at a subscription node: the rule is left out, as on this computer.
- **Pairing a machine again does not break its working connection** if the attempt fails, the app is closed or the disk fails halfway: the old keys stay until the new ones are recorded.
- **The order of machines, their ssh address and the auto-deploy box** do not reset by themselves.
- **Copying the share links of the whole list** takes the nodes of the connected machine, not of this computer.
- **The machine's file list** does not show unfinished rule set downloads.

#### Servers
- **WARP opened through another server, from an L×Box backup.** L×Box can open WARP through a server in another country, so that websites see that country. The launcher keeps this setting and gives it back in its own backup, but its core cannot do this yet, so such a server is left out of the config and the build report says why. It is never turned on without the setting: it would exit in your own country.
- **OpenVPN profiles.** An `.ovpn` file or its text pasted into the Add field becomes a server, together with its certificates, keys and backup servers. A profile without a username and password is added too: fill them in on the server's **Settings** tab. If a profile cannot work here (TAP, a key protected by a passphrase, XOR obfuscation, a one-time code), the app says why.
- **OpenVPN in Add server** and on the server's **Settings** tab: address, username and password, certificates and keys, tls-auth and tls-crypt, ciphers, compression, MTU, backup servers. **Load .ovpn file…** fills the form from a profile.
- **A subscription can serve a file instead of a list:** an `.ovpn` profile or a WireGuard / AmneziaWG `.conf`. Such an address used to end with a decoding error.
- **A server that a subscription could not add** shows the reason in plain words and in the language of the app — in the list, on **Overview** and on **Final**; before, it was the parser's technical text, partly in Russian even in the English interface.
- **A WireGuard or AmneziaWG `.conf` file without a name of its own** gives the server the name of the file, both in the common list and in a folder; it used to be named after the server address.
- **WARP MASQUE:** a new node gets MTU 1300 instead of 1280 — at 1280 QUIC over IPv6 through WARP did not come up. Nodes you already have keep their MTU.
- **WARP MASQUE on core 1.15:** **Copy server link** gives the link of such a server. It used to copy nothing for it, and copying several servers left it out without a word.
- **OpenConnect:** the certificate buttons find a server that lies in a folder with a name prefix; they used to answer "node is not found in the saved configuration" or could edit a server with the same name in another folder.
- **A server without a port,** such as OpenConnect, shows only its address in the info window instead of `host:0`.
- **Tailscale:** **Save choice** does not write the exit node to your own server when the running node with that name comes from a subscription.
- **Servers with the same name:** when the config calls the second one "X #2", copying twice for Taildrop goes through that server, and the Configurator does not offer as a rule target a folder server whose name goes to another node.
- **The node list does not show nodes of the previous group** when you switch groups quickly on a slow machine; after a deploy that removed the group, the status line, filter chips and sorting follow the new group too.

#### Links
- **A click on a link adds a subscription or a server.** `lxbox://sub/…` and `lxbox://node/…` open the launcher and show the full subscription address or the list of servers; nothing is added or downloaded until you press **Add**. The same links can be pasted into the **Add** field. L×Box reads them too.
- **Which program opens these links** is the checkbox **Settings → Connection → Open lxbox:// links in this app**. With the Windows installer and on macOS it is on. In the portable Windows version and on Linux it is off: turn it on for clicks to work. It creates `HKCU\Software\Classes\lxbox` or, on Linux, a `.desktop` file; turning it off or **Remove all data…** deletes them, deleting the program folder by hand does not.
- **Rule links are written as `lxbox://rules/…`.** Chrome did not open the previous form, `lxbox://rules:…`. Old links still work here. L×Box 2.26.6 and launcher 2.4.12 do not read the new form: update them.

#### Windows and language
- **Windows:** special characters in a server name stay plain text in a system notification and cannot run a command (a security fix; the Windows 7 build has it too).
- **Drop-down lists show the chosen value in full** — in import rules, on the DNS tab, in the Direction list, saved states, the service window, the error journal and the logs; the value used to be cut to «…» next to free space. Field names on the server's Info tab are no longer cut either.
- **The mouse wheel scrolls the form even over its fields** — in Add server, server and subscription settings, Get WARP, DNS, Directions, presets, import rules, machines, the service window, diagnostics and the launcher settings; the wheel used to get stuck in the field. A multi-line field scrolls by itself only when its text does not fit.
- **The app does not freeze while a system file dialog is open:** adding servers from files, backup export and import, loading a saved state, choosing a rule-set file, importing machines.
- **The traffic profiler does not slow the app's windows down** under heavy traffic.
- **Servers sent through `vpn ①` or `vpn ②` stay in the config.** These Directions offer `proxy-out`, which takes every server, so the build saw a circle and dropped every such server but the first. Now they are only not offered inside `proxy-out`.
- **The Configurator does not save a circle:** when A would go through B while B already goes through A, it names the whole circle and changes nothing — for the detour of a server or a folder, chains, groups, the options of a Direction, the switch of a row, a move into a folder, a pasted record and a preset. It used to be saved, and servers disappeared from the config.
- **Closing the Logs window** can no longer crash the app.
- **Russian interface:** the traffic profiler, subscription update progress, error windows and several Configurator questions are translated; they used to be in English.

#### Debug API
- **`/state/mixins`:** list, add, change, delete and reorder mixins; `/state/mixins/preview` shows what one does to the config.
- **New calls:** `/help?format=json` — the full reference with parameters and a class for every method; `/logs`; `/proxies/switch`; `/assistant/check-url`, `/assistant/check-exit`, `/assistant/overview`. The checks and the overview work for remote machines too.
- **`/snapshots`:** save the settings under a name and return to them; a snapshot lives for a day.
- **A circle is refused:** when a change would send server A through B while B already goes through A, the API saves nothing and names every step of the circle, for chains, groups and Directions too. It used to be saved, and the servers disappeared from the config.
- **A detour that would lead past the VPN is refused:** to a chain, to a server that is off, or one that leaves `proxy-out` without servers. The API used to save it, and the server connected directly.
- **`/action/reconnect`** restarts the core. `/action/start`, `/action/reconnect` and `/action/stop` take `wait=1..60` and answer when the VPN is up or down, in both engines. `/action/stop` now always waits, up to 10 s, and answers `504` when the core has not stopped; it used to be `500`.
- **`/state` and `/proxies` always answer for this computer's core.** With a machine open on **Remote** they used to show its servers.
- **A preset's group stays** while something leads to it also when the preset is switched off or deleted through the API, as in the Configurator. `PATCH /state/rules` now updates the DNS and Directions of the presets when it adds, deletes, switches on or switches off a preset.
- **`POST /action/rebuild-config` builds `config.json` when the file is missing.** It used to answer "ok" and leave it missing.
- In the classic engine `/action/start` and `/action/stop` wait for the outcome and report the reason when the core did not start or stop.
- When the core rejects the new config, the reply says `config_rebuilt: false` with the reason; it used to report success.
- `POST /action/update-subs` answers with an error and the reason when the config could not be built after the update; it used to report success. The reply also says how many subscriptions were updated and names the ones that were not, with the reason.
- Parameters such as `wait` can be sent in the address or in a JSON body; they used to be ignored in the body. An unknown field in the body is an error.
- A wrong port shows one error window instead of two.

### Technical / Internal
- **The config is built in one place.** Save, Start, the Final tab and the config of a connected machine used to prepare the build separately; now they share one build, and the config itself stays the same.

## RU
### Основное

#### AI-чат
- **AI-чат** в меню трея и на вкладке **Справка**: напишите, что не работает или что хотите настроить, — AI-помощь посмотрит состояние лаунчера и изменит настройки. Нужен промокод, один код работает на одном устройстве, или своя модель.
- **Своя модель.** Подключите свой API-ключ Google вместо промокода: запросы к модели идут с вашего компьютера, ключ на сервер L×Box не уходит. Вы выбираете уровень ума, а лаунчер — модель, которая отвечает; её имя стоит под ответом. В чате видно, сколько запросов и токенов ушло за сегодня, а **Проверить связь** проверяет сервер и модель и говорит, идут ли запросы через VPN. Своя модель спрашивает перед каждым изменением, пока вы не разрешите больше.
- **Своя модель из любого сервиса.** Рядом с Google появился **Свой адрес**: ваш прокси или модель на вашем компьютере, всё с API формата OpenAI. Модели для каждого уровня выбирают из списка сервиса или вписывают; **Проверить связь** говорит о каждой модели, подходит ли она. Ключ остаётся при своём адресе и другому сервису не отправляется. Если вернуться на прежнюю версию лаунчера, ключ Google останется, а ключи других сервисов придётся ввести заново.
- **Видно всё, что она делает:** проверки — строками, изменения — карточками со статусом на каждой строке. Нажмите на строку, чтобы увидеть запрос и ответ. Перед удалением данных, остановкой VPN и изменением на подключённой машине она всегда спрашивает. О чём ещё спрашивать, в том числе об отправке ключа на новый адрес, задаётся шестерёнкой в чате.
- **Выключить вместо удаления.** Когда AI-помощь хочет удалить правило, сервер, подписку или другую вещь, которую можно выключить, есть третья кнопка — **Выключить**. Удаления стоят красным блоком среди остальных изменений, о них отдельный вопрос.
- **Меняется ровно то, что нужно.** Один сервер, папку, подписку, цепочку, Направление, правило или запись DNS можно включить, выключить или удалить, не переписывая остальное. DNS-сервер, которым что-то пользуется, без замены не выключается и не удаляется.
- **Сервер или папка копируются, а их ключи не покидают компьютер:** помощница просит лаунчер сделать копию, и та встаёт сразу под оригиналом, выключенная.
- **Откатить всё.** Перед первым изменением AI-помощи лаунчер сохраняет настройки; кнопка **Откатить всё** в чате возвращает их, и удалённое тоже.
- **Стоп.** Пока AI-помощь работает, на месте **Отправить** стоит **Стоп**: ответ обрывается сразу, следующие действия не начинаются, сделанное остаётся. Можно и просто написать: сообщение принимается, пока AI-помощь работает.
- **Выделить, скопировать, процитировать.** Текст сообщений выделяется мышью. **Цитировать** в меню по правой кнопке или под ответом вставляет выделенное или весь ответ в поле сообщения.
- **Изменение, после которого пропала связь, отменяется само.** Если после изменения сервер чата перестал отвечать, лаунчер возвращает настройки и сообщает об этом. Если набор изменений выключил VPN и остановился на ошибке, лаунчер включит его снова. Когда ядро запускает сам лаунчер, а не служба, VPN остаётся за вами: система может спросить пароль.
- **С подключёнными машинами тоже.** AI-помощь знает, какими роутерами и серверами вы управляете из лаунчера, и может проверить на них то же, что на этом компьютере: открывается ли сайт, из какой страны выход, где тормозит цепочка.
- **Чат работает и там, где его сервер не открывается напрямую.** Запрос без ответа за 60 секунд уходит через ретранслятор, и разговор идёт через него до конца. Через 150 секунд без ответа чат сообщает, что связи нет.
- **Проверки идут одновременно.** Когда AI-помощь смотрит сразу несколько вещей или проверяет выходы на нескольких машинах, ждать надо самую долгую проверку, а не все по очереди. Изменения по-прежнему идут строго по порядку.
- **Когда чат выключен на сервере,** он показывает сообщение сервера. Сделанные изменения остаются, а то, что сервер не принял, уйдёт со следующим вашим сообщением.
- **Ключи, пароли и секретная часть ссылок на подписки вырезаются** из настроек и ваших сообщений до отправки. AI-помощь видит сайт подписки, а у сервера — хост, порт и имя. На карточке каждый ключ назван: **Liberty VPN, ключ 1**. Журналы уходят как есть. Без кода и без своей модели с компьютера ничего не уходит. Подробнее: [AI-чат](https://github.com/Leadaxe/singbox-launcher/blob/main/docs/AI_CHAT.ru.md).

#### Запуск и остановка VPN
- **Окно не замирает** в классическом режиме при запуске, остановке и перезапуске VPN, при **Rebuild config only**, при смене уровня лога и при обновлении подписок с клавиатуры (Cmd/Ctrl+U).
- **«Starting…» показывает то, что происходит на деле.** Надпись держится, пока VPN запускается, откуда бы запуск ни пришёл: Start, **Rebuild & start sing-box** или трей. **Stop** его отменяет. Если запуск не состоялся — отменён ввод пароля, не собрался конфиг, — кнопка Start возвращается сразу.
- **Выход при открытом окне пароля администратора** закрывает программу сразу, и ядро после этого не запускается. Отменённый перезапуск не приводит к тому, что ядро стартует само после следующего сбоя. Переключатель Portable и **Remove all data…** просят сначала остановить VPN, если он ещё запускается.
- **VPN не запускается незаметно на старых настройках.** **Switch to proxy mode**, **Start without IPv6** и смена уровня лога останавливаются, если ядро отвергло новый конфиг.
- **VPN запускается на своих серверах**, если единственная подписка ещё ни разу не загрузилась; о самой подписке предупреждает отчёт сборки.
- **Настройка, сохранённая во время другой сборки конфига,** попадает в конфиг; раньше она терялась.

#### Серверы, которые отвергает ядро
- **Программа не зависает, когда ядро отвергло больше 10 серверов:** вопрос, продолжать ли проверку, появляется, и на него можно ответить.
- **В списке серверов, выключенных после отказа,** видно, из какой папки или подписки каждый из них.
- **Вкладка Final выключает вашу цепочку или авто-группу,** которую отвергло ядро, и продолжает; раньше проверка останавливалась с ошибкой.
- **XHTTP-сервер с настройками идентификатора сессии, которые ядро отвергает** (например, `Base62` с длиной 4), отбрасывается из подписки с предупреждением; раньше из-за него не запускался весь конфиг.

#### Ядро
- **Ядро `sing-box-lx 1.14.10-lx.60`** (было 1.14.10-lx.59). Сервер WARP через WireGuard больше не зависает насовсем после смены сети, и VPN после этого останавливается как обычно. Серверы WireGuard и AmneziaWG, которые не отвечают, замолкают примерно через 100 секунд без трафика и не расходуют батарею. Сайты и загрузки по IPv6 через WARP по HTTP/3 больше не виснут в узкой сети. Одно медленное соединение TrustTunnel больше не закрывает остальные, а XHTTP не теряет данные, отправленные прямо перед закрытием. Новое ядро отвергает сервер SOCKS4, настроенный только на UDP, и сервер AmneziaWG с размерами мусорных пакетов, которые раньше роняли ядро; лаунчер такой сервер выключает, и VPN запускается без него.
- **Ядро, скачанное для этого компьютера, сверяется** с контрольными суммами релиза; для удалённых машин так было и раньше. Если сумма не совпала, оно не ставится, а рабочее ядро остаётся.
- **Неудачная установка ядра не оставляет программу без ядра:** возвращается прежнее.
- **Окно не тормозит, если установленное ядро не запускается или не отвечает.** Ядро спрашивают в фоне, а в статусе тем временем написано «Статус ядра: Проверка...».
- **Серверы WARP MASQUE работают на ядре 1.15**, добавлять их заново не нужно: в этом ядре у них новый тип, и в конфиг он попадает сам. На ядре 1.14 ничего не меняется. На ядре 1.15 срок простоя у всех таких серверов общий. Сервер с настройкой, которой в этом ядре больше нет (только TCP или только UDP, выключенный keep-alive), в конфиг не попадает, и отчёт сборки его называет.
- **Если ядро починили при открытой программе** — дали право запуска, сняли карантин, антивирус закончил проверку, — программа замечает это в течение минуты, без перезапуска.

#### Настройки и сохранённые данные
- **Настройки не теряются, когда сходятся несколько изменений:** вы сохраняете в Конфигураторе, переключаете галку, включаете или выключаете сервер, пока обновляются подписки или пока программа по одному проверяет серверы после отказа ядра.
- **Повреждённый файл настроек не стирается.** Программа запускается с настройками по умолчанию, сообщает об этом окном, а старый файл остаётся рядом как `settings.json.bad`.
- **Если настройку не удалось сохранить, программа об этом говорит** и возвращает переключатель назад; раньше он оставался переключённым до следующего запуска.
- **Windows:** обновление подписки, изменённая настройка и новый конфиг не теряются, если их файл в этот момент кто-то читает.

#### Подписки
- **Правила импорта: «Создавать поле, если его в узле нет».** Галка включена по умолчанию, как и работало раньше. Если её снять, правило только заменяет поле там, где оно уже есть.
- **Первое обновление новой подписки сразу собирает конфиг;** раньше оно заканчивалось ошибкой «no nodes parsed from any source» и срабатывало только со второго раза.
- **Неудачное обновление показано как неудачное.** Если ни одна подписка не ответила или ядро не приняло новый конфиг, видна ошибка с причиной, а не зелёное «Subscriptions refreshed».
- **Подписка, которая не обновилась,** запрашивается ещё раз через 15 секунд, а если снова неудача — каждый час; раньше она ждала полный период обновления — сутки и больше. Подписки удалённых машин с авто-деплоем тоже запрашиваются каждый час.
- **Ручное обновление не включает обратно Auto-update subscriptions,** если вы его выключили.
- **Фильтр и лимит серверов, сохранённые во время загрузки подписки,** действуют сразу, а не со следующего обновления.
- **Cancel в окне подписки** отменяет правку User-Agent и HWID; раньше она оставалась и записывалась ближайшим сохранением.
- **Обновление подписки, адрес которой вы сменили, но не сохранили,** не кладёт серверы нового адреса под старый.
- **Наборы правил скачиваются,** даже если в этот момент пересобирается конфиг.

#### Миксины
- **Свои правки готового конфига** — новая вкладка **Mixins** Конфигуратора, как в L×Box на Android. Миксин — это путь, действие и JSON-значение: добавить inbound, изменить поле сервера или всех серверов одного типа, удалить правило. Миксины применяются последними при каждой сборке, поэтому обновление подписки или смена настройки их не стирает.
- **Окно миксина** подсказывает путь по ходу набора, считает совпадения и показывает, каким станет конфиг, ещё до сохранения.
- **Миксин, который не применяется,** останавливает сборку с причиной, в работе остаётся прежний конфиг. Сервер, который изменил миксин, не выключается, когда ядро его отвергает.
- **Миксины едут в LX Backup** между компьютером и телефоном; у каждой удалённой машины свой список. Подробнее: [Миксины](https://github.com/Leadaxe/singbox-launcher/blob/main/docs/MIXINS.ru.md).

#### Конфигуратор
- **Вкладка Final говорит, что ядро отвергло конфиг,** и показывает причину; раньше на ней стояло «Build OK», а отказ приходил только после Save.
- **URLTest URL, interval и tolerance на вкладке Settings теперь действуют** в автогруппах Направлений и папок. Раньше у этих групп всегда стояли встроенный адрес проверки, 5 минут и 100 мс. Если вы меняли эти настройки, после следующей сборки серверы будут проверяться с вашим интервалом.
- **Опечатка в настройке URLTest больше не ломает конфиг.** Значение, которое ядро не примет, например «abc» в допуске, заменяется значением по умолчанию, а вкладка **Final** называет настройку.
- **Final DNS и Default domain resolver из импортированного бэкапа теперь действуют.** Раньше они могли потеряться, и работали значения по умолчанию. Если вы импортировали бэкап раньше и его выбор тогда потерялся, после обновления он начнёт действовать сам: проверьте **Default domain resolver** и **Final DNS** на вкладке **DNS**.
- **Вкладка Final показывает тот же конфиг, что запишет Save,** и когда удалён DNS-сервер, выбранный как **Default domain resolver**: в обоих случаях берётся резолвер шаблона.
- **Настройки без единого Направления больше не мешают запуску VPN:** берутся Направления шаблона, как это уже делал Конфигуратор.
- **Save сохраняет то, что пришло, пока окно было открыто:** серверы, которые принесло обновление подписки, остаются, а серверы, которые за это время отвергло ядро, не включаются обратно.
- **Правки, сделанные во время Save, не теряются.** При закрытии окна после Save он о них спросит, а в конфиг машины они не попадут, пока не сохранены.
- **Изменения, сделанные мимо открытого окна, не затираются молча.** Если выбрать другое сохранённое состояние на **Local**, сменить уровень лога, сохранить exit node Tailscale или скопировать настройки на машину, чей Конфигуратор открыт, окно спросит, перечитать настройки или оставить свои.
- **Конфигуратор не закрывается и не сохраняет, пока открыто его окно правки** (источник, Направление, правило, запись DNS, добавление сервера, Get WARP): это окно выходит вперёд. Раньше правка в нём терялась.
- **Save в окне источника не записывает его поверх другого,** если за это время настройки перечитали. Если источника уже нет, окно об этом говорит.
- **Вкладка Final называет всё, что не вошло в конфиг,** в том числе снятые detour, — то же, что после Save. Настройки проверки задержки она берёт те, что вы только что поменяли на **Settings**, ещё до Save.
- **Правило, чья цель — узел подписки, выключена или больше не существует, не входит в конфиг,** и вкладка **Final** его называет. Раньше при открытии Конфигуратора такое правило переходило на `direct-out`, и его трафик шёл напрямую, мимо VPN. Теперь цель остаётся прежней, в списке у неё пометка «⚠ (нет в конфиге)», а трафик идёт по остальным правилам и направлению по умолчанию, пока вы не выберете другую цель. Правила, уже сохранённые с `direct-out`, не меняются: проверьте их, если выбирали не вы.
- **Направление по умолчанию остаётся таким, как вы выбрали.** Если это был узел подписки, выключенное Направление или то, чего больше нет, при открытии Конфигуратора оно заменялось на `proxy-out` или `direct-out`; с `direct-out` весь трафик, не попавший под правила, шёл напрямую, мимо VPN. Теперь выбор остаётся с пометкой «⚠ не используется, трафик идёт в proxy-out», а причину называет вкладка **Final**. Включите Направление обратно — оно снова в работе. Если выключен и `proxy-out`, конфиг не собирается: программа об этом скажет, а прежний останется, пока вы не выберете другое направление по умолчанию. Уже сохранённый `direct-out` не меняется: проверьте его, если выбирали не вы. Список теперь открывается в таком же окне, как цели правил.
- **Проверьте направление по умолчанию, если это узел подписки, а `proxy-out` выключен.** Раньше такой трафик шёл через этот узел. Теперь конфиг не собирается, пока вы не выберете другое направление по умолчанию на вкладке **Правила** или не включите `proxy-out`.
- **Из списка направления по умолчанию убраны `reject` и `drop`:** ядро их там не принимает, и конфиг не собирался. Чтобы блокировать трафик, не попавший под правила, выберите `block-out`. Если `reject`, `drop` или `block` уже сохранены, например пришли из бэкапа, этот трафик блокируется через `block-out`; с сохранённым `direct` он идёт напрямую через `direct-out`. Вкладка **Final** об этом говорит. В правилах оба остались.
- **Правило, чей набор правил не скачан,** не попадает в конфиг — так же, как при запуске VPN.
- **Новая цепочка, группа или сервер** сразу появляется среди целей правил.
- **Сервер в списках назван так же, как в конфиге.** Если его имя раньше заняла папка или подписка, свёрнутая в группу, либо сервер выше по списку, список папки и подписки и **Preview** показывают его как «Имя #2». Раньше там стояло просто «Имя», и фильтр Направления или цепочка могли попасть не на тот сервер. На вкладке **Серверы** у такого сервера теперь свои предупреждения и свой источник в фильтре. В общем списке **Sources** его строка сохраняет заданное вами имя и добавляет «в конфиге: Имя #2».
- **Счётчики узлов** не оказываются у чужих источников после удаления или перестановки.
- **При двух открытых Конфигураторах** клик по окну машины не поднимает окно этого компьютера.
- **Итоговый DNS-сервер берётся из шаблона, если вы ни разу не нажимали Save в Конфигураторе** (например, только импортировали бэкап): теперь это указанный в шаблоне (`direct_dns_resolver`), а не первый в списке. Выбрать другой: Конфигуратор → DNS → **Final DNS**, затем Save.
- **DNS: группа, в которой не осталось серверов, больше не мешает запуску VPN.** DNS-сервер, который узнаёт свой адрес через такую группу, сохранял ссылку на неё, если ссылка записана объектом, и ядро отвергало конфиг. Теперь ссылка снимается, как уже снималась в короткой записи.
- Вкладка DNS: строка группы меняется сразу, когда её сервер выключают или включают.
- Окно DNS-сервера: **Resolve name via**, записанный в JSON объектом, виден в форме и после Save остаётся объектом. Раньше форма показывала «нет», а Save стирал настройку.
- **Rules:** пресет, включённый после загрузки его наборов правил, сразу показывает свою группу на вкладке Directions и в списках целей; группа удалённого пресета сразу оттуда уходит, если её не используют ни правила, ни другие Направления.
- **Rules:** «Convert to user rule(s)» сохраняет, куда идёт трафик. При настройках по умолчанию правила, созданные из «Russia-only services», «Russian domains & IPs» и «Games», вели напрямую, мимо VPN, какую бы цель вы ни выбрали; из «Tg => ipv6» — часть правил. Если вы уже превращали такой пресет, проверьте цель его правил. Вопрос перед превращением теперь перечисляет, что не переносится, а у пресетов, которые правилами стать не могут, кнопки больше нет: Traffic Processing, FakeIP, Block HTTPS/SVCB records, Tailscale networks, Tunnel ingress и Tunnel routes.
- **Rules:** правило сохраняет цель, когда пресет, добавивший эту группу, выключен или удалён: группа остаётся вашим собственным Направлением. Раньше такое правило молча переходило на прямой выход. Если цель всё же пропала во время правки, об этом скажет вкладка Final.
- **Directions:** ваши правки группы пресета сохраняются, если выключить пресет и включить его снова; раньше они стирались. Если обновление программы изменило эту группу, пока пресет был выключен, прежние значения тоже останутся; **Reset** вернёт исходные.
- **Directions:** правка на вкладке **JSON** у группы пресета — удалённый ключ `options`, другой `type` — тоже сохраняется, если выключить и включить пресет; раньше она возвращалась из пресета. Пока пресет включён, на этой вкладке вместо всей группы — ссылка на него и ваши правки: поле, дописанное рядом с `ref`, заменяет поле пресета, поэтому `"options": {}` удаляет все его опции. Save с вкладки **JSON** больше не стирает отбор узлов у Направления из пресета или шаблона.
- **Directions:** отбор узлов, который вы очистили у группы пресета, остаётся очищенным, когда открываются настройки, сохранённые старой версией или взятые из бэкапа, а пресет включён. В бэкапе лаунчера, сделанном до v1.6.0, от такой группы есть только имя: её отбор берётся из пресета.
- **Directions:** **Preview** у Направления с сохранёнными правками показывает то, что сейчас в форме, а не сохранённый раньше отбор; у Направления с типом `urltest` нет пометки `[default]`: умолчания у этого типа не бывает. Другой `type`, заданный на вкладке **JSON**, остаётся, когда вы сохраняете Направление ещё раз, а опции, которых у нового типа нет, в конфиг не попадают, и ядро его принимает.
- Directions: поле **Default node** недоступно у Направления с типом `urltest`, у которого умолчания нет.
- **Configurator:** номера вроде «#2» в именах серверов верны сразу после включения или выключения пресета.
- **Directions:** Направление, выключенное в прежней версии, снова включается в списке; раньше оно выглядело включённым, а в конфиг не попадало.

#### Удалённые машины
- **Предупреждение о цепочке, не попавшей в конфиг,** называет причину из последней сборки для этого компьютера; раньше после сборки конфига машины там могла оказаться причина с этой машины.
- **После Save конфиг машины всегда собирается из сохранённого,** в том числе с серверами, которые принесло обновление подписки, пока окно было открыто. Правка, сделанная в это время, Save не срывает. Окно с путём к конфигу перечисляет то, что в конфиг не вошло: снятые правила, убранные detour.
- **Окно ⓘ машины перечисляет правила, не вошедшие в её конфиг** из-за цели, в том числе когда его собрал авто-деплой.
- **Наборы правил машины скачиваются до сборки её конфига.** Набор, который не скачался, загружается снова при следующем Save, а с включённым авто-деплоем — и раз в час; когда он скачался, правило само доезжает до машины.
- **Авто-деплой: новые серверы доезжают до машины,** даже если другая её подписка не отвечает или машина в тот момент была не готова; раньше они ждали следующего изменения.
- **Авто-деплой: конфиг, который отвергло ядро, на машину не отправляется.** Остаётся прежний, и уведомление так и говорит.
- **Сервер, который ядро отвергло при сборке конфига машины,** остаётся выключенным и после закрытия Конфигуратора; раньше его каждый раз проверяли и отвергали заново.
- **Конфиг машины, собранный без Конфигуратора** (авто-деплой, Debug API), не держит правило, нацеленное на узел подписки: оно пропускается, как на этом компьютере.
- **Повторное сопряжение машины не ломает рабочее подключение,** если попытка не удалась, программу закрыли или диск отказал на полпути: старые ключи остаются, пока не записаны новые.
- **Порядок машин, их ssh-адрес и галка авто-деплоя** не сбрасываются сами.
- **Копирование ссылок всего списка** берёт узлы подключённой машины, а не этого компьютера.
- **В списке файлов машины** не видно недокачанных наборов правил.

#### Серверы
- **WARP через другой сервер из бэкапа L×Box.** L×Box умеет открывать WARP через сервер в другой стране, чтобы сайты видели эту страну. Лаунчер хранит эту настройку и отдаёт её в своём бэкапе, но его ядро так пока не умеет, поэтому такой сервер в конфиг не попадает, а причину называет отчёт сборки. Без этой настройки он не включается: иначе сайты видели бы вашу собственную страну.
- **Профили OpenVPN.** Файл `.ovpn` или его текст, вставленный в поле добавления, становится сервером вместе с сертификатами, ключами и запасными серверами. Профиль без логина и пароля тоже добавляется: впишите их на вкладке **Settings** сервера. Если профиль здесь работать не может (TAP, ключ под паролем, XOR-обфускация, одноразовый код), программа говорит почему.
- **OpenVPN в Add server** и на вкладке **Settings** сервера: адрес, логин и пароль, сертификаты и ключи, tls-auth и tls-crypt, шифры, сжатие, MTU, запасные серверы. **Load .ovpn file…** заполняет форму из профиля.
- **Подписка может отдавать файл вместо списка:** профиль `.ovpn` или `.conf` WireGuard / AmneziaWG. Раньше обновление такого адреса кончалось ошибкой декодирования.
- **Сервер, который не удалось добавить из подписки,** показывает причину понятными словами и на языке программы — в списке, на **Overview** и на **Final**; раньше там стоял технический текст разбора, частью на русском даже в английском интерфейсе.
- **Файл `.conf` WireGuard или AmneziaWG без своего имени** даёт серверу имя файла — и в общем списке, и в папке; раньше сервер назывался адресом.
- **WARP MASQUE:** новый узел получает MTU 1300 вместо 1280 — при 1280 QUIC по IPv6 через WARP не поднимался. У уже добавленных узлов MTU не меняется.
- **WARP MASQUE на ядре 1.15:** **Copy server link** отдаёт ссылку такого сервера. Раньше для него ничего не копировалось, а при копировании нескольких серверов он молча пропускался.
- **OpenConnect:** кнопки правки сертификата находят сервер, который лежит в папке с префиксом имени; раньше они отвечали «node is not found in the saved configuration» или могли поправить сервер с тем же именем в другой папке.
- **Сервер без порта,** например OpenConnect, показывает в окне сведений только адрес, а не `адрес:0`.
- **Tailscale:** **Save choice** не записывает exit node в ваш сервер, если работающий узел с таким именем пришёл из подписки.
- **Серверы с одинаковыми именами:** если в конфиге второй из них назван «X #2», двойное копирование в Taildrop идёт через него, а Конфигуратор не предлагает целью правила сервер папки, чьё имя достанется другому узлу.
- **Список узлов не показывает узлы прежней группы,** если быстро переключить группу на медленной машине; если группу убрал Deploy, строка статуса, чипы фильтра и сортировка тоже переходят на новую группу.

#### Ссылки
- **Нажатие на ссылку добавляет подписку или сервер.** `lxbox://sub/…` и `lxbox://node/…` открывают лаунчер и показывают полный адрес подписки или список серверов; до кнопки **Add** ничего не добавляется и не скачивается. Те же ссылки можно вставить в поле **Add**. L×Box их тоже читает.
- **Какая программа открывает эти ссылки**, решает галка **Settings → Connection → Открывать ссылки lxbox:// в этой программе**. С установщиком Windows и на macOS она стоит. В портативной версии для Windows и на Linux снята: поставьте её, чтобы нажатие работало. Она создаёт `HKCU\Software\Classes\lxbox`, на Linux — файл `.desktop`; их удаляет снятая галка или **Remove all data…**, а удаление папки программы вручную не удаляет.
- **Ссылка на правила пишется как `lxbox://rules/…`.** Прежнюю запись, `lxbox://rules:…`, Chrome не открывал. Старые ссылки здесь работают. L×Box 2.26.6 и лаунчер 2.4.12 новую запись не читают: обновите их.

#### Окна и язык
- **Выпадающие списки показывают выбранное значение целиком** — в правилах импорта, на вкладке DNS, в выборе Направления, в сохранённых состояниях, окне службы, журнале ошибок и логах; раньше значение обрезалось до «…» рядом со свободным местом. Названия полей на вкладке Info сервера тоже больше не обрезаются.
- **Windows:** спецсимволы в имени сервера остаются в системном уведомлении обычным текстом и не могут запустить команду (исправление безопасности, действует и в сборке для Windows 7).
- **Колесо мыши прокручивает форму и над полями ввода** — в Add server, настройках сервера и подписки, Get WARP, DNS, Направлениях, пресетах, правилах импорта, машинах, окне службы, диагностике и настройках программы; раньше колесо застревало в поле. Многострочное поле листается само, только когда текст в него не помещается.
- **Программа не замирает, пока открыт системный выбор файла:** добавление серверов из файлов, экспорт и импорт бэкапа, загрузка сохранённого состояния, выбор файла набора правил, импорт машин.
- **Профайлер трафика не тормозит окна программы** на активном трафике.
- **Серверы, пущенные через `vpn ①` или `vpn ②`, остаются в конфиге.** Эти Направления предлагают `proxy-out`, а он берёт все серверы: сборка видела круг и выбрасывала все такие серверы, кроме первого. Теперь они только не предлагаются внутри `proxy-out`.
- **Конфигуратор не сохраняет круг:** если A пойдёт через B, а B уже идёт через A, он называет весь круг и ничего не меняет — для detour сервера и папки, цепочек, групп, опций Направления, галки включения, переноса в папку, вставленной записи и пресета. Раньше такая правка сохранялась, и серверы пропадали из конфига.
- **Закрытие окна логов** больше не может уронить программу.
- **Русский интерфейс:** профайлер трафика, ход обновления подписок, окна ошибок и несколько вопросов Конфигуратора переведены; раньше они были на английском.

#### Debug API
- **`/state/mixins`:** список, добавление, правка, удаление и порядок миксинов; `/state/mixins/preview` показывает, что миксин делает с конфигом.
- **Новые методы:** `/help?format=json` — полная справка с параметрами и классом каждого метода; `/logs`; `/proxies/switch`; `/assistant/check-url`, `/assistant/check-exit`, `/assistant/overview`. Проверки и сводка работают и для удалённых машин.
- **`/snapshots`:** сохранить настройки под именем и вернуться к ним; снимок живёт сутки.
- **Круг не сохраняется:** если после правки сервер A пойдёт через B, а B уже идёт через A, API ничего не записывает и называет все звенья круга; то же с цепочками, группами и Направлениями. Раньше такая правка сохранялась, и серверы пропадали из конфига.
- **Detour, который увёл бы мимо VPN, не сохраняется:** на цепочку, на выключенный сервер или такой, что в `proxy-out` не останется серверов. Раньше API его сохранял, и сервер подключался напрямую.
- **`/action/reconnect`** перезапускает ядро. `/action/start`, `/action/reconnect` и `/action/stop` берут `wait=1..60` и отвечают, когда VPN поднялся или остановлен, в обоих режимах. `/action/stop` теперь ждёт всегда, до 10 с, и отвечает `504`, если ядро не остановилось; раньше было `500`.
- **`/state` и `/proxies` всегда отвечают за ядро этого компьютера.** Раньше при открытой на **Remote** машине они показывали её серверы.
- **Группа пресета сохраняется,** пока на неё кто-то ведёт, и когда пресет выключен или удалён через API, — как в Конфигураторе. `PATCH /state/rules` теперь обновляет DNS и Направления пресетов, если добавляет, удаляет, включает или выключает пресет.
- **`POST /action/rebuild-config` собирает `config.json`, если файла нет.** Раньше ответ был «ok», а файл не появлялся.
- В классическом режиме `/action/start` и `/action/stop` ждут исхода и называют причину, если ядро не запустилось или не остановилось.
- Если ядро отвергло новый конфиг, ответ — `config_rebuilt: false` с причиной; раньше сообщалось об успехе.
- `POST /action/update-subs` отвечает ошибкой с причиной, если после обновления не собрался конфиг; раньше сообщалось об успехе. Ещё ответ говорит, сколько подписок обновилось, и называет те, что не обновились, с причиной.
- Параметры, например `wait`, можно прислать в адресе или в JSON-теле; раньше в теле они не учитывались. Неизвестное поле в теле — ошибка.
- При неверном порте окно ошибки появляется один раз, а не два.

### Техническое / Внутреннее
- **Конфиг собирается в одном месте.** Сохранение, запуск, вкладка Final и конфиг подключённой машины раньше готовили сборку по отдельности; теперь сборка у них общая, а сам конфиг остаётся прежним.
