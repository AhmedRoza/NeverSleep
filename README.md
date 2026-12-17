<div align="center">

<img src="docs/banner.gif" alt="Never Sleep" width="100%">

<br>

[![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011%20(x64)-0078D6?style=flat-square&logo=windows11&logoColor=white)](https://github.com/AhmedRoza/NeverSleep/releases/latest)
[![Version](https://img.shields.io/badge/version-2028.0.0-6fd6c4?style=flat-square)](https://github.com/AhmedRoza/NeverSleep/releases/latest)
[![Portable](https://img.shields.io/badge/portable-no%20install-9d8cf0?style=flat-square)](#portable)
[![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/license-MIT-2ea44f?style=flat-square)](LICENSE)

</div>

---

> While the night goes on and the screen grows dim,
> a small sun waits in the corner of your taskbar.
> It asks for nothing. It only keeps the light on,
> so your work can stay awake for as long as you do.

**Never Sleep** is a small Windows tray app that keeps your laptop awake while you need it. One round button turns it on. A countdown, a clock time, or a program you name tells it when to let go. It is one portable file with no installer, it draws its own window, and it uses nothing but the power requests Windows already provides.

**Version 2028.0.0** · Windows 10 / 11 (x64) · [Download the latest release](../../releases/latest)

## Install

1. Download `NeverSleep.exe` from the [latest release](../../releases/latest).
2. Put it in a folder you own: Desktop, Documents, a USB stick. Anywhere that is not `Program Files`.
3. Run it. It opens as a window and puts an icon beside the clock.

Nothing is installed, no service is created, and nothing is written outside that folder unless you turn on start with Windows or the Start-menu command. To remove it, use the uninstall card in Settings, or delete the exe and its `NeverSleep-data` folder.

`NeverSleep.exe.sha256` sits beside the download in every release. Check it with `certutil -hashfile NeverSleep.exe SHA256`.

## A quick tour

<table>
<tr>
<td align="center" width="33%"><img src="docs/screenshots/home.png" alt="Home screen while awake"><br><sub><b>1. Home</b><br>The button, the status, the counter</sub></td>
<td align="center" width="33%"><img src="docs/screenshots/stopped.png" alt="Home screen while off"><br><sub><b>2. Off</b><br>Quiet and gray, holding nothing</sub></td>
<td align="center" width="33%"><img src="docs/screenshots/settings.png" alt="Settings"><br><sub><b>3. Settings</b><br>Startup, switches, hotkey, uninstall</sub></td>
</tr>
<tr>
<td align="center" width="33%"><img src="docs/screenshots/appearance.png" alt="Appearance"><br><sub><b>4. Appearance</b><br>Icon, skin, accent, counter style</sub></td>
<td align="center" width="33%"><img src="docs/screenshots/stats.png" alt="Statistics"><br><sub><b>5. Statistics</b><br>Awake time, machine, app weight</sub></td>
<td align="center" width="33%"><img src="docs/screenshots/contact.png" alt="Contact"><br><sub><b>6. Contact</b><br>Who made it</sub></td>
</tr>
</table>

<p align="center"><sub>Interface previews drawn from the app's own layout, colours and sample data.</sub></p>

## The home screen

**The round button** is the whole app in one control. Click it to keep the laptop awake; click it again to let go. While it is on it fills with your accent colour, breathes slowly and shows a power glyph. While it is off it is gray and still.

**The status line** under the button says exactly what is happening, in one sentence:

| Status | What it means |
|---|---|
| شغال: اللابتوب صاحي | The PC is being held awake |
| شغال: اللابتوب والشاشة صاحيين | The PC and the screen are both held awake |
| شغال: الشاشة صاحية، والجهاز مسموح ينام | The screen stays on, the PC itself may sleep |
| شغال: الشاشة والجهاز مسموح يناموا | The countdown is running but nothing is held |
| متوقف مؤقتًا (على البطارية) | It paused itself because the charger came out |
| متوقف تلقائيًا (وضع النوم) | The smart-sleep window paused it |
| متوقف | Off, holding nothing |

**The counter** shows either how long it has been running or how much time is left, in one of seventeen styles you choose in Appearance. It is only ever drawn while the app is actually holding something awake.

**The screen row** is the second switch: keep the display on as well as the PC. It has its own state, separate from everything else.

**The warning banner** appears a few minutes before a countdown ends, with a **+1 hour** button beside it, and the same warning arrives as a tray notification.

**The battery card** shows the percentage, whether it is charging, and the time left or the time to full, with a green bar or a red one when the battery is low.

**The devices card** lists the headphones, mice, keyboards, drives and phones Windows reports, and the battery of the wireless ones that report it. A rescan button refreshes the list.

**Windows uptime** sits under the battery: how long the machine itself has been running.

## The timer

The timer card is one card with four ways to say when to stop:

- **Until I stop** — the default. It keeps going until you turn it off.
- **A duration** — 1, 2, 4 or 6 hours from the chips, or your own hours and minutes.
- **Until a clock time** — pick a time of day, and the app turns itself off at that minute.
- **Until a program closes** — see below.

The card always tells you the current choice in words ("الحالي: 6 ساعة"). While a countdown runs, the counter switches from "how long it has been running" to "how much is left", and the status line shows the time it will stop.

The warning before the end is configurable: off, 1, 2, 5, 10, 15, 30 or 60 minutes before.

## Automatic conditions

Three conditions can hold or release keep-awake without you touching the button:

- **Stay awake while a program runs.** Name a program (`chrome.exe`, `code.exe`, anything), and the app holds the PC awake the whole time it is open, then lets go. The program list is read live, and there is an IDM shortcut because that one is a common case.
- **On the charger only.** If the charger comes out, the app pauses itself immediately and says so; plug it back in and it resumes.
- **Smart sleep.** Give it a window (23:00 to 07:00 by default) and the app stops holding the PC awake inside that window, then picks up again outside it.

## What it actually holds

Windows has two separate power requests, and the app keeps them apart on purpose:

| The PC | The screen | How to get it |
|---|---|---|
| stays awake | stays on | the round button + the screen switch |
| stays awake | may sleep | the round button, screen switch off |
| may sleep | stays on | the round button + "سيب الجهاز ينام والشاشة صاحية" |
| may sleep | may sleep | the countdown runs but nothing is held |

The two requests are released the moment the app is turned off, when the countdown ends, when a watched program closes, or when the charger comes out with "on the charger only" on. Nothing is left behind: the app never changes your power plan, your sleep settings or the registry.

## Start with Windows

- **Start with Windows** writes one value under `HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Run` pointing at the exe. Nothing else.
- **Start after** waits 0, 1, 2, 5, 10 or 30 minutes (or a value you type) before it starts, so it does not fight the rest of your login.
- **Start state** decides what it does when it starts: on, off, or the way it was when it last ran.
- If you move or rename the exe, the entry is repaired the next time you run it from the new place.

## Start-menu command

One switch installs a Start-menu shortcut that works without opening the window. You choose what it does:

- **Open the app**, or
- **Toggle keep-awake**.

It is a single `.lnk` in your own Start menu folder, and it disappears when you turn the switch off or uninstall.

## Hotkey

A global shortcut toggles keep-awake from anywhere. `Ctrl+Alt+N` by default; click the field and press a combination to change it (it needs Ctrl, Alt or Win), or clear it. If Windows refuses a combination because another program already owns it, the app says so instead of pretending it worked.

## Appearance

**Four skins.** Cupertino is the default: soft gradients, generous corners, a glowing button. Material 3 is flat and tonal. Neumorphic is soft and pressed into the surface. Base Web is flat with hairline borders.

**Light and dark.** Every skin has both. A fresh install opens in the light variant; the switch on the Appearance page changes it, and your choice is kept.

**Accent colours.** Eight presets and a custom colour picker. The accent tints the button, the switches, the chips and the counter. In the light theme the app calms it slightly so it stays readable on white.

**Counter styles.** Seventeen treatments of the same number: seven-segment, tick ring, split flap, hairline outline, pill readout, lifted card, radial gauge, fill bar, bare digits, typewriter, big units, dotted ledger, soft emboss, brutalist block and more. They all share one box, so changing the style never moves the layout around it.

**Icon families.** Twenty-seven tiles in three groups:

- **Eighteen flat designs** in the Squircle Glass treatment: a rounded square with a soft inner glow, the same shape Windows 11 uses.
- **An extra 3D group**: nine tiles, eight designs plus the crescent artwork.
- **Six legacy letters** from the first version, kept so an old choice still works.

The picker shows one preview of the chosen icon in the awake state, then a tile for each design. Whatever you pick becomes the window icon, the title-bar icon and the tray icon at once, and it carries its own dark plate so it stays legible in both themes. The icon family is drawn by the scripts in [`tools/iconforge`](tools/iconforge), so the artwork can be regenerated rather than only copied.

## Statistics

A page of its own, not a card on the home screen:

- **Total awake time** the app is responsible for, plus the last fourteen days as a small chart.
- **Today**, **the current session**, **how many times** it has run and **the longest single stretch**.
- **The machine**: Windows uptime and the battery state.
- **The app's own weight**: RAM and CPU for the window process and the control process, measured when you press the button, never in the background.

The numbers are recorded on your machine in a small file beside the exe. A session that spans midnight is split across the two days, and time the PC spent asleep is never counted as awake time.

## The tray icon

The icon beside the clock shows the state at a glance: bright while holding, gray while not. Hovering it shows the Windows tooltip: the state, how long it has been running (or how long is left) and the battery with its charging state. Right-clicking opens the menu:

- Open Never Sleep
- Turn on / Turn off
- Add an hour (only while a countdown runs)
- Duration ▸ until I stop, 1, 2, 4, 6 hours
- Smart sleep, Start with Windows (ticks)
- Check for updates, Statistics
- Stop and quit

A single click on the icon toggles keep-awake; a double click opens the window.

## Updates

The app checks GitHub for a newer release when it starts, and again whenever you press "check for updates" in Settings or the tray menu. If there is one, it downloads the new `NeverSleep.exe`, verifies its `sha256`, runs its self-test, replaces itself and restarts. Turn automatic checks off in Settings if you would rather check by hand; the manual check always works.

## Contact

The Contact page has the maker's name and three links, each opening in your default browser: GitHub, WhatsApp and Instagram.

## Portable

Everything the app writes lives in one folder beside the exe, `NeverSleep-data`:

| File | What it holds |
|---|---|
| `settings.json` | every option, plus the window's last position and size |
| `usage.json` | the awake-time history behind the Statistics page |
| `log.txt` | a plain-text log, useful if something goes wrong |

That is what portable means here: move the exe and the folder together and the app keeps its settings, its history and its window position. Nothing is written to `AppData`, no registry key is created except the single Run value when you ask for start with Windows, and no service or driver is installed.

If the settings file is ever damaged, the app does not crash and does not silently forget: it keeps the broken file as `settings.json.bad` and starts from the defaults, and tells you so.

## Uninstall

The uninstall card at the bottom of Settings asks for a short confirmation, then removes the `NeverSleep-data` folder, the start-with-Windows entry, the Start-menu shortcut, the tray icon and finally the exe itself. It cannot be undone. Deleting the exe and the folder by hand does the same thing, except for the Run value, which you can remove in Settings first.

## Requirements

- Windows 10 or Windows 11, 64-bit.
- No runtime, no installer, no admin rights. The window is drawn by the app itself, so it does not need a browser engine.

## Changelog

### 2028.0.0

A rebuild of the whole interface on top of 2027.1.0. Every feature from 2027.1.0 is still here.

**New**

- **Four skins** — Cupertino, Material 3, Neumorphic, Base Web — each in light and dark.
- **Seventeen counter styles**, all sharing one box so the layout never moves.
- **Twenty-seven icons in three groups**: eighteen flat designs, an extra 3D group of nine, and the six legacy letters.
- **Statistics page**: total, today, current session, runs, longest, a fourteen-day chart, the machine state, and the app's own memory and CPU on demand.
- **Start with Windows**: on/off, a delay before it starts, and a start state (on, off, or as it last ran), plus repair if the exe moves.
- **Start-menu command** that opens the app or toggles keep-awake.
- **A global hotkey** (Ctrl+Alt+N by default).
- **Stay awake while a program runs**, alongside the existing on-the-charger-only condition.
- **The screen and the PC have separate switches**, so the display can stay on while the machine sleeps.
- **The window remembers its position and size** between runs, and comes back on screen if a monitor is gone.
- **The light theme is the default** for a fresh install; an existing choice is kept.
- The download/transfer condition from 2027.1.0 is gone.

**Changed**

- The uninstall card moved from the Appearance page to the bottom of Settings.
- The Contact page carries the maker's name and three links instead of a photo.
- The app icon is the crescent artwork, with the rounded corners Windows 11 uses.
- The tray tooltip shows the state, the running time and the battery.
- The statistics are accounted per tick, split at midnight, and never count time the PC spent asleep.

**Fixed**

- The power requests are re-asserted after the machine resumes and after a monitor change, so a resumed laptop cannot be left half-awake.
- A hotkey Windows refuses is reported instead of silently ignored.
- The start-with-Windows entry is repaired before the single-instance check, so a moved exe fixes itself.
- A damaged settings file is kept as `settings.json.bad` and reported, instead of being overwritten.

### 2027.1.0

Native window, resizable layout, click-to-open from the tray, the devices card, and the timer card.

## Licence

MIT, in the name of Ahmed Roza. See [LICENSE](LICENSE).
