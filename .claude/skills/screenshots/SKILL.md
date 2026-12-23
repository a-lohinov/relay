---
name: screenshots
description: Take the README's screenshots of Relay again, in light and dark, with made-up projects.
disable-model-invocation: true
---

# README screenshots

`capture.sh` builds Relay with its automation plugin and runs that copy with a
home folder of its own, so the user's settings, sessions and projects never show.
It takes six pictures of 2000×1240 pixels into `build/screenshots`: `window`,
`palette` and `panes`, each `-light` and `-dark`.

1. Tell the user that a Relay window opens and takes the focus for about a
   minute, and that they should leave the mouse and keyboard alone until it
   closes: the real pointer highlights rows, and a click elsewhere dims the
   window.
2. Run `.claude/skills/screenshots/capture.sh`. It needs `mygo-automation`; if
   it is missing, the script says how to install it.
3. Read every picture. Take them again if one shows a real name, path or
   project, an error, an unfinished command, or a window in the background,
   whose text is dimmer (the script warns of it), or if the palette highlights
   another row than its first. When a step no longer finds a control, fix the script.
4. Show the pictures to the user, and ask before replacing those in
   `docs/images`.
5. After a yes, copy the six files over. Update the `alt` texts in `README.md`
   if what they describe has changed. Don't commit unless asked.
