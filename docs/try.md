# How to try it in the terminal

In the browser it is easier: [the panel](panel.md) leads to a connected phone by itself.

A spare server with Debian or Ubuntu is best. If something works there already, Hopium does not touch it and takes a free
port.

1. Make a folder for your fleet and start in it:

   ```bash
   mkdir fleet && cd fleet && hopium init
   ```

2. Run the printed command on the server as root. It adds the key of Hopium.

3. Add the server. Compare the shown fingerprint with the one on the server. Hopium picks a free port and a site to stand
   behind.

   ```bash
   hopium add server Warsaw 203.0.113.10
   ```

   It gets VLESS over XHTTP. If your app does not know XHTTP, add `--protocol vless` for the plain one.

4. Add yourself, look at the plan and say yes:

   ```bash
   hopium add profile Phone
   hopium apply
   ```

5. Scan the code with an app that knows VLESS over XHTTP, for example v2rayNG, Happ or v2RayTun, and open a few sites:

   ```bash
   hopium link Phone --qr
   ```

6. Start a long download on the phone. Meanwhile add and remove somebody. The download goes on.

   ```bash
   hopium add profile Guest --until 2027-03-01
   hopium remove profile Guest
   ```

7. Add Placebo and take its link. This restarts the services, so the phone loses its connection for a second.

   ```bash
   hopium add entry Warsaw placebo
   hopium apply
   hopium link Phone
   ```

8. Add AmneziaWG. Here every phone needs a key of its own, a profile has three. Scan the code with AmneziaVPN 5 or
   AmneziaWG 3.1, older ones do not open it:

   ```bash
   hopium add entry Warsaw amneziawg
   hopium apply
   hopium link Phone --qr --phone 1
   ```

   For a computer take a file: `hopium link Phone --files FOLDER`.

9. Make a mistake in `hopium.yaml`, for example `prot: 443`. The answer names the line:

   ```bash
   hopium check
   ```

10. Give yourself a new link. The old one stops working at once.

    ```bash
    hopium replace-keys Phone
    ```

11. Look at the server and take Hopium off it. Nothing of it stays there.

    ```bash
    hopium status
    hopium remove server Warsaw
    ```
