<p align="center"><img src="docs/img/hero.svg" alt="WorkLens. Review Odoo PRs and develop Odoo tasks. Claude helps, inside a sandbox. You decide what goes to GitHub." width="100%"></p>

<p align="center">
<a href="https://github.com/jipr-odoo/WorkLens/releases/latest/download/worklens_amd64.deb"><img src="docs/img/btn-install.svg" alt="Install: download the .deb file" height="42"></a>
<a href="https://github.com/jipr-odoo/WorkLens/releases/latest"><img src="docs/img/btn-release.svg" alt="Latest release" height="42"></a>
<a href="#2-reviews"><img src="docs/img/btn-review.svg" alt="Review a PR" height="42"></a>
<a href="#3-development"><img src="docs/img/btn-task.svg" alt="Develop a task" height="42"></a>
</p>

<p align="center"><b>Install</b> downloads the newest <code>.deb</code> file for Ubuntu 24.04 or newer. Then follow <a href="#install-on-ubuntu">these steps</a>, or use the <a href="#manual-setup">manual setup</a>.</p>

<p align="center">
<a href="#skills"><img src="docs/img/card-skills.svg" alt="Your own skills: Claude reviews and codes the way you do it" width="270"></a>
<a href="#security"><img src="docs/img/card-sandbox.svg" alt="Safe sandbox: Claude cannot commit, push or read your other files" width="270"></a>
<a href="#github-access"><img src="docs/img/card-write.svg" alt="You post, you push: WorkLens only reads GitHub" width="270"></a>
<a href="#points-to-remember"><img src="docs/img/card-tree.svg" alt="A folder for each PR: your own checkouts stay as they are" width="270"></a>
<a href="#server-and-outputs"><img src="docs/img/card-odoo.svg" alt="Run Odoo with it: a server and a database for every review and task" width="270"></a>
<a href="#runbot"><img src="docs/img/card-runbot.svg" alt="Runbot in the app: see the builds and get told when one fails" width="270"></a>
</p>

## See it work

### Review a PR

![Review a PR: paste a link, let Claude review it, fill the comments, run Odoo](docs/review.gif)

### Develop a task

![Develop a task: answer questions, approve the plan, check the changes, commit, answer reviewers](docs/development.gif)

<p align="center"><sub>Both recordings use sample data, with stand-ins for GitHub, Claude and Odoo.</sub></p>

## Find your way

<table>
<tr>
<th align="left" width="33%"><a href="#1-general">1. General</a></th>
<th align="left" width="33%"><a href="#2-reviews">2. Reviews</a></th>
<th align="left" width="33%"><a href="#3-development">3. Development</a></th>
</tr>
<tr>
<td valign="top">

