# Software from other systems

One box for Windows programs, Linux programs, apps on an Android phone, and projects in containers of their own.

| | how | costs while unused |
|---|---|---|
| Linux programs on Windows | installed in WSL, which puts them in the Start menu, so Duskgrass already lists them | WSL stops by itself |
| Android phone apps | `Phone` runs `scrcpy`: the app runs on the phone and shows in a window here | nothing |
| Linux programs from your server | `../hosting`, the Office service: LibreOffice in a container there, shown in a window here through ssh. No virtual machine on this PC | stops when you stop the service |
| Android on this PC (not yet run) | `emulator.go`: Google's emulator kept unseen, each app in its own window through scrcpy; needs Windows Hypervisor Platform, never switched on by Duskgrass | until "android-stop" |
| Projects | `../projects`: a dev container file in `%USERPROFILE%\Projects\<name>`, run by Podman in WSL | nothing |

In the box: "open <app> on my phone", "start the project <name>" (asks first), "stop the project <name>". After the phone
was asked once, its apps also open by name. Nothing is installed by any of this: without scrcpy or Podman it says so.

## Siege
WSL is virtual machine software. Ubisoft staff have said Siege's anti-cheat (BattlEye) can flag virtual machine
programs and the Hyper-V feature even when only installed. Nothing found says this about WSL itself. So Duskgrass never
switches WSL or a Windows feature on: it runs only the WSL already in `Program Files`, never the `wsl.exe` in `System32`,
which on a PC without WSL asks to install it. The question before a project starts says this.

 up to eight ports and one start command. Fields that would hand the container more of
the PC (mounts, privileged, run arguments) or need building are refused.

## Checks
- `go test ./guests ./projects`
- `DUSKGRASS_REAL_ENGINE=podman go test ./projects -run Real -v` starts a real project, reads its page on 127.0.0.1,
  checks the file made inside is in the folder, and leaves nothing running.

## Still to run on Windows (lab first)
1. A Linux program installed in WSL opens by name from the box.
2. With WSL and Podman: "start the project proof", answer yes, `http://127.0.0.1:8123` answers, then stop it.
3. With scrcpy and a phone or Android emulator: "open calculator on my phone".
4. Without any of them: each says what is missing, and nothing new runs. Without WSL, no window asks to install it.
