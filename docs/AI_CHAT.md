# AI chat

**🌐 Language**: English | [Русский](AI_CHAT.ru.md)

What the AI chat of the launcher does, what leaves the computer, when and where it goes, and what the server keeps.

## What it is

The AI chat is an optional window. You write what does not work or what you want to set up; the assistant, a language
model on the L×Box chat server, looks at the state of the launcher and changes its settings. There are two ways to turn
it on:

- **a promo code** — one code works on one device: a phone with L×Box and a computer need a code each;
- **your own model** — your key of Google or another service, no promo code, see [Your own model](#your-own-model).

The chat may be turned off on the server, for everyone or only with an own model. Then the chat shows the message of the
server, the changes already made stay, and what was not accepted goes with your next message.

Open it with the **Chats** tab of the launcher or with **Chats** in the tray menu. While there is an answer
or a question you have not seen in any conversation, there is an orange dot on the tab, and the tray menu says **Chats ●**. The window may be closed at any time: the
conversations go on without it.

**Several conversations.** The list is on the left; in a narrow window it is a page of its own, the arrow leads to it.
**Ask AI** begins a new conversation, the previous one stays in the list and goes on: its answer comes to it, and its line
gets a dot. A card with a question waits in its own conversation. The settings are changed by one conversation at a time,
the others wait for their turn.

- The launcher keeps the 50 latest conversations; a new one pushes out the oldest, but not one that waits for an answer
  or for you.
- A conversation can only be read when its last message is more than 30 days old, when it was held with another promo
  code or key, or when the server no longer has it. **Start a new one** is under it.
- To finish one, click the tick in a circle over it or right-click its line: **Finish the conversation**. It stays in the
  list, marked "finished", and a new message opens it again. The rating **Good** finishes it too, and after 7 days of
  silence the server may do it.
- To compress a long one, click the arrows to a line over it or right-click its line: **Compress the conversation**. The
  assistant remembers the main things: your task, the settings and the changes made; it forgets the details of earlier
  messages and may ask again. On the screen the conversation stays whole, **Undo all** works. It may take more than a
  minute: you can open another conversation or close the window, and **Stop** drops it. The L×Box team can compress a
  conversation too, then the line **The conversation is compressed** appears in it.
- To delete one, open it and click the bin, or right-click its line. It disappears from this computer, the server counts it as
  finished, and the messages are kept there for up to 30 days after the last message.
- Keys, with Ctrl or, on a Mac, with Command: **N** — a new conversation, **PageUp** and **PageDown** — the previous and
  the next one, **Shift+Backspace** — delete.

**The L×Box chat.** The first line of the list, pinned; it cannot be deleted and is there without a promo code and an own
model too. It has the news of the launcher, and a person answers there, not an AI.

- The news come one by one: the first after 3 hours of work of the VPN, the next when the previous is read and the VPN has
  worked for 12 more hours or longer. After an update of the launcher the count begins again.
- To write, press **Write** and agree: the messages will go to the L×Box server. A message is up to 2000 characters. An AI
  checks it: it rewrites a rude one, and you see what was sent. Keys and passwords in it are not replaced with labels.
- The answer comes here, not at once, and the line gets a dot. When **Not sent** stands under a message, press
  **Try again**: there will not be a second one.
- When it says "Messages are not accepted right now", the news and the answers come as usual.
- **Stop the correspondence** is an icon in the top right corner and in the right-click menu of the line. No more answers
  come, the messages stay on this computer, and to write again you need to agree once more.
- Turning the AI chat off does not touch this one.

**The L×Box team may write first.** When we have found the cause of your trouble or released a fix, a message comes into
the same conversation: a card signed **L×Box team**, sometimes with a button. Only the orange dot tells about it, there are
no pop-up windows. A finished conversation stays finished until you write in it. If this computer has the conversation no
more, the message comes to the L×Box chat and says what conversation it is about. What you have read does not come again, and a deleted conversation does not come back by
itself.

To learn of messages, the launcher, while it runs or sits in the tray, asks the chat server by itself:

- there is a conversation that is not finished — 10 minutes after the last message, 30 minutes later, then about every
  2 hours;
- all conversations are finished, read only or deleted — once after the start and then once a day, but never sooner than
  in 2 hours. A request that did not get through is repeated once, 2 minutes after the VPN is connected.

The server may name other terms. To stop these requests altogether, turn the AI chat off in its settings and, if you have
written in the L×Box chat, stop the correspondence there too. The team's messages about earlier conversations will not
reach you after that, even if you turn the chat on again. While the correspondence in L×Box goes on, the access key stays,
and the answers come with the AI chat off too.

If the launcher itself is closed while the assistant is reading, the reading goes on when you open the chat window again,
and a line in the chat says so. Until you open it, what was read is not sent. It goes on by itself only if everything asked for
only reads and is allowed without a question; otherwise it waits for your answer on a card. Changes are never repeated.

The server executes nothing on the computer. It returns text and a list of calls to the launcher's own local API, and
the launcher decides which of them may run.

## What the assistant may do without asking

This is set with the gear in the chat window.

- **Bypass permissions** is on by default: the assistant reads and changes the settings by itself.
- With it off, six switches decide: **Read logs**, **Read configs**, **Change configuration**, **Send keys to new
  addresses**, **Send links from messages**, **Use the app API**. What is on is done without a question, about the rest the assistant asks with a card, and you may refuse.

Some actions always wait for your consent in a red block, whatever the permissions are:

- deleting anything;
- replacing the settings as a whole, for example importing a backup;
- stopping the VPN;
- changing a remote machine: its config, deploy, start and stop of its core;
- direct commands to the core and to its service, unpairing from the service;
- the settings of the Debug API.

**Send keys to new addresses** is off until you turn it on: a card is shown when a saved key would go to an address
where it is not used yet. With **Bypass permissions** on, this is not asked about.

**Send links from messages** is off too. When your message has a new link to a subscription, a server or a page, the
launcher asks before sending: **Send with it** or **Cut out**. The answer holds for this link until the end of the
conversation. The assistant does not see a link that was cut out, only `URL1`, but can add it to the launcher. With
**Always trust** in that question, with this switch or with **Bypass permissions** on, the link is sent whole without a
question. There is no question about a page on a public site and about a link the launcher already has.

Changes made together stand on one card, **Changes**. Deletions are a red block, **Deletion**, at their place among the
steps, with their own question. If you press **Cancel** there, what was done before it stays, the deletion and the steps
after it are not run.

For a folder or a subscription the block says how many servers go with it, for example **Folder “Work” and 12 servers in
it**. The launcher counts them itself; on a connected machine it does not.

A block with one deletion has a third button, **Disable**, when the thing is on and can be switched off: a rule, a
server, a folder, a subscription, a chain, an auto group, a Direction, a DNS server or a DNS rule. The launcher switches
it off instead of deleting it, and you can enable it again later.

You see everything the assistant did: a check is a line with the command and its result, a change is a card with a
status on every line. Click a line to see the body of the request and the answer, with the name of its owner in place of
a key. Of a long answer the first 20 lines are shown, **Copy all** copies the whole of it. The body of a request longer
than 200 lines is shown the same way, and so is a message longer than 100 lines, such as a pasted journal. The whole of
such a message is sent.

The text of the messages can be selected with the mouse and copied. **Quote** in the right-click menu or under an answer
puts the selected text into the message field; with nothing selected it puts the whole answer.

You can write while the assistant is at work. The actions that have begun are finished, what it has not come to is not
done, and it answers your message next.

**Stop** stands in place of **Send** while the assistant is at work or waits for your answer on a card and the message
field is empty. It stops at once: the request is dropped, its late answer is not shown, a waiting card is closed as by
**Cancel**, and the chat says **Stopped**. An action that has begun is finished, the next ones do not begin. What is done
stays, and **Undo all** brings it back. If the VPN was off half-way, the launcher turns it on again. The assistant learns
that it was stopped with your next message.

## Your own model

With your own model the requests to it go from this computer with your key. The key goes to the L×Box server only if you
turn on **Go through the L×Box server**; the conversation goes there in any case: the server writes the requests to the model, runs the assistant's tools and keeps the
conversation.

- **Service.** **Google** is filled in: the address and the models are there, only the key is needed, and **Get a key**
  tells how to make one. **Custom address** is any service with an API of the OpenAI format: OpenRouter, a proxy of your
  own, a model on your computer. The owner of that address sees your key and the conversation. If the address needs no
  key, leave the key empty.
- **How to turn it on.** In the chat window: **Connect your own model**. What you
  enter is saved by itself; the chat uses it after **Connect**. With a promo code already entered, the choice between the
  two is at the top of the chat settings, and the conversations stay.
- **The key belongs to its address.** Choose another service or enter another host, and the key field is empty. Come back,
  and its key is there again. A key is never sent to the address of another service.
- **Models.** Each level, **Low**, **Medium** and **High**, has a list of its own; **Low** needs at least one model, the
  others may be empty. When the address and the key are entered (without a key — the address alone), the launcher asks the service for its models. Choose from
  the list or type a name. The model needs a context window of at least 128K tokens and must be able to call functions.
  **Restore defaults** brings back the models of Google.
- **Go through the L×Box server** is off until you turn it on. With it on, the launcher passes the key to the L×Box server
  together with the message, and the server itself contacts the service. The setting is there for Google and, by the exact
  address, for OpenAI (`https://api.openai.com/v1`), OpenRouter (`https://openrouter.ai/api/v1`) and DeepSeek
  (`https://api.deepseek.com`); requests to other addresses always go from this computer. When the service refuses by
  country, the chat asks whether to turn it on: **Through the L×Box server** sends the same question again, **Not now**
  leaves **Try again** and **Enter promo code**.
- **Intelligence** is chosen in the chat, by the button with the chess piece; a level without models is not shown. The
  launcher asks the models in turn, from the chosen level down. The next one is
  asked when the one before it is over its limit, overloaded or silent; with a custom address, also when the service says
  that the model is not paid for or not allowed. A key that is not accepted and a lost connection
  stop the queue. Under an answer stands the name of the model that gave it, a refusal names the model that refused; a
  refusal by country also says by what way the request went.
- **Connect** asks every model that has not been checked yet, one request to each. Those that do not fit are named with the
  reason, and the button becomes **Connect anyway**.
- **It asks before every change.** Connecting your own model turns off **Bypass permissions** and **Change
  configuration** once. You can turn them on again.
- **Usage.** Under the conversation the launcher shows how many requests and tokens this chat has spent today; click the
  line for details. It counts them itself, those made by the L×Box server too; the numbers in your account with the service may differ.
- **Check connection** checks the L×Box server and every model you entered, one request to each, and says by what way each request went: through which server,
  **via VPN** when the core did not name it, **via Direct** when a routing rule leads past the VPN, **past the VPN**,
  **without VPN**, **via the proxy of the environment** or **through the L×Box server**. With **Enable TUN** on, the requests of the
  launcher go into the VPN by your routing rules. Without it the chat goes through the local proxy of the core
  (**Enable proxy-in**), by the same rules; when that is off too, past the VPN. A proxy set in the environment variables
  comes first. A model on this computer or in the home network is reached directly. When the L×Box server has no way
  through the proxy, the chat reaches it directly.

If only the service of your model stops answering after a change, the change stays: the launcher undoes changes by itself only when the
L×Box chat server is lost.

## Taking the changes back

- **Undo all.** Before the first change the launcher saves the settings and says so in the chat. The **Undo all** button
  at the bottom of the last card of changes returns them to that moment: servers, subscriptions, rules, DNS, chosen
  exits. What was deleted comes back too, the line under the button says so. What you changed yourself after it is undone too. The button goes ten minutes after you close the window of the chat, when
  another conversation changes the settings, and a day after the first change. Only the conversation that changed the settings last has it:
  going back further would erase what was done later.
- **Lost connection.** After its changes the launcher checks that the chat server still answers. If it answered before
  them and stopped after, the launcher waits about half a minute, puts the settings back by itself and tells you and the
  assistant. If you changed something yourself meanwhile, it asks first.
- **The VPN turned off half-way.** When a set of changes turns the VPN off and stops on an error before turning it on,
  the launcher turns it on again.

Starting the VPN may need a password when the launcher runs the core itself and not through the service. Then the
launcher does not start, stop or restart the VPN on its own: it says what to do.

Changes on other machines, cleared traffic records and direct commands to the service cannot be taken back. The red
block says so: **This cannot be undone.**

## Other machines

Another machine is a router or a server you manage from the launcher. The assistant can do the same there as on this
computer:

- check whether an address opens and which country an exit is in: the machine itself makes the request;
- see whether the machine answers, whether its core runs, which exits are selected;
- measure its nodes, read its settings and the log of its core, find the slow hop of a chain;
- change its settings, build its config and send it to the machine — each time with your consent in a red block.

It cannot record the traffic of another machine.

## What leaves the computer, and when

What the assistant takes, where it goes, who reads it and how long it is kept is in the [AI Policy](AI_POLICY.md).

| Moment | What is sent | To whom |
|---|---|---|
| The chat is not opened, or neither a code nor an own model is set up | The AI chat sends nothing | — |
| Every start of the launcher | A request for the news of the L×Box chat, without identifiers | GitHub |
| You press **Write** in the L×Box chat, before the consent | A question whether messages are accepted, without identifiers | L×Box server |
| You send a message in the L×Box chat | Its text as it is, the random token of this computer, the launcher version, the operating system, the language | L×Box server, then the model by Anthropic that checks the message |
| You have agreed and open the L×Box chat | A question whether messages are accepted, and the token; not more often than in 10 minutes | L×Box server |
| You stop the correspondence | The token and a request to send no more answers | L×Box server |
| You open the chat window | One request for the current address of the chat server, without identifiers | GitHub |
| You open the chat window after the launcher was closed in the middle of reading | What the assistant asked to read, if it is still allowed without a question; keys and passwords are replaced with labels, logs go as they are | The chat server, then the AI service |
| You press **Activate** | The promo code, a random token made by the launcher, the launcher version, the operating system, the language | Chat server |
| You press **Connect** for your own model, or **Check connection** with it before that | A random token made by the launcher, the launcher version, the operating system, the language. Not the key | Chat server |
| You entered an address and a key of your own model, or opened its page with a saved key | A request for the list of models, with your key in the header | The AI service you chose (Google or a custom address), from this computer |
| Your own model answers or is checked | The request written by the chat server: its instructions, the conversation and the data with labels in place of keys. With your key in the header | The AI service you chose (Google or a custom address), from this computer |
| The same with **Go through the L×Box server** on | Your key with every request of the conversation and of the check, the name of the service and its models. The request to the service is sent by the server | Chat server, then the AI service you chose |
| The AI service you chose answers | Its answer, with your key crossed out of it | Chat server |
| A new conversation begins | A note that it began, the chosen level and permissions | Chat server, then the AI service |
| You send a message | Its text, with keys and passwords replaced by labels | Chat server, then the AI service |
| With every request of a conversation, if **Read configs** is allowed | The list of other machines: internal id, the name you gave, the operating system. No addresses or keys | Chat server, then the AI service |
| The assistant asks for data, and this is allowed in the settings or you press **Send** | Only the kinds of data named in the chat | Chat server, then the AI service |
| The assistant makes a check or a change | The result of each command, with keys replaced by labels; logs as they are | Chat server, then the AI service |
| It checks a site, DNS, the owner of a domain or the time | The same as the [Diagnostics tools](../README.md#what-the-diagnostics-tools-send) send. With the VPN on, directly and to the DNS of the system past the VPN only when you ask to compare with the network without the VPN | The site, DNS servers, registries, time servers |
| Before and after a change on this computer | A check that the chat server and the relay answer, without identifiers | Chat server, relay |
| You press **Stop** | Nothing at once; a note about it goes with your next message | Chat server, then the AI service |
| You report an answer or rate the conversation | The number of the answer, or the rating: good or bad | Chat server |
| The AI chat is on or you have written in the L×Box chat, and the launcher runs: while there is a conversation that is not finished, after 10 minutes, 30 minutes, then about every 2 hours; when there is none, after the start and once a day | A request whether the L×Box team has written. It has only the access key, the random token of this computer, and the launcher version; no numbers or text of conversations | Chat server |
| You compress a conversation | The command to compress; the server has the conversation already. The summary is written by the AI service or, with your own model, by it: one request of your key | Chat server, then the AI service |
| You finish or delete a conversation, or a newer one pushes it out | The token, the number of the conversation and of its last step | Chat server |
| You turn the AI chat off | A request that frees the code | Chat server |

If the server does not open directly or does not accept a request from this connection, the same request goes through a relay on Google. It
passes the request to the chat server and stores nothing.

The relay also takes over when the server does not answer directly in 60 seconds; an action asked for in such a request
still runs once. Once an answer came through the relay, the conversation stays on it to the end, after a restart of the
launcher too; a new conversation tries the direct way again. If there is no answer in 150 seconds (240 with **Go through the L×Box server** on) by either way, the chat
says that there is no connection.

With your own model "then the AI service" in the table means the service you chose, reached from this computer with your
key or, with **Go through the L×Box server** on, by that server with your key. Requests to the model go only to the address of that service: for Google it is built into the launcher
(`generativelanguage.googleapis.com`), a custom address is entered by you. The address is never taken from the chat server
and never sent to it; with **Go through the L×Box server** on the server gets the name of the service and has the address itself. The key of one service is not sent to the address of another. To show the list of models, the launcher asks the service
for it with your key as soon as the address and the key are entered. The launcher does not follow a redirect with a key. An address that begins with `http://` works too, but then the key and the conversation go without
encryption; the page says so: **An http:// address: the key goes unencrypted**.

### Kinds of data

| Kind | What it contains |
|---|---|
| App settings | Servers with addresses, rules, subscriptions, Directions, DNS. For each server: is it on, is it in the last built config, and if not, why. Keys and passwords are cut out: labels stand in their place. A subscription link is hidden. It is sent open in two cases: the subscription is on a public site such as GitHub, or it has more than 500 servers: we take such a list for a public one. Links to public sites are sent whole, except a password and keys in them |
| Logs of the launcher and the core | As they are, except your keys of AI services, passwords in links and keys in the links the launcher knows or you sent. They may contain addresses of sites and servers |
| Computer | The operating system and its version, the processor architecture, launcher and core versions, how the core is started |
| Network | Network interfaces with addresses, default routes, DNS, whether the VPN is on. Of a public address on a network interface only the beginning is sent |

When the assistant checks which country an exit is in, the whole public address of that exit is in the result and is
sent. If the exit goes past the VPN, it is your own public address.

The list of programs installed on the computer is never sent.

### Keys and passwords

Before settings or a message leave, the launcher replaces every secret it knows with a label: passwords and private keys
of servers, subscription links that are not public, WARP accounts, the token of the Debug API, the keys of remote
machines and of the service, the token and the code of the chat itself, your keys of AI services. Those are cut out of
logs too. The table of labels stays on this computer. A
label turns back into the real value only inside a change that you or the chat settings have allowed.

In a link and in a WireGuard or AmneziaWG `.conf` only the key is cut out, the rest is seen by the assistant:

| What | What is sent |
|---|---|
| A link to a server | `vless://<label>@host:443?…&sni=…#name`: the keys are labels; the host, the port, the SNI and the name are seen |
| A link to a server with the host packed in base64 too (`vmess`, `tt`, `vpn`, some `ss`), or one the launcher cannot read | One label for the whole link |
| A WireGuard or AmneziaWG `.conf` | Labels in place of `PrivateKey`, `PresharedKey` and `HeaderProtectionKey`; the addresses and the other lines are seen |
| A subscription link | `https://host/<label>`: the site is seen, the path and the parameters are not. A subscription link is hidden. It is sent open in two cases: the subscription is on a public site such as GitHub, or it has more than 500 servers: we take such a list for a public one. Only a password before the host stays hidden in the link of such a big list |
| A new link in your message, to a page, a subscription or a server | Whole, with the key in it, if you chose to send it or allowed links; `URL1` in place of the whole link if you cut it out |
| A link to a public site, in a message or as a subscription: `github.com`, `raw.githubusercontent.com`, `*.github.io`, `gitlab.com`, `codeberg.org`, `bitbucket.org`, `*.wikipedia.org`, `t.me`, `4pda.to`, `youtube.com`, `youtu.be`, `play.google.com`, `f-droid.org`, with `www.` or `m.` too (not Gist) | The whole link; labels only in place of a password before the host, a key in the parameters (`token`, `api_key`, `signature` and the like) and another link inside that is not public. The parameters of Telegram links (`t.me`, `tg://`) are not cut out |

On a card a key goes by the name of its owner: **Liberty VPN, key 1** for the servers of a subscription, the name of
the server for a server of your own.

Two things are not protected this way:

- **logs** leave as they are, except your keys of AI services, passwords in links and keys in the links the launcher knows or you sent;
- a password typed in a message as plain words is not recognized.

## What is kept on the computer

The `ai_chat` folder in the launcher's data folder holds the token, the promo code, your keys of AI services with their addresses and models, the
usage of the day, the chat settings and the 50 latest conversations; the answers of the launcher to the assistant's commands are kept in full only for the conversation on the screen. In the
conversation itself and in the answers labels stand in place of keys; the table of labels with the real values is in the
same file as the conversation: without it the launcher could not go on with it after a restart. The table stays on this
computer and is not sent to the server. A key or a UUID the assistant made is kept there too, as long as the conversation is. These files are not part of backups. The numbers of the L×Box team's messages you were shown stay in the settings of the chat after a conversation is deleted, so that what you have read does not come again. A conversation is erased when you delete it or when newer ones push it out; all of them — when you turn the chat off. The news and the messages of the L×Box chat lie there too, in files of their own, and stay then; the token stays if you have written in that chat. Your keys of AI services are only in the settings of the chat, not in the saved
conversation. **Delete the key** erases the key of the service on the page, connected or not; turning the chat off erases all of them.

The saved settings lie in the `snapshots` folder next to it, with the keys, like the settings themselves. They never leave
the computer. The launcher deletes them itself when there is nothing to take back any more, at the latest after a day.

## What the server keeps

- Conversations, for 30 days: messages, the summary if the conversation was compressed, settings with labels in place of keys, logs as they were sent. The developer
  may read them to improve the assistant. The assistant's short notes about them are kept for the same time.
- Reported answers with their questions, for 30 days.
- Messages in the L×Box chat and the answers to them, for 30 days. When the AI has rewritten a message, the server does not have the original text.
- For each promo code: when it was activated and last used, how many messages it sent and how much of its limit is
  spent.
- Your keys of AI services are not kept there. The service you chose for your own model keeps requests and answers
  by its own rules.
- The AI service keeps requests and answers for up to 30 days under its own rules.

Deleting a conversation and turning the chat off erase it on the computer only; on the server it stays until its term.

**ID** in the chat settings (`LX-XXXX-XXXX`) is a number by which the developer can find your conversations. Send it if
something went wrong. **Save conversation** saves the open conversation as a text file.

## For those who want to check

The launcher talks to the server by the same protocol as L×Box:
[AI chat: how it talks to the server](https://github.com/Leadaxe/LxBox/blob/main/docs/AI_CHAT_PROTOCOL.md). The commands
available to the assistant are described in the [Debug API reference](API.md).