- [Points to remember](#points-to-remember)
- [Install](#install-on-ubuntu)
- [Manual setup](#manual-setup)
- [First setup](#first-setup)
- [Chrome extension](#chrome-extension)
- [Updates](#updates)
- [Skills](#skills)
- [Runbot](#runbot)
- [Repositories](#repositories)
- [Terminals](#terminals)
- [Security](#security)
- [Tech stack](#tech-stack)
- [How it is made](#how-it-is-made)
- [Build and test](#build-and-test)
- [Problems](#problems)
- [License](#license)

</td>
<td valign="top">

- [Use it](#review-a-pr-1)
- [The flow](#flow-of-a-review)
- [New code from the developer](#when-the-developer-pushes-again)
- [Earlier findings](#findings-of-earlier-reviews)
- [Rebase](#rebase-a-review)
- [Server and outputs](#server-and-outputs)
- [Remove](#remove-a-review)

</td>
<td valign="top">

- [Use it](#work-on-a-task)
- [The flow](#flow-of-a-task)
- [Branch names](#branch-names)
- [Commits](#commits)
- [Fetch and rebase](#fetch-and-rebase)
- [Tests, self review and server](#tests-self-review-and-server)
- [PR comments](#comments-from-reviewers)
- [Delete](#delete-a-task)

</td>
</tr>
</table>

<img src="docs/img/part-general.svg" alt="Set it up once: install, settings, skills and security" width="100%">

# 1. General

## Points to remember

> [!IMPORTANT]
> - **You decide what goes to GitHub.** WorkLens only reads from GitHub. You submit review comments and push branches yourself.
> - **Your own checkouts are not changed.** Every review and task works in its own folder under `~/odoo/worktrees`.
> - **No branch without your permission.** In Development, WorkLens asks before it creates one.
> - **Claude writes code only after you approve the plan**, and it cannot commit or push.
> - **Starting a server or tests runs the code as you**, outside the sandbox. Do that only for code you trust.
> - **Git hooks do not run** on commits made by WorkLens, because code in the checkout could change them. If your repository formats code in a hook, run the formatter yourself.
> - **Load the Chrome extension once on each computer**, and keep Developer mode on.
> - **Do not share `~/.local/share/worklens`.** It has your GitHub token and the extension's key. This project folder has neither.
> - **Deleting is final.** Removing a review or task also removes its databases and files. In Development, a branch with commits stays.

## Install on Ubuntu

For Ubuntu 24.04 or newer, on a 64-bit Intel or AMD computer.

### 1. Install WorkLens

[**Download worklens_amd64.deb**](https://github.com/jipr-odoo/WorkLens/releases/latest/download/worklens_amd64.deb), then double-click it, or run:

```bash
sudo apt install ~/Downloads/worklens_amd64.deb
```

Ubuntu also installs the packages that WorkLens needs. It may say that the file comes from a third party, because WorkLens is not in Ubuntu's own store. If Ubuntu blocks the [sandbox](#security) that Claude runs in, the package turns on Ubuntu's own rule for `bwrap`. That rule is for every program that uses `bwrap`.

### 2. Install Claude Code

```bash
curl -fsSL https://claude.ai/install.sh | bash
```

If you are not signed in yet, Claude asks you in the WorkLens terminal the first time. You also need Google Chrome.

### 3. Prepare your Odoo folder

WorkLens expects this layout. You can choose another folder in Settings.

```text
~/odoo/
├── community/      clone of odoo/odoo
├── enterprise/     clone of odoo/enterprise
├── upgrade/        clone of odoo/upgrade
└── .venv/          Python with Odoo's requirements
```

- **GitHub:** code is downloaded over SSH, so your SSH key must be added to GitHub. Check it with `ssh -T git@github.com`.
- **PostgreSQL:** your Linux user must be able to create databases. On a new installation: `sudo -u postgres createuser -d $USER`.

### 4. Start it

Open WorkLens from the apps menu, or run `worklens`. Then do the [first setup](#first-setup).

## Manual setup

To build WorkLens yourself, or to change its code. Use this **or** the `.deb` file, not both.

<details>
<summary>Show the steps</summary>

**1. Install the system packages**

```bash
sudo apt update
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev \
  git bubblewrap apparmor-profiles xclip libnotify-bin postgresql
```

**2. Allow the sandbox.** Ubuntu 24.04 blocks `bwrap` until you turn on its rule:

```bash
sudo ln -sf /usr/share/apparmor/extra-profiles/bwrap-userns-restrict /etc/apparmor.d/
sudo apparmor_parser -r /etc/apparmor.d/bwrap-userns-restrict
```

**3. Install Go 1.26 or newer.** The Go in Ubuntu 24.04 is too old. Use the snap, or the download from <https://go.dev/dl/>:

```bash
sudo snap install go --classic
```

**4. Install Claude Code and prepare your Odoo folder**, as in steps 2 and 3 [above](#2-install-claude-code).

**5. Build and install WorkLens**

```bash
git clone https://github.com/jipr-odoo/WorkLens.git worklens
cd worklens
git checkout "$(git tag --sort=-v:refname | head -1)"   # the latest release
./build.sh
```

Use `git clone`, not the zip file of a release: WorkLens needs the git folder to update itself. The `worklens` command and the apps menu entry point to this folder, so run `./build.sh` again if you move it. If the command is not found, log out and in again.

</details>

## Uninstall

<details>
<summary>Show the steps</summary>

First remove your reviews and tasks in the app. That cleans up their worktrees and branches. Then:

```bash
sudo apt remove worklens           # installed with the .deb file

# or, after a manual setup
rm ~/.local/bin/worklens ~/.local/share/applications/worklens.desktop
rm ~/.local/share/icons/hicolor/256x256/apps/worklens.png
```

Your settings and results stay in `~/.local/share/worklens`. Delete that folder too if you do not need them.

</details>

## First setup

1. **Connect GitHub:** Settings > Connections. This is needed for enterprise and upgrade PR details and for earlier comments. You make a **read-only** token on GitHub's page (the form is filled in for you) and paste it. The odoo organization may have to approve it before it can read enterprise and upgrade.
2. **Load the Chrome extension**, once on each computer: see [Chrome extension](#chrome-extension). Without it, every finding opens a new tab and you paste the comment yourself.
3. **Choose your editor:** Settings > General lists the editors found on this computer, and you can enter another command. VS Code is the default. **Open editor** in a review or task uses it. Under Settings > Development you can set an ending for branch names, such as your initials.
4. **Check Runbot:** it is on by default. Change it under Settings > Connections.

Drag Reviews, Development and Skills in the top bar to change their order. Settings is always last.

## Chrome extension

The extension fills your comments into the PR page. It also fills your replies to reviewers. It never submits anything.

### What happens by itself

You do not create any files or keys. Each time WorkLens starts, it:

1. writes the extension's files to `~/.local/share/worklens/chrome-extension`;
2. writes `config.js` there, with the secret key that lets the extension talk to WorkLens. The key is random, is made at the first start, and is different on each computer.

After an update of WorkLens, the extension loads its new version by itself.

### Load it in Chrome

Do this once on each computer, and once in each Chrome profile you review with. Start WorkLens at least once before.

1. Open `chrome://extensions` in Chrome.
2. Turn on **Developer mode** at the top right. Leave it on, because the extension stops working without it.
3. Press **Load unpacked** at the top left.
4. Press **Ctrl+L**, paste the path and press Enter. The folder is hidden, so it is not in the list. **Settings > Connections** in WorkLens has a button that copies the full path:

   ```text
   /home/YOUR_USER/.local/share/worklens/chrome-extension
   ```

5. Check that **WorkLens comment filler** is in the list, and that Settings in WorkLens says **Connected**.
6. Reload PR tabs that were already open.

### How the extension works

<details>
<summary>Show how it works</summary>

1. You press **Fill comments on PR**. WorkLens keeps the comments ready and opens the PR in Chrome.
2. The extension asks WorkLens at `127.0.0.1:47615` whether there is something for this PR, and sends its key.
3. It finds each line, opens the comment box and types your text. You check it and submit it.

It runs on GitHub PR pages, talks only to WorkLens on your own computer, and does not use your GitHub token.

</details>

### If the extension does not work

<details>
<summary>Show the answers</summary>

| Problem | What to do |
| --- | --- |
| Settings says Not connected | Check that Chrome is open, and that Developer mode and the extension are on. Then press the round reload arrow on the extension |
| "Manifest file is missing" | Another folder was chosen. Copy the path in Settings and load it again |
| WorkLens asks you to reload the extension | Press the round reload arrow on it, then fill the comments again |
| It works in one Chrome profile only | Load it in the other profile too |
| You deleted `~/.local/share/worklens` | Start WorkLens, then load the extension again |

Do not share the `chrome-extension` folder from your data folder or put it on GitHub, because it has your key in it. The `extension/` folder in this project has no key.

</details>

## Updates

WorkLens looks for a new [release](https://github.com/jipr-odoo/WorkLens/releases) when it starts and once a day.

| New version | What you see |
| --- | --- |
| Big, such as `2.0.0` | An **Update** button in the top bar, and a short message |
| Small, such as `1.0.1` or `1.1.0` | Only a short message. Later you find it in Settings, under `<jipr/>` at the bottom right |

**Update now** installs the release and asks before it restarts. Your reviews, tasks and settings stay.

- **Installed with the `.deb` file:** it downloads and checks the new file, and Ubuntu asks for your password.
- **Manual setup:** it builds the release on your computer. If you changed files in the WorkLens folder, it shows the commands instead.

Installed before version 1.0.0? Run `git pull` and `./build.sh` in the WorkLens folder once.

### Make a release

<details>
<summary>Show the steps</summary>

Change `VERSION`, commit, and push a tag with the same number. The text of the tag is what people see:

```bash
git tag -a v1.1.0 -m "- First new thing
- Second new thing"
git push origin main v1.1.0
```

GitHub then tests it, builds the `.deb` file and makes the release. If it does not, press **Run workflow** under Actions > Release and enter the tag.

</details>

## Skills

WorkLens uses the skills that are already on your computer. They are not part of this project. It looks in `~/.claude/skills`, `~/odoo/.claude/skills`, and the `skills` folder of `community` and other git checkouts in your Odoo folder.

- **Code review:** your own skill whose name ends with `review` is selected first, otherwise `odoo-review`. You can choose others for each review.
- **Skills that use other skills:** ticking one also ticks those it uses. You can untick any of them.
- **Outputs tab:** you choose the skill. One whose name ends with `review-ui` is selected first, with the servers turned on.
- **Development:** choose the skills for coding in the Task tab, and those for checking your own code in the Self review tab. Set the defaults for new reviews and tasks in Skills > **Edit**.

On the Skills page you can add a skill, also one that Claude writes from your description, edit it, or delete your own.

## Runbot

WorkLens reads build results from Runbot's public API and shows them on reviews and tasks. It sends only branch names and PR numbers.

| Icon | Meaning |
| --- | --- |
| Green | All builds passed |
| Red | A build failed with a new error |
| Yellow | Still testing, or only known errors |
| Grey | No builds for the code you have |

Under Settings > Connections you set the address, how often it checks, and the notifications. An empty address turns it off. In the Runbot tab of a review or task you can pause the checks or mute the notifications for one branch.

## Repositories

Community, enterprise and upgrade are always there. Add others, such as `odoo/documentation`, under Settings > Reviews, from the New review window, or with **Add repository** in the row of repositories on a review. There, a PR link also adds that PR to the open review. **Add PR** in the menu of a repository without a PR does the same. WorkLens uses the folder in your Odoo folder when it exists, and otherwise downloads it there. An added repository is checked out only in reviews that have a PR in it. If it contains Odoo modules, the server can load them too. Removing it from the list keeps its folder.

## Terminals

| To do | Press |
| --- | --- |
| Paste | **Ctrl+V**, **Ctrl+Shift+V** or **Shift+Insert** |
| Copy the selected text | **Ctrl+C**, **Ctrl+Shift+C** or **Ctrl+Insert** |
| Stop a program | **Ctrl+C** with nothing selected |
| All of these with the mouse | Right-click |

Choose a virtual env for new terminals, and the address of your work tasks for **Open task**, under Settings > General.

To select text while a program such as Claude uses the mouse itself, hold **Shift** and drag.

## Security

Claude runs inside a `bwrap` sandbox. If the sandbox does not work on your computer, WorkLens warns you and shows how to fix it. You can still run Claude without it, but then **Claude can reach all your files**, and only its own questions protect them.

```mermaid
flowchart LR
  subgraph box["bwrap sandbox"]
    C["Claude Code"]
    H["worklens-box<br/>local ports"]
    C --> H
  end
  RO["Code and skills"] -->|"read only"| C
  C -->|"can write"| OUT["Results folder"]
  C -->|"can write after you approve the plan"| TASK["Code of a development task"]
  H -->|"socket"| G["Gateway in WorkLens"]
  G -->|"allowed"| A["Claude's servers"]
  G -.->|"Reviews only"| L["The Odoo server of this review<br/>and browser tool downloads"]
  G --x X["Everything else"]
```

**How the sandbox is set up**

- Claude can read the PR code and your skills, and uses your Claude login.
- It is not given your SSH keys, GitHub login, databases, screen or other files. A review can use its own Odoo server while that runs.
- It can write only its results, its login, its cache and this review's conversation. In a development task it can also change the task's code after you approve the plan, but never the git data, so it cannot commit or push.
- A PR cannot replace the shared skills that review it.

**Not in the sandbox:** the server terminal and the repository terminals. Starting the server runs the PR's code as you, so only do that for code you trust.

**The app itself:** its web page needs a secret that changes at every start, and requests from other websites are refused.

### GitHub access

- A fine-grained token with *Pull requests: read-only* is safest, and the Connect button prepares one. Any other GitHub token works too.
- If a token has write access, WorkLens shows a warning and does not use that access: `internal/github` refuses every request that is not reading. For fine-grained tokens, GitHub does not tell apps whether they can write.
- It is saved in `~/.local/share/worklens/github-token`, which only your user can read.
- The repository terminals are your own terminals, with your SSH key. What you type there, such as `git push`, is not limited.

### What it changes on your computer

<details>
<summary>Show the list</summary>

| Where | What |
| --- | --- |
| `~/odoo/worktrees/<review or task>/` | The worktrees |
| Your repositories' git data | Branches `worklens/<review>`, references `refs/worklens/`, and the branch of a task after you agree |
| `~/.local/share/worklens/` | Settings, results, updated skill copies, Chrome extension |
| `~/.claude/skills/` | Only skills that you add |
| PostgreSQL | One database per started server, named `review_...` or `dev_...` by default |

WorkLens deletes a database only if it created it. Git frees the space of downloaded commits later, in its own clean up.

</details>

## Tech stack

| Part | Technology | Why |
| --- | --- | --- |
| Main program | Go | One program file, and good at running many tools at once |
| Desktop window | Wails 3, GTK 4, WebKitGTK 6 | A native Ubuntu window without shipping a browser |
| Interface | HTML, CSS and plain JavaScript | No framework and no build step |
| Terminal | xterm.js, WebSocket, `creack/pty` | Real terminals inside the app |
| Live updates | Server-Sent Events | The screen changes as soon as something happens |
| Code | git worktrees | Several PRs side by side, without touching your checkouts |
| GitHub | Read-only API requests for data, SSH for code | Nothing can be changed on GitHub |
| Reviews and coding | Claude Code with your skills | The same as in your normal terminal |
| Sandbox | Bubblewrap (`bwrap`) and a small Go gateway | Limits what Claude can see and reach |
| Build results | Runbot public API | Needs no key, read only |
| Odoo server | Your Odoo Python and PostgreSQL | Runs the code locally |
| Filling comments | Chrome extension (Manifest V3) | Types the comment on the PR, never submits it |
| Saved data | One JSON file | No database needed for the app itself |

## How it is made

<details>
<summary>Show the parts</summary>

WorkLens is one Go program. It runs a small web server that only your computer can reach (`127.0.0.1:47615`), and its window shows that page.

```mermaid
flowchart LR
  subgraph window["Desktop window: Wails and WebKitGTK"]
    UI["Interface<br/>frontend/js, xterm.js"]
  end
  subgraph go["WorkLens program: Go"]
    API["Web layer and actions<br/>web.go, actions.go"]
    GIT["Worktrees and diff<br/>review.go, git.go, diff.go"]
    GH["GitHub<br/>github.go"]
    CL["Claude and sandbox<br/>claude*.go, internal/gate"]
    TERM["Terminals<br/>term.go"]
    SK["Skills<br/>skills.go"]
    OD["Odoo servers<br/>odoo.go"]
    DEV["Development tasks<br/>dev_*.go"]
    RB["Build results<br/>runbot.go"]
    ST["Saved data<br/>store.go"]
  end
  UI -->|"actions"| API
  API -->|"live updates"| UI
  UI <-->|"WebSocket"| TERM
  API --> GIT & GH & CL & SK & OD & DEV & RB & ST
  DEV --> GIT & CL & OD
  CL --> TERM
  GIT -->|"SSH"| REPO[("GitHub code")]
  GH -->|"internal/github, read only"| APIGH["GitHub API"]
  RB -->|"read only"| BOT["Runbot API"]
  CL --> BOX["bwrap with Claude Code"]
  OD --> PG[("PostgreSQL")]
  ST --> JSON[("state.json")]
  EXT["Chrome extension"] -->|"asks for the comment"| API
```

```text
worklens/
├── main.go, window*.go   start the app and open the window
├── internal/
│   ├── app/              the program (see below)
│   ├── github/           the only way to GitHub's API, and it can only read
│   └── gate/             the sandbox's network gateway: only listed hosts
├── box/                  small helper that runs inside the sandbox
├── frontend/
│   ├── js/core/          server connection, drawing, popups, terminal, top bar
│   ├── js/shared/        Runbot, server tab, skills and editor, for both pages
│   ├── js/reviews/       the Reviews page
│   ├── js/development/   the Development page
│   ├── js/settings/      the Settings page
│   └── css/, vendor/     styles, and xterm.js with the fonts
├── extension/            Chrome extension
├── packaging/            makes the .deb file
├── docs/                 recordings and pictures for this page
└── assets/               icon
```

Files in `internal/app`, by the start of their name:

| File | What it does |
| --- | --- |
| `app.go`, `making.go`, `progress.go`, `run.go`, `store.go` | Running jobs and the timer, the card of a new review or task, what is still going on, starting other programs, saved data |
| `web.go`, `web_state.go` | Web layer for our own window only, and what the page reads |
| `actions.go`, `actions_app.go`, `settings.go` | What the buttons do: for a review, and for the whole app |
| `git.go`, `diff.go`, `repos.go` | Git helpers, diff and the list of repositories, for reviews and tasks |
| `review.go`, `review_*.go` | Reviews: checkout, new commits, rebase, closed PRs, deleting |
| `dev_task.go`, `dev_actions.go` | Tasks: creating, attached files, buttons |
| `dev_git.go`, `dev_claude.go`, `dev_tests.go`, `dev_pr.go` | Tasks: commits and branches, plan and coding, Odoo tests, comments of reviewers |
| `claude.go`, `claude_start.go`, `claude_sandbox.go`, `claude_results.go` | Start Claude, what it needs before that, its sandbox, and reading what it wrote |
| `term.go`, `venv.go`, `odoo.go`, `odoo_term.go` | Terminals and their virtual env, Odoo servers and databases, the server terminal |
| `skills.go`, `skill_new.go`, `skill_uses.go` | Finding, updating and editing skills; new ones written by Claude, and deleting |
| `github.go`, `runbot.go`, `task_link.go` | PR details, sign-in and comments, build results, and the link of the work task |
| `update.go`, `update_deb.go` | New versions of WorkLens, from git or as a `.deb` file |
| `extension.go`, `editor.go`, `desktop.go`, `outputs.go` | Chrome extension, your editor, notifications and clipboard, files made by skills |

</details>

## Build and test

```bash
./build.sh                                  # build and install
go build -tags headless -o /tmp/worklens .  # version without a window
/tmp/worklens --headless --data /tmp/wl --port 47999
```

The last command prints an address that you can open in Chrome. It keeps its own settings in `/tmp/wl`, but still uses your real `~/odoo` until you change the folder in Settings. The interface files are built into the program, so build again after changing them.

### What has been tested

<details>
<summary>Show the list</summary>

| Status | Parts |
| --- | --- |
| Works | Interface with sample data, copy, paste and right-click in a terminal of the real window, refusing writes to GitHub, deleting a database, checkout and diff of a real PR, removing a review |
| Works on a sample | An update to a new version, a Claude review in the sandbox, filling a comment on a test page, the server terminal, comments of reviewers with replies on a test page, and the whole Development page and Runbot tab, with small sample repositories and stand-ins for Claude, Odoo and Runbot |
| Not tested yet | A complete Odoo server start, connecting with a real GitHub token, earlier comments of a real PR, fetch, rebase, a skill with the two servers, the extension on the real GitHub page, also for replies, and whether the sandbox blocks everything it should. For Development: a task with the real Claude, the tests of a real Odoo module, and pasting a picture in the real window |

Automatic tests check that nothing except reading can reach GitHub, that WorkLens never pushes, that the sandbox reaches only the listed hosts, and the git actions of a task. Run them with `go test -tags headless ./...` after `./build.sh`.

</details>

## Problems

<details>
<summary>Show the answers</summary>

| Message or problem | What to do |
| --- | --- |
| `Go was not found` or missing GTK packages | Repeat steps 1 and 3 of the [manual setup](#manual-setup) |
| Settings says GitHub cannot be reached | Check your internet connection. Your token is still saved |
| GitHub's hourly limit is used up | Connect GitHub in Settings, or enter the target branch yourself |
| Could not download from GitHub | Check your SSH key with `ssh -T git@github.com` |
| The sandbox does not work | Do steps 1 and 2 of the [manual setup](#manual-setup), then press **Try again** |
| Claude asks to trust the folder | Answer it in the Terminal tab |
| The server does not start | Read the messages in the terminal of the Server tab, and check that the target branch is right |
| No notification after a push | Choose an interval in Settings > Reviews |
| A chosen branch is not found in New task | Check its name, and that it is on this computer or on your GitHub fork |
| Runbot shows a grey icon | Push the branch first, then press **Check now** in the Runbot tab |
| **Fetch and rebase** or **Commit** is disabled | Claude is still working. Wait, or stop it in the Terminal tab |
| The editor does not open | Choose another one under Settings > General, and press **Try it** |

</details>

## License

[MIT](LICENSE), by Jitendra Prajapat (jipr). The terminal library and the fonts in `frontend/vendor` have their own licenses, which are next to them.

<img src="docs/img/part-reviews.svg" alt="Look closer at a PR: from a link to checked comments" width="100%">

# 2. Reviews

For checking the PRs of other developers.

## Review a PR

1. **Create it:** press **New review** and paste a PR link or number. For a change in several repositories, add each PR.
2. **Run the review:** Claude opens in the Terminal tab, and its results appear in **Findings**.
3. **Check earlier comments:** Claude looks at whether they are solved.
4. **Try it:** start Odoo with the PR in the **Server** tab, read the whole diff in **Files changed**, or press **More**, then **Open editor**, to see the code in your editor.
5. **Send your comments:** press **Fill comments on PR** to choose several, or **Open line on PR** for one. The comments are filled in on GitHub, and you submit them yourself. WorkLens cannot post anything.

Repositories without a PR are checked out at the matching version, so Claude can read the whole code. Upgrade always uses `master`.

## Flow of a review

```mermaid
sequenceDiagram
  actor You
  participant App as WorkLens
  participant Git as GitHub
  participant Claude as Claude in bwrap
  participant Chrome
  You->>App: Paste a PR link
  App->>Git: Read the branch, base and title
  App->>Git: Download the PR and its base over SSH
  App->>App: Create the worktrees
  You->>App: Run review
  App->>Claude: Start with the review skill and the PR numbers
  Claude->>Claude: Read the code and use the skills
  Claude-->>App: findings.json
  App-->>You: Show the findings
  You->>App: Edit one, then Open line on PR
  App->>Chrome: Open the PR at that line
  Chrome->>App: Extension asks for the comment
  App-->>Chrome: Comment text, given once
  You->>Chrome: Check it and submit it yourself
```

## When the developer pushes again

WorkLens only compares commit numbers. Your worktree does not change until you fetch. By default it checks only when you press **Check now**. In Settings you can let it check by itself, for PRs and for Runbot.

```mermaid
flowchart TD
  T["Check now, or the time you set"] --> Q{"Is the PR's last commit new?"}
  Q -->|"No"| T
  Q -->|"Yes"| D["Download it to a hidden git reference"]
  D --> K{"What changed?"}
  K -->|"New commits"| N["Banner and Ubuntu notification"]
  K -->|"Branch rewritten"| N
  K -->|"Only rebased"| R["Quiet note, no code changes"]
  N --> F["You press Fetch and check again"]
  F --> U["Worktree moves to the new code"]
  U --> C["Earlier comments are loaded again"]
  C --> V["Claude checks those whose code changed"]
```

If a worktree has uncommitted changes, the update stops instead of overwriting them.

## Findings of earlier reviews

When you run a review again, the older findings stay. Claude checks which ones are solved, and shows why. Findings that you dismissed or posted are kept too.

## Rebase a review

**Conflicts** on a repository means that the PR does not merge cleanly with its target branch. Open its menu to see the files and lines, before you rebase anything.


Each PR is rebased on its own base branch, only in its worktree, and is never pushed. On a conflict, WorkLens lists the files and lets you solve it in the terminal or cancel. Findings keep the line numbers of the original PR commit, so they still match GitHub.

## Server and outputs

The Server tab creates a database (new with demo data, empty, or a copy), installs the changed modules and starts Odoo on a free port.

The server runs in a normal terminal. **Start server** types the command there for you. Stop it with **Ctrl+C** or **Stop server**. The up arrow brings the command back, so you can change it and run it again. WorkLens also notices a server that you start there by hand.

In the Outputs tab you can run any skill. A skill can use the server from the Server tab while it runs. With **Start two Odoo servers to compare**, it also gets one with the base branch. Pictures, GIFs, videos, notes and other files that the skill makes appear in that tab.

You can delete a database and its filestore in the Server tab, and one or all files in the Outputs tab.

## Remove a review

This deletes everything made for it: worktrees, outputs, findings, Claude conversations and private Git references, and its databases unless you untick them. When a PR is closed or merged, the review shows a message that offers to remove it. WorkLens looks for this when it starts, with **Check now**, and during its regular checks.

<img src="docs/img/part-development.svg" alt="Build it with Claude: from an idea to a green build" width="100%">

# 3. Development

For building your own tasks, from the text of the task to commits that are ready to push.

## Work on a task

1. **Task:** press **New task** and paste a task, spec or bug report, with screenshots and files. You can also continue a branch you already have. Every repository is checked out on the target branch in the task's own folder.
2. **Plan:** Claude reads the code, asks its questions and makes a plan. Approve it, or ask for a new one.
3. **Changes:** you see what Claude and you changed, in every repository. Click a line to tell Claude what to change there, open the file in your editor, or undo a file with the trash icon.
4. **Tests and Self review:** check the code before others see it.
5. **Commit:** in the Changes tab, for one or all repositories.
6. **Push:** copy the command from the **Commits** tab and run it yourself. **New PR page** opens GitHub, where you create the PR.
7. **Runbot:** see the results in the Runbot tab, and let Claude look at new errors.
8. **PR comments:** see what reviewers wrote, let Claude make the change or prepare a reply, and post it yourself.

The yellow bar at the top always shows the next step.

## Flow of a task

```mermaid
sequenceDiagram
  actor You
  participant App as WorkLens
  participant Claude as Claude in bwrap
  participant Git as GitHub
  participant Bot as Runbot
  You->>App: New task with text and screenshots
  App->>App: Create the worktrees on the target branch
  App->>Claude: Read the task, change nothing
  Claude-->>You: Questions
  You->>Claude: Answers
  Claude-->>You: Plan
  You->>App: Approve the plan
  App->>Claude: Allow changes in this task's code
  Claude-->>App: Changed files
  You->>App: Read the changes, run tests and self review
  You->>App: Commit
  App-->>You: Create this branch?
  You->>App: Yes, with this name
  App->>App: Create the branch and commit
  You->>Git: Push it yourself and create the PR
  App->>Bot: Ask for the build results
  Bot-->>App: Passed, failed or testing
  App-->>You: Icon and notification
  App->>Git: Read the comments of reviewers
  You->>App: Ask Claude to make this change
  App->>Claude: The comment and its code
  Claude-->>App: Changed files and a reply
  You->>Git: Push it, check the filled-in reply and post it
```

## Branch names

The **short name** of a task is only its label in the list and the name of its folder. The **branch name** is suggested from the target branch, the short name and your optional ending, such as `master-split-bill-by-guest-abc`. You can change it.

WorkLens creates the branch at your first commit in a repository, and asks before. All repositories of a task use the same branch name, so Runbot tests them together.

## Commits

- **Put the changes in** the last commit, an older one, or a new, separate one. The last commit is the default.
- **Write with Claude** writes the message from your changes. You can edit it.
- In the Commits tab you can change a message, or merge a commit into the one before.
- After changing a commit that is already on GitHub, you need a force push. The command in the Commits tab then stops if somebody else pushed to the branch.

## Fetch and rebase

One button gets the latest target branch and puts your work on top. Changes that are not committed are kept. On a conflict, solve it in the terminal and press **I finished the rebase**, or cancel it.

## Tests, self review and server

- **Tests** runs only the tests of the modules you changed, on a separate database. The first run installs the modules and takes a while.
- **Self review** checks your changes with the skills you choose. For each finding, ask Claude to fix it or skip it.
- **Server** starts Odoo with your changes, also those not committed yet.

## Comments from reviewers

The **PR comments** tab finds the open PRs of the task's branch and shows the comments on them, on lines and on the whole PR. WorkLens looks for new ones during its regular checks and notifies you. This needs a [GitHub token](#github-access), and reading is enough.

- **Ask Claude to make this change** gives Claude the comment and its code. Claude changes the code of the task and prepares a reply. You can add a hint first.
- **Ask Claude for a reply only** changes no code.
- **Fill reply on PR** opens the comment in Chrome and fills in your reply. You check it and post it yourself.
- **Mark as done** is for a comment that needs no answer. It opens again when somebody writes there again.

After a change, commit and push it yourself before you send the reply.

## Delete a task

This deletes its folders, databases, filestores, files, plan and conversation. WorkLens warns you about changes that are not committed. A branch with commits stays, and you can continue it later with **New task** > **A branch I already have**.

<p align="center"><img src="docs/img/footer.svg" alt="Look closer. Ship better." width="100%"></p>
