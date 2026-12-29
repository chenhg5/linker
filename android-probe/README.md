# Wi-Fi test for #615 (not part of Linker; not for main)

Checks on a real phone, with a VPN on and the app off the screen:

1. whether Android keeps running the app's process, where Linker's daemon applies network policies;
2. whether that process may still read the Wi-Fi name.

| Test | The VPN service | The app's process |
|---|---|---|
| 1 | `systemExempted`, as Linker today | nothing holds it |
| 2 | `systemExempted` | bound by the VPN service |
| 3 | `systemExempted` and `location` | bound by the VPN service |

It has no internet permission, installs beside Linker (`dev.linker.probe`) and notes only whether a name was readable, never the name. Its VPN routes one unused private range and lets everything else past it, but starting it turns off any other VPN.

Build: `./android/gradlew -p android-probe assembleDebug`, giving `android-probe/app/build/outputs/apk/debug/app-debug.apk`.

Steps, for each test: join Wi-Fi, start the test, press Home, turn the screen off for 3 minutes, turn Wi-Fi off and on once from the quick settings, wait 30 seconds, open the app. After the third, "Copy the results". Keep the phone unplugged.

Reading the results: with the screen off the phone itself sleeps, so some pauses above 10 s are normal in every test. What counts is whether test 1 pauses much longer than test 2, whether "network changed" appears within seconds of Wi-Fi coming back, and whether the name says yes while not on screen.
