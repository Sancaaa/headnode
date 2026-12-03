# Managing a Windows host

A Windows host joins headnode like a Linux one and shows its **status** (online, CPU, memory, disk, uptime) in the dashboard. It has no terminal and no file manager yet. To control its **screen**, you run a normal VNC server on it, and reach that through headnode's tunnel with `hnctl`. headnode itself never touches the screen (D-44), so the VNC server does the work and headnode only carries the connection to it, from anywhere, without opening a port on the Windows machine.

```
  your laptop                    headnode server                 the Windows host
  VNC viewer ── localhost:5900 ──► hnctl ══ tunnel ══► agent ──► VNC server (127.0.0.1:5900)
```

You need: 64-bit Windows 10 or 11 (or Server 2016 or later), a login with administrator rights on it, and an enroll token from the dashboard.

## 1. Add the host

In the dashboard: **Hosts → Add host**, pick a group, and copy the **Windows** command. On the Windows machine, open PowerShell **as administrator** (right-click, Run as administrator) and paste it:

```powershell
& ([scriptblock]::Create((irm https://headnode.example.com/install.ps1))) -Token <TOKEN>
```

It downloads the agent from your server into `C:\Program Files\headnode\`, enrolls the host, keeps the credentials in `C:\ProgramData\headnode\agent.json` (readable by the system and administrators only), and installs a Windows service called `headnode-agent` that starts at boot. The host is *online* in the dashboard within seconds.

- **To update the agent**, run the same command again without `-Token`.
- **To remove it**, in an administrator PowerShell: `& "C:\Program Files\headnode\headnode-agent.exe" service uninstall`, then delete the host in the dashboard.
- **The agent's log** is `C:\ProgramData\headnode\agent.log`.
- **Windows Defender or SmartScreen** may warn about the program because it is not signed. If it removes the file, add an exclusion for `C:\Program Files\headnode\`; if it only warns, the script still works.

The same command also sets up the screen (D-50): it downloads TightVNC from tightvnc.com, checks that the file is signed by its makers, and installs it as a service that **accepts connections from this machine only**. It is installed **switched off**, like a VPN client that is installed but not connected: the host's row in the dashboard shows **Start VNC**, and nothing of the screen is shared until someone presses it. After that the **VNC** button appears, and **Stop VNC** (on the Screen page) switches it off again. You have nothing else to install; step 2 is only for when that did not work. The command takes two options at the end:

- TightVNC always has a password (D-64). Nobody needs to know it: the agent gives TightVNC a new random one each time it turns the screen on, and the dashboard logs in with it by itself. It is there so that other programs on this computer cannot take over the screen while VNC is on. `-VncPassword` is ignored now. Use it on a machine where several people are logged in at once, because any of them could reach the screen from inside the machine.
- `-NoVnc` leaves VNC alone, if you use your own or want no screen access.
- `-ReplaceVnc` uninstalls TightVNC 4 if the machine has it and installs TightVNC 2.8.90 in its place (its settings and password are removed). Without it, a machine with TightVNC 4 is left as it is, with a warning: the dashboard's browser viewer cannot log in to TightVNC 4 (D-53).

If a VNC server already listens on port 5900, the script keeps it as it is and only warns when it is open to the network.

**Switching the screen on and off (D-51).** A VNC server uses CPU and memory all the time, even when nobody is watching, and shares the screen while it runs, so the installer leaves it off. The Hosts page shows **Start VNC** where the VNC button would be; one click starts it and the VNC button comes back within seconds. **Stop VNC** on its Screen page stops it again and sets it to start only by hand, so it stays off after a reboot; on that page the same button then reads **Start VNC**, and the screen connects by itself once the server is up. (Starting it sets it to start at boot, until you stop it again.) You need the same operator role as for the screen itself, and every start and stop is in the audit log. This works for the TightVNC the install command set up (the service named `tvnserver`).

## The tray icon: see that headnode is on, and exit it at the computer

The install command also puts a **headnode icon** in the tray (the area by the clock; click the `^` if it is hidden). It is for the person at the computer, and needs no administrator rights (D-57). headnode is either **on**, with its icon, or **off**, with no icon at all: the icon has no "off" state (D-60).

- **Blue** (the logo's colour): headnode is connected to the server. **Grey:** it is running but cannot reach the server. Hover the icon for the words.
- **Start VNC / Stop VNC** (when TightVNC is installed) does what the dashboard's button does, from here: the icon asks the agent, and the agent switches TightVNC.
- **Tunnels** (M14, D-78): when a tunnel between hosts **starts** at this computer (it listens on a port here), the icon lists it above **Close all tunnels**, like `127.0.0.1:15432 → db-01:5432` (up to five; more are counted). **Close all tunnels** is always there: it closes every tunnel to and from this computer, and they stay closed until someone turns them on again in the dashboard, which says "stopped at" this computer. Tunnels that end here are not listed, but are closed as well. A person who can open a terminal on this computer and the other one can make a tunnel that listens here, so this is how the person at the computer takes it back. The icon asks the agent (control code `131`), and the agent tells the server.
- **Version** is shown under the status line (the agent's version, like `0.11.0`).
- **Update headnode…** installs the newest agent from your server (M10, D-66). It can be pressed **only when your server has a newer version**; its label says which ("Update headnode… (0.11.1 is available)"), and otherwise it is greyed out ("(up to date)"). The agent asks your server for the newest version when it starts and every ten minutes (D-68), so the item may take up to ten minutes to notice a newly built agent. The dashboard marks a host *Update available* when its agent is behind; this item is how a Windows host, which has no Shell tab, is updated. Windows asks for permission first (it names `headnode-agent.exe`, and asks for an administrator's password if you are not one), and if you say no, nothing happens. Nothing else opens: no window. The installed agent downloads the newest program from your server, runs it once to check that it works, replaces itself, and restarts (D-67). The update restarts the agent, so a screen opened through it closes for a few seconds (Reconnect), and the icon closes and comes back. If the update fails, the icon's status line says why for a minute. From afar: the Screen tab, then the icon in the tray, then this item, then the prompt, all through VNC. An agent from before 0.11.0 has no such command: update it once with the install command from the dashboard's *Update available* dialog.
- **Exit** turns headnode off completely (the screen is switched off too) **and** closes the icon. headnode is stopped **and** set not to start at boot, so nothing of headnode runs on the computer, and the host goes *offline* in the dashboard within a minute.
- **To turn headnode back on,** type **headnode** in the Start menu search and open it, like any app. That shows the icon **and** turns headnode on. (If the icon is already there, opening the app just makes sure headnode is on.)
- **At login** the icon appears only if headnode is on. After an Exit nothing starts by itself: headnode stays off until you open the app.

Only the account that ran the install command may use the icon's switch (the service's permissions name that one account); other people logged in on the same computer cannot turn headnode off. That account may start the `headnode-agent` service and send it the icon's requests, nothing more: it may not reconfigure any service, because a person who can change a service's program can run anything as the system (D-58). `-NoTray` at the end of the install command skips the icon and the permissions. Running the install command again also turns headnode on again.

To check by hand that headnode is really off (PowerShell):

```powershell
Get-Service headnode-agent | Select-Object Status, StartType   # Stopped, Manual
Get-Process headnode-agent -ErrorAction SilentlyContinue        # prints nothing (the icon itself is also headnode-agent.exe: it only shows the state)
Get-NetTCPConnection -LocalPort 5900 -State Listen -ErrorAction SilentlyContinue   # prints nothing if VNC is off too
```

## 2. Install a VNC server by hand, for loopback only

Skip this if the install command set up TightVNC (the VNC button is there). Otherwise: headnode needs a VNC server listening on `127.0.0.1:5900` **and nowhere else**. A VNC server open to the network is a hole headnode cannot close for you, and VNC passwords are weak.

**TightVNC 2.8.90** (free, tightvnc.com/download.php, the "2.x" download, not 4.x): the browser's Screen page works with TightVNC 2.8 and **not** with TightVNC 4, which logs in with a method (SRP) that no browser viewer speaks (D-53). If you already have 4.x, run the install command from step 1 again with `-ReplaceVnc` at the end: it uninstalls 4.x and installs 2.8.90 for you (or uninstall 4.x in Settings → Apps and run the command without it). 4.x still works with `hnctl forward` and TightVNC's own viewer (step 4).

1. Run the installer and choose a *Custom* install. Keep **TightVNC Server** and turn off the Viewer if you do not need it. Tick **Register TightVNC Server as a system service** (so it works at the login screen and after a reboot).
2. When it asks, set a **remote access password** (and an administrative password). Use a long one.
3. Open **TightVNC Server → Configuration** (Service Mode):
   - on **Access Control**, tick **Allow only loopback connections** (some versions word it "Allow loopback connections" and "Only"; the point is that nothing but this same machine may connect);
   - leave the port at `5900`.
4. Windows Firewall: the installer may add a rule that allows port 5900 from the network. **Delete or disable it** (Windows Defender Firewall → Advanced settings → Inbound Rules → TightVNC). The tunnel connects from the machine itself, so it needs no rule.

UltraVNC works too: in its server settings enable **Loopback Connections → Allow only loopback**, and set a password.

Check it from the host itself, in PowerShell:

```powershell
Get-NetTCPConnection -LocalPort 5900 -State Listen | Select-Object LocalAddress, LocalPort
```

`LocalAddress` must say `127.0.0.1`, not `0.0.0.0`.

## 3. Connect from the browser

In the dashboard, click **VNC** on the host's row (or its **Screen** tab). Both appear only when the agent finds a VNC server on the host, within a minute of it starting; an agent older than 0.8.0 never reports it, so update it by running the install command again. The screen opens in the page, scaled to the window. If the VNC server has a password, the page asks for it once per connection (it is not stored). It has a **Ctrl+Alt+Del** button for the Windows login screen and **Disconnect** to end the session. If the page says nothing is listening on port 5900, the VNC server is not running or is not on the standard port: check step 2. You need the **operator** role in the host's group. Closing the tab ends the session on the host.

The browser can only reach port 5900. For anything else (RDP, SSH, a VNC server on another port) use `hnctl`, below.

## 4. Or connect from your laptop with a viewer program

On your own computer, log in once and forward a local port to the Windows host's VNC port (see `hnctl` in the main docs):

```
hnctl login -server https://headnode.example.com
hnctl forward 5900:<host-name>:127.0.0.1:5900
```

Leave that running, and point any VNC viewer (TightVNC Viewer, RealVNC Viewer, UltraVNC Viewer, the viewer of your choice) at `localhost:5900`. Type the VNC password. You see the screen, including the **login screen**, because the VNC server runs as a service. If port 5900 is busy on your laptop, use another: `hnctl forward 5901:<host-name>:127.0.0.1:5900` and connect to `localhost:5901`.

You need the **operator** role in the host's group, like for a terminal on a Linux host: the tunnel is as powerful as a shell (D-35).

## Optional: RDP and SSH

The same tunnel carries anything on the host's own loopback:

- **RDP** (Windows Pro, Enterprise or Server only; the Home edition cannot be a host): enable Remote Desktop in Settings, then `hnctl forward 3389:<host-name>:127.0.0.1:3389` and open `mstsc` on `localhost:3389`. RDP is faster than VNC over a slow link. Windows listens for RDP on all addresses by default, so keep the firewall's default of blocking it from the internet.
- **SSH**: install **OpenSSH Server** (Settings → Apps → Optional features), then `hnctl forward 2222:<host-name>:127.0.0.1:22` and `ssh -p 2222 <windows user>@localhost`. This gives you a command line.

## What does not work on Windows yet

The Hosts page hides **Shell** and **Files** for Windows hosts, because the agent has no terminal and file manager for Windows yet. Sending files to a Windows host from the Transfers page is not offered either. The screen is available in the browser (Screen tab) and with any VNC viewer through `hnctl`.
