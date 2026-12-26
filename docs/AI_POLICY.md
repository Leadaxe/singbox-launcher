# AI Policy

**Application:** singbox-launcher (Windows, macOS, Linux)
**Last updated:** 26 December 2026

> Русская версия: [AI_POLICY.ru.md](AI_POLICY.ru.md)

## Summary

* AI works in the launcher only in the AI chat. Until you connect it, the chat
  sends no messages and none of your data.
* Next to it is the L×Box chat, with news and with a person who answers. It works
  without the AI chat too and sends something only after your consent, see
  [Messages to L×Box](#messages-to-lbox).
* There are two ways to connect it: a promo code or your own key, **BYOK**
  (Bring Your Own Key).
* Either way the conversation goes through the L×Box chat server. Your own key
  stays on the computer and is sent only to the service you chose: to Google or to
  the address you entered yourself. If you turn on **Go through the L×Box
  server**, the key passes through the L×Box server too.
* The assistant changes settings within what you allowed. The changes to the
  settings of this computer can be brought back with **Undo all**; changes on
  connected machines cannot.
* AI makes mistakes. Check what matters and report wrong answers with the flag
  under the answer.

What the launcher sends outside the AI chat is described in the
[security model](SECURITY_MODEL.md#93-what-the-launcher-sends).

## Where AI is used

The AI chat (the **Chats** tab of the launcher or the same item in the
tray menu) is an optional assistant that helps to set up the launcher and find
problems. How to use it is described in the [guide to the AI chat](AI_CHAT.md).

## Two ways to connect

| | Promo code | Your own key, BYOK (Bring Your Own Key) |
|---|---|---|
| Who prepares the answer | An AI service on the developer's behalf | A model of the service you chose, under your key |
| Whose terms | L×Box | The rules of the service you chose and this policy |
| Limits and payment | The limit of the promo code | Your limit or bill at the service you chose |
| Where the key is | There is no key | On the computer; with **Go through the L×Box server** it passes through the L×Box server |
| Through the L×Box chat server | Yes | Yes |

### Your own key (BYOK)

Who contacts the service you chose, the computer or the L×Box server, is decided by
the **Go through the L×Box server** checkbox on the page of your own model. It is
off by default.

**The checkbox is off.** The L×Box chat server prepares the request, and the
launcher itself sends it to the service, from the computer and under your key. The
key does not get to the L×Box server.

```
Computer ── message ────────────► L×Box server
Computer ◄─ prepared request ──── L×Box server
Computer ── request and key ────► Service
Computer ◄─ model's reply ─────── Service
Computer ── model's reply ──────► L×Box server
Computer ◄─ assistant's answer ── L×Box server
```

**The checkbox is on.** The launcher passes the key to the L×Box server together with
the message, and the server itself contacts the service. The checkbox is for when
the service does not answer from your country.

```
Computer ── message and key ────► L×Box server
              L×Box server ── request and key ─► Service
              L×Box server ◄─ model's reply ──── Service
Computer ◄─ assistant's answer ── L×Box server
```

The server contacts only the services on its fixed list. There is no such checkbox
for an address you entered yourself, unless it is the address of a known service:
OpenAI, OpenRouter or DeepSeek. Requests to other addresses always go from the
computer.

If the service refuses because of the country and the checkbox is off, the chat
offers to turn it on. It is never turned on without your consent.

The key does not get to the log, the conversation file or a backup of the settings.
Deleting the key or turning off the chat erases it from the computer.

The key of one service is not sent to the address of another. To show the list of
models, the launcher asks the service for it with your key as soon as the address and
the key are entered.

If you entered your own address, its owner receives your key, your messages and the
data the assistant has read. How they are kept and used is up to that owner.

Use the key by the rules of the service you chose. For Google these are the
[terms of the Gemini API](https://ai.google.dev/gemini-api/terms).

## What the assistant may take

To solve your request, the assistant may take any information available to the
launcher — with your permission, and nothing the launcher itself has no access
to. You give the permission when you activate the chat; the gear and the lock in
the chat narrow it at any time: what is not allowed there, the assistant asks for
on a card, and you can refuse.

Usually it takes:

* launcher settings: servers with their addresses, rules, subscriptions,
  Directions, DNS;
* logs of the launcher and the core, as they are — they may contain addresses of
  sites and servers;
* the state of the launcher: whether the VPN is on, chosen exits, results of
  checks (a site, a server, an exit);
* traffic records, if they are being made: addresses and the programs that opened
  them. The assistant can start the recording itself;
* the operating system and its version, processor architecture, language, versions
  of the launcher and the core, how the core is started, folders of the launcher —
  their paths may contain your user name on the computer;
* the network: interfaces with their addresses, default routes, DNS. Of the
  computer's public address only the beginning is taken here. A check of an exit
  returns the full address sites see through it; for a direct connection that is
  your own address.

The launcher does not make or send a list of the programs installed on the
computer.

Your messages, the version and language of the launcher, the operating system and
a random number by which the chat server recognises the computer are sent with
every request of a conversation: the chat cannot work without them. The promo code itself is sent
once, when you activate it. While reading the settings is allowed, the list of
connected machines goes with every request too: the names you gave them and their
operating systems.

### Connected machines

A connected machine is a router or a server you manage from the launcher. There
the assistant can read:

* the address of the machine, its settings and its config;
* the log of its core, current connections and DNS queries;
* processor load, memory, disks and network interfaces with their full addresses;
* the list of devices in its local network, with names and addresses.

The permissions in the chat settings apply to these data too.

### What is cut out

In settings and configs the launcher replaces keys and passwords with labels
before sending; the addresses of servers and of subscription sites stay visible.

A subscription link is hidden. It is sent open in two cases: the subscription is on a public site such as GitHub, or it has more than 500 servers: we take such a list for a public one. A name and a password in the address itself are cut out even then.

Links to public sites — GitHub,
Wikipedia, Telegram and the like — are sent whole, only a password and a key in them
are cut out. The table of labels stays on
the computer. Nothing is cut out of the logs except your keys of AI services,
passwords in links and keys in the links the launcher knows or you sent. A password
typed as plain text in a message may not be recognised — do not write passwords in
the chat.

If your message has a new link to a subscription, a server or a page, the launcher
asks before sending: send with it or cut it out. The assistant does not see a link
that was cut out, but can add it to the launcher. A link goes without asking if you
turned on **Always trust** or **Bypass permissions**. The keys and the hidden
subscription links the launcher already has are replaced with labels in any case.

## Where the data goes

* **The L×Box chat server** — always. The launcher and the L×Box mobile app use
  the same server.
  While the chat is on and the launcher runs, it asks this server by itself whether
  the L×Box team has written to you. While there is a conversation that is not
  finished: 10 minutes after the last message, 30 minutes later, then about every
  2 hours. When all of them are finished or deleted: after the start of the launcher
  and once a day, but never sooner than in 2 hours. The request has only the access
  key, the random number of this computer, and the launcher version. Turning the AI chat off stops these requests altogether; if you have written in the L×Box chat, stop the correspondence there too. When you finish or delete a conversation,
  its number and the number of its last step are sent too.
* **An AI service** — with a promo code: it prepares the answer on the
  developer's behalf.
* **Google or the owner of the address you entered** — with your own key: a request with your messages and the data the
  assistant took. It is sent by the computer, or by the L×Box chat server when
  **Go through the L×Box server** is on.
* **A relay on Google** — when the chat server does not open directly, does not
  answer in time or cannot take a request from this connection. The relay passes
  the request to the chat server and stores nothing.
* **GitHub** — when you open the chat, the launcher asks for the current address
  of the server, and at every start, together with the check for a new version, it
  downloads the news of the L×Box chat. There is nothing about you in these requests.
* **The site, DNS servers, domain registries, time servers** — when the assistant makes
  a check from Diagnostics: the name of the site, the domain or the IP in question, or
  a request for the time. [What each check sends and to whom](../README.md#what-the-diagnostics-tools-send).

What exactly is sent and at what moment is listed in the
[guide to the AI chat](AI_CHAT.md#what-leaves-the-computer-and-when). The exchange
with the server is described in
[AI_CHAT_PROTOCOL.md](https://github.com/Leadaxe/LxBox/blob/develop/docs/AI_CHAT_PROTOCOL.md).

The chat may be turned off on the server, for everyone or only with an own key.
Then the chat shows the message of the server, and the changes already made stay.
What the server did not accept goes with your next message.

## Messages to L×Box

If you write to us in the “L×Box” chat, the text of your message, the app version, the
system, the language and a random device number are kept on the L×Box server for 30
days. Before it is sent, an AI model by Anthropic checks the message: it rewrites
rudeness and swearing, and you see what was sent. The original text is then not kept. A
person replies. No name, email or phone number is needed.

Before your consent the chat sends nothing to the server, and the news come from
GitHub. Keys and passwords in these messages are not replaced with labels: a person sees
them. To stop the answers, press **Stop the correspondence** at the top of the chat.

## What the assistant does on the computer

* By default it reads and changes the settings by itself. After you connect your
  own key it asks before every change until you allow otherwise. The gear in the
  chat changes this.
* Whatever the permissions are, it asks before deleting anything, replacing the
  settings as a whole, stopping the VPN, and changing the settings or the core of a
  connected machine.
* Every action is visible in the chat: what was called and what came of it.
* **Undo all** returns the settings of this computer to how they were before the
  first change: servers, subscriptions, rules, DNS, chosen exits. What you changed
  yourself after that moment is undone too. Only the conversation that changed the
  settings last has the button. It goes 10 minutes after you close the chat window
  and a day after the first change.
* Changes on connected machines, cleared traffic records and direct commands to
  the core service cannot be brought back. The card says so in advance: **This
  cannot be undone.**
* If the connection to the chat server is lost after changes, the launcher may
  return the settings by itself.
* **Stop** — in place of the **Send** button — stops the assistant: the action in
  progress is finished, the next ones do not start. What is done stays.

## AI makes mistakes

The answer is prepared by a model and may be wrong, incomplete or outdated. Check
whatever important things depend on, and do not make decisions on its word alone.

Mark a wrong or unacceptable answer with the flag under it: the report goes to the
developer together with that answer and your question.

## Who reads it and how long it is kept

The developer can read the conversations to find faults and improve the assistant.
The promo code links your conversations with each other, and the developer knows
whom the code was given to. For each promo code the server also keeps when it was
activated and last used, how many messages it sent and how much of its limit is
spent. With your own key the same record is made for the computer and is erased after
90 days without use.

| Where | What | How long |
|---|---|---|
| L×Box chat server | The conversation and your rating | 30 days after the last message |
| L×Box chat server | Answers you reported, with their questions | 30 days after the report |
| L×Box chat server | Short notes about past conversations of this computer | 30 days, as the conversations themselves |
| Computer | The 50 latest conversations | Until you delete the conversation or turn off the chat, or a newer one pushes it out |
| L×Box server | The messages in the L×Box chat and the answers to them | 30 days |
| Computer | The messages in the L×Box chat | Until you delete the data of the launcher; turning off the AI chat does not touch them |
| Computer | The settings saved for **Undo all** | Up to a day; if the launcher is closed then, until its next start |
| AI service (promo code) | Requests and answers | Up to 30 days, longer if a request breaks its rules |
| The service you chose (your own key) | Requests and answers | By the rules of the service you chose |

On another computer or after the chat is turned off the assistant does not remember
past conversations.

### Files on the computer

The files of the chat are in the `bin/ai_chat` folder of the launcher's data folder:
the promo code, your own key, the chat settings and the 50 latest conversations with
their tables of labels, that is, with the keys the labels stand for. The keys the assistant made are there too. On macOS and
Linux only your user can open them.

The settings saved for **Undo all** are next to it, in `bin/snapshots`. They hold
the keys of your servers, like the settings of the launcher, and have the same
access rights. These files are not sent anywhere. Neither folder gets into a backup
of the settings.

## What you control

* **The gear in the chat** — what the assistant takes and changes without asking.
* **Compress a conversation** — the arrows to a line over it. The AI service or your
  own model makes a summary of the conversation the chat server already has, and the
  assistant reads it from then on. No new data leaves the computer, and the earlier
  messages stay on the server for the same term.
* **Finish a conversation** — the tick in a circle over it. When all are finished,
  the launcher rarely asks the server about new messages: after the start and once a
  day. A new message opens the conversation again.
* **Delete a conversation** — the bin over it. It disappears from this computer; on
  the server it is kept for up to 30 days after the last message.
* **Delete the key** — erases from the computer the key of the service on the screen.
  If that is the connected one and there is no promo code, the chat turns off too.
* **Turn off AI chat** — turns off the chat, stops all its requests and removes all conversations and all saved
  keys from the computer. The L×Box chat stays. The access key of this computer is erased
  too, and the L×Box team's messages about earlier conversations will not reach you after
  that, even if you turn the chat on again. If you have written in the L×Box chat, the key
  stays: the answers come by it, and the AI chat turned on again uses the same one. It needs a connection to the chat server; without it the
  chat stays on. What was already sent stays on the server until its 30 days are
  over.
* **Stop the correspondence** — in the L×Box chat. No more answers will come, the
  messages stay on this computer. The access key is erased if the AI chat is off. To
  write again, you need to agree once more.
* **Have it deleted earlier** — write to the [contact](#contact) and give your ID
  in the chat, it is in the chat settings.

The launcher collects no usage statistics.

## Changes

Material changes to this policy will be published in this file; its history is
visible in the repository's commit log.

## Contact

Questions about this policy: [leadaxe@gmail.com](mailto:leadaxe@gmail.com)
Issues: <https://github.com/Leadaxe/singbox-launcher/issues>
