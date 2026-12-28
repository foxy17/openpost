# AI comment replies, 29 December 2026

Based on OpenPost v9.45.0. Fork tag: `fork-2026.12.29`.

AI can now answer new Instagram comments, and each post decides how. Replies are off until you turn them on, and you approve each one unless you choose otherwise.

## What is new

- **Per post.** Open **AI comment replies** in a post's settings while you write it, or on the post's page after it is published.
- **Approve or send.** Hold each reply in Inbox until you send it, or let replies go out automatically.
- **Context.** The AI reads the title, caption, first comment and poll. Add notes for one post, together with the workspace's default context or instead of it. It cannot watch the video.
- **Model.** Use the default, pick one that your AI provider lists, or type a name.
- **Try a comment.** See the reply to a sample comment. Nothing is sent.
- **Workspace defaults.** Settings holds the default context, model, sending choice and daily limit, and whether new posts start with replies on.

## How it behaves

- Only top-level comments written after you turn replies on are answered, and each gets one reply at most.
- Spam, abuse and anything the AI cannot answer well stay in Inbox.
- Before sending, the server checks the post's switch and sending choice again. A reply you approved yourself still goes out.
- Keyword campaigns answer first.
- New comments are read about every five minutes, so a reply can take several minutes.
- If the AI fails, the comment stays in Inbox and the post shows why. It is not tried again.
- Each reply and each trial counts toward the workspace's monthly AI calls.

## Setting it up

1. Connect Instagram with comment permissions and turn on comments for the account.
2. Set up an AI provider and set `OPENPOST_WORKFLOWS_AI_ENABLED=true`.
3. As a workspace admin, open **Settings → Workspace → AI comment replies** and write the default context.
4. Turn on **Reply to new comments** for one post, and keep **I approve each reply** until the replies sound right.

## Upgrading

Migration `9004_comment_replies.sql` adds two tables and one empty column to `engagement_automation_replies`. It changes no existing data. No setting has to change.

## Known limits

- Instagram only, and public replies only.
- The settings are in English for now.
