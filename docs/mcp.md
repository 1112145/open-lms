# Connect Claude, ChatGPT and Gemini

*[Tiếng Việt](mcp.vi.md)*

Open LMS is a remote server for the [Model Context Protocol](https://modelcontextprotocol.io) (MCP), by which AI assistants use other systems. People connect their own assistant and then ask, for example, "Which of my courses are due this month?" or "Write a draft of a course about fire safety with five lessons and a quiz."

- [What an assistant can do](#what-an-assistant-can-do)
- [Turn it on](#turn-it-on) (administrator)
- [Claude](#claude)
- [ChatGPT](#chatgpt)
- [Gemini](#gemini)
- [Other apps](#other-apps)
- [Security and privacy](#security-and-privacy)
- [If something does not work](#if-something-does-not-work)
- [Reference for developers](#reference-for-developers)

In this guide, `https://lms.example.com` stands for the address of your site. People find the real one, ready to copy, under **AI assistants** in their account menu. The same steps are in the user guide of the site at `/guide/ai`, in English and Vietnamese.

The names of buttons are those of the vendors in December 2026. They change now and then.

## What an assistant can do

The assistant works with the account of the person who connected it. It sees what this person may see, and nothing else.

| Who | What the assistant can do |
|---|---|
| Everyone | See their own courses, progress, due dates and certificates. Search their lessons and read them, including the subtitles of videos |
| Managers | See the progress of the people in their team |
| People who can edit courses | See their courses with drafts, lessons and learners, compare progress, and find people and groups |
| People who can see all reports | See the numbers for the whole organization |
| People who can edit courses, if they allow changes | Assign a published course. Create a draft of a course with lessons and a quiz. Add a lesson, change the draft of a lesson, and add multiple-choice questions |

There are things that no assistant can do here: complete a lesson, open or answer a quiz, hand in or grade work, publish a course, or manage users and settings. The questions of a quiz are never sent to an assistant.

Everything that an assistant writes is a draft. A person has to confirm in Open LMS that they have reviewed it before the course can be published.

## Turn it on

It is off until an administrator turns it on.

1. Open **Settings → AI assistants**.
2. Tick the assistants that people may connect.
   - **Claude**, **ChatGPT** and **Gemini** are the services of Anthropic, OpenAI and Google.
   - **App on a computer** is for programs such as Claude Code and Gemini CLI. Open LMS cannot tell these programs apart, so tick it only if people need it.
3. Decide about **Let assistants make changes**. Without it, assistants only read. With it, each person who can edit courses decides again when they connect.
4. Select **Save**. The address for assistants appears below, such as `https://lms.example.com/mcp`.

Each branch has its own settings and its own address.

### What the server needs

- **A public address with HTTPS on port 443**, with a certificate from a public authority and its full chain. Claude, ChatGPT and Gemini connect from the servers of their companies, so an address that works only inside your network is not enough.
- **`BASE_URL` in `.env`** has to be exactly the address that people use, or the domain has to be saved under **Settings → General**. Assistants refuse a site whose answers name another address.
- **A proxy that passes on the `Host` and `Authorization` headers.** The paths are `/mcp`, `/oauth/` and `/.well-known/`.
- **No bot protection in front of these paths.** Services such as Cloudflare can take the servers of an assistant for bots and answer with a page to solve a puzzle. Add an exception for these paths, or for the addresses of the vendors: [Anthropic](https://platform.claude.com/docs/en/api/ip-addresses), [OpenAI](https://developers.openai.com/api/docs/guides/ip-addresses), and for Google `108.177.64.0/20`, `142.250.88.0/22`, `172.217.80.0/20`, `192.178.20.0/22`, `192.179.0.0/20`, `74.125.232.0/24` and `136.121.40.0/21`.

Check it from a computer outside your network:

```sh
curl -i -X POST https://lms.example.com/mcp
```

The answer has to start with `401` and contain a line like this one:

```
WWW-Authenticate: Bearer resource_metadata="https://lms.example.com/.well-known/oauth-protected-resource/mcp", scope="lms.read"
```

A `404` with `assistants_off` means that no assistant is turned on. A page in HTML comes from the proxy, not from Open LMS.

## Claude

This works with the Free, Pro, Max, Team and Enterprise plans. The Free plan allows one connector of your own. Once connected in the browser, it also works in the Claude apps for computers and phones.

### For yourself (Free, Pro and Max)

1. Open [claude.ai/customize/connectors](https://claude.ai/customize/connectors), select **Add**, then **Add custom connector**.
2. Enter a name, such as `Open LMS`, and the address `https://lms.example.com/mcp`. Select **Continue**.
3. Keep the options marked **Detected** and select **Add**.
4. Select **Connect**. Open LMS opens. Sign in, check what Claude may do and select **Allow**.
5. In a chat, select **+**, then **Connectors**, and turn on Open LMS.

The button **Add to Claude** in the guide of your site opens step 2 with the name and address filled in. You can also send people this link. The address in it has to be encoded:

```
https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=Open%20LMS&connectorUrl=https%3A%2F%2Flms.example.com%2Fmcp
```

### For an organization (Team and Enterprise)

1. An owner opens [Organization settings → Connectors](https://claude.ai/admin-settings/connectors), selects **Add**, then the option for a custom connector and **Web**, and enters the address. After **Continue**, they select **Add**.
2. Each member opens [Customize → Connectors](https://claude.ai/customize/connectors/yours), finds Open LMS and selects **Connect**. Everyone signs in with their own account.

### Claude Code

An administrator has to allow **App on a computer**.

```sh
claude mcp add --transport http open-lms https://lms.example.com/mcp
```

Start `claude`, enter `/mcp`, choose `open-lms` and sign in.

## ChatGPT

Whether you can add your own server depends on your plan, and in a workspace also on its administrators.

### For yourself

1. Open [chatgpt.com/plugins](https://chatgpt.com/plugins) in the browser, select the plus button, then **Add custom MCP server**.
2. Enter a name, such as `Open LMS`, and a description. Under **Connection**, choose **Server URL** and enter `https://lms.example.com/mcp`.
3. Choose **OAuth** for the authentication.
4. Select **I understand and want to continue**, then **Create as a plugin**.
5. Install the plugin. Open LMS opens. Sign in, check what ChatGPT may do and select **Allow**.
6. In a chat, type `@`, choose Open LMS and ask your question.

ChatGPT asks for your confirmation before it changes anything. The tools `search` and `fetch` have the form that ChatGPT needs for deep research, so lessons can be a source there.

### For a workspace

An administrator opens the admin console and selects **Plugins → Add → Create MCP plugin**. The values are the same. Everyone signs in with their own account the first time they use it.

After an update of Open LMS, or after a change of its settings, open the plugin and select **Refresh**. ChatGPT remembers the list of tools until then.

## Gemini

### The Gemini app

Google [offers this](https://support.google.com/gemini/answer/17209137) for personal accounts of people who are 18 or older, not for accounts of a company or school. According to Google it is available in the United States and in English. Some accounts elsewhere have it too. If you do not find **+ Custom**, your account does not have it yet.

1. Open [gemini.google.com](https://gemini.google.com) in the browser on a computer.
2. Select **Customize**, then **Connectors** and **+ Custom**. In the older layout, open **Settings → Connected Apps** and select **Add a custom app**.
3. Enter `https://lms.example.com/mcp` as the **MCP Server URL**. Leave the additional settings closed. Select **Next** and accept the notice.
4. Select **Connect**. Open LMS opens. Sign in, check what Gemini may do and select **Allow**. Do this within 15 minutes, or Gemini reports that the session has expired.
5. Go back to the page of Gemini and select **Connect** again. Gemini does not save the connection without this step.
6. In a chat, type `@`, choose Open LMS and ask your question.

To remove it, open **More details** there and select **Disconnect**, or use [your Google account](https://myaccount.google.com/linkedapps). To see what Gemini sends and receives, use its [developer mode](https://gemini.google.com/devmode). After an update of Open LMS, select **Sync schema** there.

### Gemini Enterprise

Google needs a client ID and a secret for this product.

1. In Open LMS, an administrator opens **Settings → AI assistants**. Under **Other apps**, they enter the name `Gemini Enterprise` and the redirect URI `https://vertexaisearch.cloud.google.com/oauth-redirect`, and select **Add app**.
2. Keep the page open. It shows the client ID, the secret and the other values only once.
3. In the Google Cloud console, open **Gemini Enterprise → Apps**, choose the app, then **Connected Data Stores → New data store** and **Custom MCP Server**. Your organization has to allow this kind of data store, and you need the role Discovery Engine Editor.
4. Select **Add MCP server** and copy the values:

   | Field at Google | Value |
   |---|---|
   | MCP Server URL | `https://lms.example.com/mcp` |
   | Authorization URL | `https://lms.example.com/oauth/authorize` |
   | Token URL | `https://lms.example.com/oauth/token` |
   | Client ID and Client Secret | As shown by Open LMS |
   | Scopes | `lms.read lms.write`, or only `lms.read` |
   | Enable PKCE Support | On |

5. Select **Verify Auth**, sign in to Open LMS and select **Allow**. Then select **Continue**, enter a location and a name, and select **Create**.
6. When the data store is active, open **Actions**, select **Reload custom actions**, choose the ones that people may use and select **Enable actions**. They are off at first.

Google describes these steps in [Set up a custom MCP server](https://docs.cloud.google.com/gemini/enterprise/docs/connectors/custom-mcp-server/set-up-custom-mcp-server). In the Business edition, an administrator enters the same values under **Settings & help → Manage team → Connected apps → Add MCP Server** ([Google's guide](https://support.google.com/g/answer/17106276)).

### Gemini CLI and Antigravity

For Gemini CLI, an administrator has to allow **App on a computer**. Then run

```sh
gemini mcp add --transport http open-lms https://lms.example.com/mcp
```

and enter `/mcp auth open-lms` in Gemini CLI.

Antigravity counts as **Gemini** in the settings. In the app, open **Plugins → Installed → MCP Servers**, select **+**, then **+ Custom**, enter the address and select **Authenticate**. In a terminal, use `agy mcp add open-lms https://lms.example.com/mcp`, then `/mcp` in the program.

## Other apps

Any app that supports remote MCP servers with OAuth can be connected.

- **An app that runs on the person's computer**, such as an editor, needs only the address. An administrator has to allow **App on a computer**.
- **An app on the internet** has to be added under **Settings → AI assistants → Other apps** with its redirect URI, which its documentation names. Enter the client ID and the secret in the app.

Developers can look at the server with the [MCP Inspector](https://github.com/modelcontextprotocol/inspector). It counts as an app on a computer:

```sh
npx @modelcontextprotocol/inspector
```

Select **Add Servers → Add manually**, choose the transport **Streamable HTTP**, enter the address and turn on the connection.

## Security and privacy

- **What an assistant reads leaves your server.** It goes to the company behind the assistant, under the terms of the account that the person has there. This can include lessons and the names, email addresses and progress of learners. Check whether this fits your rules before you turn it on, and whether you need business accounts with the assistant.
- **Everyone decides for themselves.** Open LMS always asks, shows which app is asking and with which account, and sends the permission only to the known address of this assistant.
- **A stranger can send a link that asks for permission.** People should select **Allow** only right after they have started to connect the assistant themselves. The page says so too.
- **Lessons can contain instructions for an assistant.** An author could write text that tries to mislead it. That is why assistants cannot publish, grade or manage users, and why their drafts need a review. For more safety, leave **Let assistants make changes** off.
- **A connection ends** when the person disconnects it under **AI assistants**, changes their password or is disabled, and after 90 days without use. Turning an assistant off in the settings stops all its connections at once.
- **The log under Reports → Activity** shows who has connected which assistant. Changes that an assistant made for somebody are marked, for example "(through Claude)".
- **There is a limit** of 120 calls per minute and person.

## If something does not work

| What you see | What to do |
|---|---|
| Claude: "Couldn't reach the MCP server" | Run the `curl` command [above](#what-the-server-needs) from outside your network. Usually a firewall or bot protection blocks the request, or the address does not end with `/mcp` |
| Claude: "Authorization with the MCP server failed" | The address in Claude has to be exactly the one under **AI assistants**. If you changed the domain, remove the connector and add it again, because Claude does not let you edit it |
| "AI assistants are turned off here" or "This assistant is turned off here" | An administrator turns it on under **Settings → AI assistants** |
| "We do not know the app that opened this page" | The app is not in the list. An administrator adds it under **Other apps**. The log of the web server has the line `assistant refused` with the redirect URI |
| Gemini: there is no **+ Custom** | Google has not turned it on for this account. A work or school account never has it |
| Gemini: "Access is not provisioned for this application" | The same reason |
| Gemini: the connection is gone after signing in | Go back to the page of Gemini and select **Connect** a second time |
| Gemini: "Session token is expired" | Start again and finish within 15 minutes |
| ChatGPT: new tools are missing, or it still offers old ones | Open the plugin and select **Refresh** |
| "This connection may only read" | Disconnect the assistant in Open LMS, connect it again and tick **Let it make changes too**. The choice is there only if the person can edit courses and an administrator has allowed changes |
| The assistant does not use Open LMS | Turn it on in the chat. In Claude use **+ → Connectors**, in ChatGPT and Gemini type `@`. It also helps to mention Open LMS in the question |
| A lesson cannot be opened | It opens only after the lessons before it. A video can be read only with subtitles, and attached files only in Open LMS |
| It worked before and now asks to sign in | The password was changed, the connection was removed, or it was not used for 90 days. Connect it again |

The log of the web server has a line for every refused request, with the reason: `docker compose logs web | grep "assistant refused"`.

## Reference for developers

| | |
|---|---|
| Transport | Streamable HTTP at `/mcp`, without sessions. It supports the protocol version 2026-07-28 and the older ones from 2025 |
| Protected resource | `/.well-known/oauth-protected-resource/mcp` (RFC 9728) |
| Authorization server | `/.well-known/oauth-authorization-server` (RFC 8414). The code flow with PKCE (`S256`), `resource` (RFC 8707) and `iss` (RFC 9207) |
| Clients | A client ID metadata document, dynamic registration at `/oauth/register`, or an app that an administrator has added |
| Scopes | `lms.read`, `lms.write` |
| Tokens | Access tokens are valid for 1 hour and refresh tokens for 90 days. Refresh tokens change with each use, except for Gemini and for apps with a secret. `/oauth/revoke` ends a connection |

Known assistants are recognized by their redirect URI only, because every app can claim any name and any client ID:

| Assistant | Redirect URI |
|---|---|
| Claude | `https://claude.ai/api/mcp/auth_callback`, and the same on `claude.com` |
| ChatGPT | `https://chatgpt.com/connector_platform_oauth_redirect`, `https://chatgpt.com/connector/oauth/…` |
| Gemini | `https://oauth-redirect.googleusercontent.com/r/user_bound_…` and its variants, and the two addresses of Antigravity |
| App on a computer | `http://localhost`, `http://127.0.0.1` or `http://[::1]` with any port and path |

If a vendor changes its address, add it under **Other apps** until there is an update, or change the list in [oauth.go](../internal/oauth/oauth.go).

| Tool | For | Changes something |
|---|---|---|
| `get_my_profile`, `list_my_courses`, `get_my_course`, `list_my_certificates`, `search`, `fetch` | Everyone | |
| `list_my_team`, `get_team_member` | Managers | |
| `list_courses`, `get_course`, `get_lesson_draft`, `list_course_learners`, `find_people` | People who can edit courses | |
| `get_progress_report` | People who can edit courses or see all reports | |
| `get_training_overview` | People who can see all reports | |
| `assign_course`, `create_course_draft`, `add_lesson_draft`, `update_lesson_draft`, `add_quiz_questions` | People who can edit courses | Yes |

The tools are in [tools.go](../internal/httpapi/tools.go). They call the same routes as the pages, so the same rules and the same log apply.
