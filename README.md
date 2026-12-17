<div align="center">

<img src="docs/banner.svg" alt="Never Sleep" width="100%">

<br>

[![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011%20(x64)-0078D6?style=flat-square&logo=windows11&logoColor=white)](https://github.com/AhmedRoza/NeverSleep/releases/latest)
[![Version](https://img.shields.io/badge/version-2027.1.0-6fd6c4?style=flat-square)](https://github.com/AhmedRoza/NeverSleep/releases/latest)
[![Portable](https://img.shields.io/badge/portable-no%20install-9d8cf0?style=flat-square)](#install)
[![Size](https://img.shields.io/badge/size-8%20MB-f4b98c?style=flat-square)](https://github.com/AhmedRoza/NeverSleep/releases/latest)
[![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/license-MIT-2ea44f?style=flat-square)](LICENSE)

</div>

---

> While the night goes on and the screen grows dim,
> a small sun waits in the corner of your taskbar.
> It asks for nothing. It only keeps the light on,
> so your work can stay awake for as long as you do.

**Never Sleep** is a small Windows tray app that keeps your laptop awake while you need it. One round button turns it on. A timer, a clock time, or a program you name tells it when to let go. It is one portable file, nothing to install, and it is gentle on your eyes and your machine.

**Version 2027.1.0** · Windows 10 / 11 (x64) · [Download the latest release](../../releases/latest)


## A quick tour

<table>
<tr>
<td align="center" width="25%"><img src="docs/screenshots/home.png" alt="Home screen while awake"><br><sub><b>1. Home</b><br>The round button, timer and battery</sub></td>
<td align="center" width="25%"><img src="docs/screenshots/home-more.png" alt="Devices, timer and program cards"><br><sub><b>2. Devices and timer</b><br>Connected devices and the timer card</sub></td>
<td align="center" width="25%"><img src="docs/screenshots/home-bottom.png" alt="Bottom of the home list"><br><sub><b>3. Program card</b><br>Until a program closes, minimize and stop</sub></td>
<td align="center" width="25%"><img src="docs/screenshots/stopped.png" alt="Stopped state, gray"><br><sub><b>4. Stopped</b><br>Quiet and gray while off</sub></td>
</tr>
<tr>
<td align="center" width="25%"><img src="docs/screenshots/settings.png" alt="Settings with the icon picker"><br><sub><b>5. Settings</b><br>Six tray icons to choose from</sub></td>
<td align="center" width="25%"><img src="docs/screenshots/appearance.png" alt="Appearance tab"><br><sub><b>6. Appearance</b><br>Theme, accent colour, delete button</sub></td>
<td align="center" width="25%"><img src="docs/screenshots/contact.png" alt="Contact tab"><br><sub><b>7. Contact</b><br>Who made it</sub></td>
<td align="center" width="25%"><img src="docs/screenshots/light.png" alt="Light theme"><br><sub><b>8. Light theme</b><br>The white theme</sub></td>
</tr>
</table>

<p align="center"><sub>Interface previews rendered with sample data (sample battery and devices). They are not captures from a running Windows session.</sub></p>

## Features

| | Feature | What it does |
|---|---|---|
| ⏻ | **One round button** | Keeps the laptop awake. It floats, glows and breathes while on, and sits quietly gray while off. The app starts switched off. |
| 🖥 | **Keep the screen on** | Optional switch beside the button. |
| ⏱ | **One timer card** | Pick 1, 2, 4 or 6 hours, type your own hours and minutes, choose "until I stop", or "turn off at HH:MM". A live countdown shows the time left. |
| 🧩 | **Until a program closes** | Name a program (autocomplete helps as you type, with an IDM shortcut) and Never Sleep lets go when it exits. |
| 🔔 | **Warning before the end** | A tray notification and an in-window banner with a "+1 hour" button, 5 minutes before by default. |
| 🔋 | **Battery card** | Percentage, charging state, and time left or time to full, with a green or red battery. |
| 🎧 | **Connected devices** | Headphones, mouse, keyboard, flash drives and phones, read from Windows. Wireless devices that report it show their own battery. A rescan button refreshes the list. |
| 🪟 | **Resizable window** | Drag the edges or maximize. The layout follows the size. Clicking the app again while it runs in the tray brings its window to the front. |
| 🕒 | **Windows uptime** | How long Windows has been running, under the battery. |
| 🌙 | **Smart sleep** | Optionally lets the laptop sleep inside a night window you choose. |
| 🔌 | **On charger only** | Optionally stops keeping the laptop awake when it is unplugged. |
| 🎨 | **Looks** | AMOLED black or white theme, accent colours, and a gray look while stopped. |
| 🌅 | **Six tray icons** | Sun, bolt, cup, power, no-Zz and bulb. Pick one in Settings. It changes live in the tray (colour when on, gray when off), in the window logo and in the saved settings. |
| ⌨ | **Global shortcut** | Ctrl+Alt+N toggles it from anywhere. You can change it. |
| 🔄 | **Update check** | A button in Settings and in the tray menu tells you when a newer release exists. It never downloads or replaces anything by itself. |


## Settings and shortcuts

| Where | Item | Default |
|---|---|---|
| Tray icon | Left click | Switch keep-awake on or off |
| Tray icon | Hover | Small popup with state, time and battery (can be turned off) |
| Tray icon | Right click | Open, toggle, add an hour, durations, smart sleep, start with Windows, update check, memory and CPU use, quit |
| Keyboard | Global shortcut | `Ctrl+Alt+N` (change or clear it in Settings) |
| Settings | Show running time | On |
| Settings | On charger only | Off |
| Settings | Start with Windows | Off |
| Settings | Smart sleep window | Off, 23:00 to 07:00 |
| Settings | Hover popup | On |
| Settings | Automatic update check | On |
| Settings | Warning before the timer ends | 5 minutes |
| Settings | Tray icon | Sun |
| Appearance | Theme and accent colour | AMOLED, teal |


## Install

There is nothing to install.

1. Download `NeverSleep.exe` from the [latest release](../../releases/latest).
2. Put it in any folder you can write to, such as `D:\Tools\Never Sleep\`.
3. Run it. A small sun appears by the clock.

Everything the app saves goes into a `NeverSleep-data` folder beside the exe. To remove it, use the red button in the Appearance tab (it asks for a password first), or just delete the folder and the exe. If you turned on "Start with Windows", switch it off first so its entry is removed.

If Windows SmartScreen warns about an unknown publisher, choose More info, then Run anyway. The exe is not code-signed. Compare the file with the `.sha256` file from the same release if you want to check it.

## Requirements

| Need | Details |
|---|---|
| System | Windows 10 or 11, 64-bit |
| Window | Drawn natively with Windows GDI+, so nothing extra to install. A backup window that uses the Microsoft Edge WebView2 Runtime opens only if the native window cannot start. |
| Rights | A normal user account. No administrator rights. |
| Space | About 8 MB for the exe, plus a small data folder |

## Files and folders

| Path | What it is |
|---|---|
| `NeverSleep.exe` | The whole app |
| `NeverSleep-data\settings.json` | Your choices |
| `NeverSleep-data\log.txt` | A short log, written only when something needs reporting |
| `NeverSleep-data\stats.txt` | The app's own memory and CPU use, written on request from the tray menu |
| `NeverSleep-data\webview\` | Only used by the backup window: its browser cache, deleted when you quit |
| Registry `HKCU\...\Run` | One value, only while "Start with Windows" is on |
| `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Never Sleep.lnk` | The start-menu command, only while that switch is on |

Nothing is written to `C:\`, ProgramData or Temp. Outside its own folder the app touches only the two opt-in items above, the Run value and the start-menu shortcut, and each is removed again when its switch goes off.

## Light on the machine

- One small process in the tray. The window is a separate process that exists only while the window is open.
- One timer in the whole app, asleep while idle.
- Battery is a single `GetSystemPowerStatus` call. Devices come from SetupAPI (no PowerShell, no WMI) and only while the window is open.
- The hover popup is created once and painted only while it is visible.

Never Sleep only prevents idle sleep. It does not bypass the lock screen, closing the lid, or any Windows power or security policy.

## Start with Windows

When switched on, the app starts quietly in the tray, with no window, five minutes after you sign in, so the PC can finish starting first.

## Command line

| Argument | Effect |
|---|---|
| `--background` | Start in the tray without opening the window |
| `--diag` | Write a diagnostic report to `NeverSleep-data\log.txt` |
| `--cleanup-old` | Remove what the older installing versions (2.0 to 2.1.3) left behind |

## Build from source

You need Go 1.22 or newer. The Windows build can be cross-compiled from any system.

```bash
bash build/build.sh
```

The script (run from any folder) generates the Windows resources with [go-winres](https://github.com/tc-hib/go-winres) and builds `NeverSleep.exe` and its `.sha256` file. The tests cover the settings, timers, clock maths, battery estimate, device filtering and update checks:

```bash
go test ./src/
```

## Project layout

| Path | What it is |
|---|---|
| `src/` | All Go source, the backup-window page (`ui.html`), the embedded icons and the unit tests |
| `build/` | `build.sh` and the Windows resource files (icon, version, manifest) |
| `docs/` | The README banner and screenshots |
| `go.mod`, `go.sum` | Go module files |

## Built with

Go and the Win32 API. The window is drawn natively with GDI+, with no browser engine inside. A backup window built on WebView2 (via [go-webview2](https://github.com/jchv/go-webview2)) is kept for the rare case where the native window cannot start. No fonts are bundled.

## License

[MIT](LICENSE). Free to use, change and share.

## Contact

Made by **Ahmed Roza** · [Instagram @ahmed_roza_](https://instagram.com/ahmed_roza_)
