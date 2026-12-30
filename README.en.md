# gkill, a lifelogging app

[日本語](README.md) | English

**Jot down memos, places you were, money you spent, your mood, photos and more as they happen, and look back on them later.**

If you just keep recording as you go, you will probably be able to picture that day again.
Record the little nothings too, then look back on them in three months, a year, three years.
You can also have an AI read the records you have built up, and ask it to summarize or analyze them.

**[See the introduction, videos, samples and manual on the web](https://mt3hr.github.io/gkill/en/)**

![The Life Log View screen, showing photos, expenses, a map and a calendar from a trip](documents/resources/gkill_sample_view.png)

The screen and the manual are available in seven languages: Japanese, English, Chinese, Korean, Spanish, French and German.
The screenshot above shows the sample data, which is in Japanese.

## Try it, and install it

### Videos

Three short videos show how to install gkill and how to use it.

| Video | What it shows | English | Japanese |
|---|---|---|---|
| 1. Setup | Downloading, installing and opening gkill. Also how to open the sample data | [English](documents/video/gkill_intro_1_setup.en.mp4) | [日本語](documents/video/gkill_intro_1_setup.ja.mp4) |
| 2. Features | Narrowing down the trip in the sample data by status, place and period, and looking back on it with totals, a calendar and a map | [English](documents/video/gkill_intro_2_features.en.mp4) | [日本語](documents/video/gkill_intro_2_features.ja.mp4) |
| 3. Connecting an AI | Asking about your own records from an AI app such as Claude Desktop | [English](documents/video/gkill_intro_3_ai.en.mp4) | [日本語](documents/video/gkill_intro_3_ai.ja.mp4) |

Narration: the English voice is `en_GB-alba-medium` of [Piper](https://github.com/OHF-Voice/piper1-gpl) (trained on the Alba speech corpus (University of Edinburgh) and Hi-Fi TTS (NVIDIA), [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)). The Japanese voice is VOICEVOX:春日部つむぎ.

### How to install

Open "[Download and install](#install)" below for the steps.

- **Just trying it (Windows)**: unpack the sample data and start it. You can see what gkill looks like full of records before you add your own
- **Windows**: use the installer. You do not need administrator rights
- **Android**: install the APK, or run one command in Termux
- **Watches, Linux and others**: there are APKs for Wear OS, and zip files of the server version

## What is in the sample data

The screenshot above shows a trip of five days and four nights in August 2025, which comes with the sample data.

The first memo is a plan written five months before the trip.
The task board lists the steps of the trip, such as meeting up, checking in and checking opening hours.
On the day, those turned into time entries, memos and expenses.

The Aggregation View can show things like total spending, total time asleep and awake, how your mood changed, and the time spent at each place and with each person.
You can also show your GPS track on a map.

## What you can record

| Type of record | What it is for |
| --------------- | ----------------------------------------------------------- |
| 📝 Text memo | A plain text memo |
| ⌚ Time entry | What you were doing, from when to when (your status) |
| ⭐️ Mood | How you feel right now, on a 10-point scale |
| 🔢 Numeric value | The number of sit-ups you did, your weight and so on |
| 💰️ Expense | Money going out and coming in |
| 🔗 Bookmark | A note of a website |
| ✅️ Task | A lightweight to-do (you can also turn an existing record into a task) |
| 📁 File | Images, videos and other files (you can browse inside ZIP files; Markdown files are shown formatted, including Mermaid diagrams) |
| 📋️ Clipboard | Paste what is on the clipboard and save it |
| 📍 Location | Import GPS logs (GPX files) and show them on a map |
| 🌀 Git commit | Automatically collects the commit history of your local Git repositories |

| Other helpers | What it is for |
| -------------- | --------------------------------------------------------------------------------- |
| 🏷️ Tags | Organize your records and make them easier to find |
| ✍ Text | Add a note to a record to make it easier to find |
| 📊 Aggregation | Totals and averages of numbers, expenses, counts, mood and so on (customizable, with trend graphs over time) |
| 🌕️ Related information | Other records from around the same time (customizable) |
| 🔎 Meaning search | Find records and photos that are close in content even when the words differ (needs some preparation first) |
| ⏺️ Templates | Put memos you write often on buttons. Register the coffee you always have, and record a cup in the fewest possible steps! |
| 📤 Export HTML | Save the current search results as a single HTML file that opens without gkill, and hand it to someone |

Record in small pieces as things happen, with the + button at the bottom right or the Notepad syntax.
If you register the records you make often as template buttons, each one takes only a tap or two.

### Dig things up by what you were doing

gkill can use your time entries to search by "status", that is, by what you were doing at the time.
You can dig up things like "the photos from when I was at karaoke in Tokyo with friend A".
You can even get "my average mood while I am at work".

Besides looking through your records in order of time,
you can pull out the photos, expenses and memos from "the hours I was at that place" all at once.

### Dig things up from a vague memory

It is fine if you cannot remember what you wrote.
Search with a phrase like "around when I was preparing for the trip", and records with similar content come up even if they do not contain the same words.
You can look for photos with "city lights at night", or search inside PDF and Word files.
From a record that catches your eye, "Similarity search" lets you follow similar memos and photos from years ago.

All of this is computed on the computer that runs gkill, so your records are not sent anywhere.
(You need to install a model and prepare the data first. To see how, open "[Download and install](#install)" and look for "Finding records that are close in meaning". It works best with records written in Japanese.)

## Let an AI read your records

You can give the records you have built up to an AI and ask it to summarize or analyze them.

For example:

- **Have it summarize "me, last week"**: sleep, steps, the days you went out, the money you spent. Let it write the story of your week from your records
- **Your conversations with AI become records too**: plugins bring in your chat history from ChatGPT, Claude.ai, Claude Code, Codex, Gemini and Antigravity, and list it with your other records. You can dig up "which AI did I ask about that, and what did I ask?"
- **See changes in your health and habits**: bring in steps and sleep from Fitbit and Health Connect, VRChat logs and more, and see them side by side

What asking an AI might look like (an illustration):

> **You**: What kind of week did I have last week?
> **AI**: You slept 10 hours a night on average, and went to bed about an hour earlier than the week before. You walked 20000 steps a day on average, and went out on three days. ...

There are two ways to do this. You can download the data for analysis and attach it to a chat,
or connect the AI to gkill's read / write servers through **MCP** (a way for AI assistants to connect to outside data).
With MCP, the AI searches your records directly to answer you.

<details>
<summary>Before you start</summary>

Record whatever you want to record in gkill.
And if I may be greedy: please build a far better lifelogging app and release it into the world. I will be waiting.
(gkill runs on its own. Your records are never sent anywhere without your knowledge.)

</details>

<a id="install"></a>

<details>
<summary>Download and install</summary>

[Download gkill](https://github.com/mt3hr/gkill/releases/latest)

In the file names below, replace `<version>` with the latest number shown on the release page (for example `1.1.15`).
The Windows and Linux (x86-64) versions need a CPU that supports the AVX2 instructions (most PCs made after about 2013 do). gkill does not start on a CPU without them.

### ⭐️ Try gkill (sample data)
There is sample data for Windows that shows gkill in use.
Download and unpack "gkill_sample_data_&lt;version&gt;.zip", then run LAUNCH_GKILL_SAMPLE_DATA.bat. Your browser opens and shows the sample records without asking you to log in.
The [user document](documents/gkill_user_document.pdf) (PDF, in Japanese) shows examples of how gkill is used.

### 💻️ Windows
**With the installer**
1. Download "gkill_setup_&lt;version&gt;.exe" from Assets and run it (no administrator rights needed)
2. Choose "Quick install" to create an account that you can use from this PC without a password (if you already have an account, for example from the zip version, no new one is created and gkill keeps using it)
3. When it finishes, gkill opens in your browser. From then on it starts automatically when you sign in to Windows

**With the zip file**
1. Download "windows_amd64_gkill_server_&lt;version&gt;.zip" from Assets
2. Unpack it and run "gkill_server.exe"
3. Open the URL it shows (http://localhost:9999 at first) in your browser. If you want gkill in its own window, install it as an app from the browser

The first start can take a while.

**If you were using the desktop version (gkill.exe)**
gkill.exe has been discontinued. You can move to the installer or gkill_server.exe with the same data.
1. If you have unsaved text in the Notepad, save it, then close gkill.exe (unsaved text and the search conditions of your columns are not carried over to the browser)
2. With the installer, choose "Quick install" (it keeps using your current account; if you choose "Custom" and enter a different user ID, you get an empty account). With gkill_server.exe from the zip file, run `gkill_server migrate` before you start it (gkill.exe did this automatically at every start)
3. In place of the separate window, install gkill as an app from your browser
4. You can delete the old gkill.exe, and `gkill/lib/base_directory` in your home folder (window parts that gkill.exe used), yourself

### 📱 Android
1. Download "gkill_&lt;version&gt;.apk" from Assets
2. Install it
3. Start it from the home screen

The first time it starts, it asks you to allow "All files access".

### 📱 Android (Termux)
Instead of the APK, you can run gkill inside [Termux](https://f-droid.org/packages/com.termux/) (the F-Droid version). This one line both installs and updates it.
```sh
curl -fsSL https://raw.githubusercontent.com/mt3hr/gkill/main/src/installer/termux/gkill_termux_setup.sh | bash
```
1. It downloads the latest version and checks it against the published hashes (SHA256SUMS)
2. It asks for access to storage, because your records are kept in shared storage (`/storage/emulated/0/gkill`)
3. It starts gkill and opens it in your browser. The first time, the account registration screen appears. With Chrome's "Add to Home screen" you can use it like an app

- Start it with `gkill-start` and stop it with `gkill-stop`
- To update, just run the same line again (it stops the running gkill, replaces it, and migrates the data at the next start; if you already have the latest version, it only starts gkill). `gkill-start` tells you when there is a new version
- It starts automatically when your phone starts (install [Termux:Boot](https://f-droid.org/packages/com.termux.boot/) from F-Droid and open it once). If you do not want this, run the line with `| bash -s -- --no-boot`
- It keeps its data in the same place as the APK version, so you can use the same records. **Do not run it at the same time as the APK version**
- To keep the data somewhere else, use `| bash -s -- --home <absolute path>`. `--no-boot` and `--home` are remembered for later updates

### ⌚ Wear OS (Pixel Watch and others)
You can make records from your watch with the Notepad syntax. Install both the phone app and the watch app.
1. Download "gkill_wear_companion_&lt;version&gt;.apk" (phone) and "gkill_wear_watch_&lt;version&gt;.apk" (watch) from Assets
2. Install each of them
3. In the phone app, set the address of your gkill server and your account

### Other systems and advanced use

#### 😎 Running your own server
1. Download "&lt;platform&gt;_gkill_server_&lt;version&gt;.zip" for your system (windows_amd64 / linux_amd64 / linux_arm64 / linux_arm / android_arm / android_arm64 are available; there is no macOS version)
2. Unpack it wherever you like and run "gkill_server"
3. Open [http://localhost:9999](http://localhost:9999)
4. Install it from your browser (PWA)

If there is no zip file for your system, [build it yourself](./documents/reverse/dev-setup.md) (in Japanese).

#### 🎞️ Video thumbnails and conversion (ffmpeg)
gkill uses ffmpeg for video thumbnails, for converting videos that browsers cannot play, and for thumbnails of photos from iPhones and similar devices (HEIC). It does not come with gkill, so install it with this command. You can leave gkill running.
```sh
gkill_server install_tools ffmpeg
```
With the Windows installer, just select it on the "Extra tools" page. To add it later, run the installer again and choose "Add or remove extra tools".

The command downloads ffmpeg from its distributor ([GyanD/codexffmpeg](https://github.com/GyanD/codexffmpeg) for Windows, [ffmpeg.martin-riedl.de](https://ffmpeg.martin-riedl.de) for Linux), checks the hash, and puts it in `gkill/tools` in your home folder. In Termux it runs `pkg install ffmpeg` instead. If ffmpeg is already installed, gkill uses that. It does not work on Linux versions older than Ubuntu 22.04 or Debian 12, so install it there with `sudo apt install ffmpeg`.

If you run `gkill_server install_tools` without a name, it installs everything gkill can use (ffmpeg; vips, which makes thumbnails of large photos faster; and the meaning search models for text and for images; about 1.3 GB in total on Windows). Anything that cannot be used on your system is skipped, with the reason shown.

#### 💡 Finding records that are close in meaning (meaning search)
You can find records with similar content even when they do not contain the same words. Everything is computed on the device that runs gkill, and your records are not sent anywhere. You do not need a GPU (a fast GPU is used automatically if you have one, only when preparing a lot of data for searching). It is made for records written in Japanese.
```sh
gkill_server install_tools semantic
gkill_server generate_semantic_cache all
```
The first command downloads the model (a few hundred MB) from [cl-nagoya/ruri-v3-70m on Hugging Face](https://huggingface.co/cl-nagoya/ruri-v3-70m). The second prepares the data for searching (run it while gkill is running). After that, reload the screen, and you can choose "Meaning" under "Keyword" in the search conditions. When you have added records, run the second command again (it only processes the new ones).

With the Windows installer, you can select "Meaning search model" on the "Extra tools" page. If you also select "Prepare the data for meaning search every day", the second command runs automatically.

#### 🔌 Plugins
Plugins bring in records left outside gkill and show them in the same list. These come with gkill:

- Chat history from ChatGPT / Claude.ai / Claude Code / Codex / Gemini / Antigravity
- VRChat logs (the worlds you were in, the people in the same room and so on)
- Fitbit / Health Connect (steps, sleep, weight and so on)
- The X (Twitter) data archive (posts, Grok chats, DMs and more)
- Google location history
- Commit logs of archived Git repositories

You set up plugins from the Account Management screen (only the administrator can open it).

</details>

<details>
<summary>Starting gkill for the first time</summary>

The first time you start gkill, the account registration screen appears.
The administrator account (admin) is created automatically when the server starts for the first time.
On this screen, set the user ID and password of the account you will normally use, and the administrator password.
When registration is complete, you are taken to the login page.
After you log in, you can start recording with the + button at the bottom right.
The "?" button at the top right of each screen opens the help.

</details>

<details>
<summary>Updating</summary>

A new version converts (migrates) your record data to the form it uses before it starts. Before migrating, it copies your settings data to `gkill/backups` in your home folder. Older versions cannot open data that has been migrated.

- **Installer**: run the new "gkill_setup_&lt;version&gt;.exe" and choose "Update" (the data is migrated automatically)
- **Android**: install the new APK and start it (the data is migrated automatically when it starts)
- **Termux**: run the same line as for setup again (it stops, replaces, migrates and starts gkill automatically; it does not go back to an older version)
- **gkill_server**: stop the server, run `gkill_server migrate`, then start it. If you start it without migrating, it shows the command to run and does not start

For details, see "データの移行" (data migration) in the [operations guide](documents/reverse/operations-guide.md) (in Japanese).

</details>

<details>
<summary>Running gkill safely</summary>

Once you start building up records, please read these first.

- **Backup and recovery**: the steps are in the "バックアップ・リストア" (backup and restore) chapter of the [operations guide](documents/reverse/operations-guide.md) (in Japanese). It covers two ways, taking a snapshot and stopping the server, and how to check that a restore worked.
- **Communication with the outside**: gkill communicates with the outside only to show maps, to fetch the page when you add a bookmark, for MCP connections you set up yourself, to deliver notifications if you set them up (Web Push), and to download ffmpeg, vips and the meaning search models when you run `install_tools`. The contents of your records are never sent out without your knowledge.
- **Connecting phones and watches**: to connect the Wear OS companion app to a server other than the local one (localhost), HTTPS is required (plain HTTP is refused when you save the settings, because your credentials could leak).
- **Reporting vulnerabilities**: see [SECURITY.md](SECURITY.md). Please do not write them in a public issue.

</details>

## Contributing

Bug fixes and feature proposals are welcome as pull requests. See the [development setup document](documents/reverse/dev-setup.md) (in Japanese) for how to set up a development environment.

<details>
<summary>Documents</summary>

Apart from the help and the tutorial, the documents are in Japanese.

| Document | For | Contents |
| --------------------------------- | ---------------- | ------------------------- |
| Help in the app (the "?" button at the top right of each screen; [read it on the web](https://mt3hr.github.io/gkill/manual/en/getting-started.html)) | Everyone | How to install gkill and use each screen |
| Tutorial in the app | Everyone | A step-by-step guide |
| [User document (PDF)](documents/gkill_user_document.pdf) | Everyone | Explanation of the features |
| [Requirements and design (Excel)](documents/gkill_develop_document.xlsx) | Developers | Requirements and design |
| [Design documents written from the code](documents/reverse/README.md) | Developers | Architecture, design and API |
| [Implementation guide](src/README.md) | Developers | How to find your way around the source, and how to build it |
| [Rules for AI agents (AGENTS.md)](AGENTS.md) | AI coding agents | Common rules, and a table of what to read before touching each part |

</details>

<details>
<summary>License</summary>

gkill is released under the MIT License. See [LICENSE](LICENSE) for details.
The licenses of the packages gkill depends on are listed in [LICENSES_DEPENDENCE](LICENSES_DEPENDENCE).

</details>
