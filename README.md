# AirShare

Share text, screenshots, and files between devices through your own S3 bucket. Each device keeps one share. Sending again replaces it, and receiving leaves it available.

[Latest release](../../releases/latest) · [Alfred setup](#get-started) · [Command line](#command-line) · [Settings](#settings) · [Storage and recovery](docs/storage.md)

![Alfred showing the AirShare action for “ass Hello from AirShare”](docs/alfred.jpg)

## Get started

You need Alfred 6 with Powerpack on each Mac and a private S3 or S3-compatible bucket. The workflow supports Apple Silicon and Intel.

1. Open the [latest release](../../releases/latest), download `air-share.alfredworkflow` from **Assets**, and open it on each Mac.
2. In **Configure Workflow**, enter **Access ID**, **Secret Key**, **Bucket**, and **Region**. For providers other than Amazon S3, add the **Endpoint**.
3. Use the same bucket and **Shared Folder** on both Macs. Leave the folder blank for the bucket root. To encrypt shares, set the same **Encryption Password** on both Macs.
4. On one Mac, type `ass Hello` in Alfred and press **Return**. On the other, type `asr`, select the message, and press **Return** to copy it.

> **Privacy**
>
> Alfred stores credentials in plain text. Keep your preferences private and use HTTPS. Without a password, anyone with read access to the bucket can read your shares. With a password, AirShare encrypts the content, filenames, types, and previews. Device details, sizes, and timestamps remain visible.

## Use Alfred

Type `as` to see all four shortcuts. Add a space to see just the two main actions. Use `ass` to share or use `asr` to browse.

| Action                                 | Command          | Shortcut    |
| -------------------------------------- | ---------------- | ----------- |
| Share the clipboard                    | `as share`       | `ass`       |
| Share a message                        | `as share Hello` | `ass Hello` |
| Browse the latest shares, newest first | `as ls`          | `asr`       |
| Filter by device name or ID            | `as ls Mac`      | `asr Mac`   |

Browsing leaves your clipboard and files untouched. Press **Return** on a result to copy text or download files to `~/Downloads` by default.

> **Delete immediately**
>
> In the shared content list, **Control-Return** or **Option-Return** deletes the entire selected share from S3 without confirmation, including every file in a batch. Local files stay intact. Use `as delete` to review the device ID first.

### Files and screenshots

- **Finder** — Copy one or more files with ⌘C and run `ass`, or choose **AirShare · Share files** in Universal Actions. Compress folders first.
- **Screenshots** — Press ⌃⇧⌘4 to copy a selection, then run `ass`. Clipboard images arrive as timestamped files.
- **File paths** — Copying a path as text shares the path itself. Use `as share file` to send the file. Enter paths with spaces without quotes.

AirShare checks a batch before saving it. If a name already exists, the new copy gets a timestamp, such as `report_20261225143005.pdf`. Further collisions add `_1`, `_2`, and so on.

**Transfer limits**

Text is limited to 16 MiB of UTF-8. Each upload can contain up to 5 GiB, including archive and encryption overhead. Uploads need temporary disk space. The download folder must support hard links.

### More commands

| Command                                | Action                                                     |
| -------------------------------------- | ---------------------------------------------------------- |
| `as share file ~/Downloads/report.pdf` | Share a file by path.                                      |
| `as share content ~/notes.txt`         | Share a file’s contents as text.                           |
| `as save`                              | Save a share to disk. Text becomes `air-share.txt`.        |
| `as copy`                              | Copy a single share as UTF-8 text.                         |
| `as device`                            | Show the local device name and ID.                         |
| `as delete`                            | Select a device and confirm deletion.                      |
| `as reindex`                           | Rebuild the list after an interrupted update or migration. |

In the workflow editor, assign hotkeys to **Share clipboard** and **Shared content**. The `as` Script Filter also handles the `s` and `r` shortcuts.

Menus and [notifications](docs/notifications.md) use Simplified Chinese when Chinese is the primary system language and English otherwise.

## Settings

Use **Configure Workflow** in Alfred or set environment variables for the CLI.

| Setting             | Environment variable    | Value                                                                                                                   |
| ------------------- | ----------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| Access ID           | `S3_ACCESS_KEY`         | Required access key ID                                                                                                  |
| Secret Key          | `S3_SECRET_KEY`         | Required secret access key                                                                                              |
| Bucket              | `S3_BUCKET`             | Required existing bucket                                                                                                |
| Region              | `S3_REGION`             | Defaults to `us-east-1`                                                                                                 |
| Endpoint            | `S3_ENDPOINT`           | Blank for Amazon S3. Otherwise use a hostname or URL without the bucket name. Hostnames default to HTTPS.               |
| Session Token       | `S3_SESSION_TOKEN`      | Only for temporary credentials. Renew all three credentials together.                                                   |
| Addressing Style    | `S3_PATH_STYLE`         | `auto` uses AWS defaults for S3 and path style for custom endpoints. Use `1` for path style or `0` for virtual hosting. |
| Shared Folder       | `S3_KEY`                | Bucket root by default. Separate folders isolate device lists.                                                          |
| Encryption Password | `AIR_SHARE_PASSWORD`    | Blank disables encryption. Spaces are significant. Older shares still need their original password.                     |
| Device Name         | `AIR_SHARE_DEVICE_NAME` | Defaults to the computer name or hostname                                                                               |
| Save Files To       | `AIR_SHARE_DIR`         | Defaults to `~/Downloads`                                                                                               |

See [S3 permissions and recovery](docs/storage.md) for provider requirements, locked shares, and missing devices.

## Command line

Under **Assets** on the [latest release](../../releases/latest), choose the ZIP for your platform (`darwin` for macOS, `linux`, or `windows`) and processor (`arm64` or `amd64`). Extract it and set the [environment variables](#settings). On Windows, use `air-share.exe`.

```sh
./air-share share text 'Hello'
./air-share ls
./air-share get
```

`get` receives the newest share. To choose a sender, set `DEVICE_ID` to the full 32-character ID from `ls` and run `./air-share get --device "$DEVICE_ID"`.

<details>
<summary>More CLI examples and platform notes</summary>

```sh
./air-share share clipboard
./air-share share file ./report.pdf ./notes.txt
./air-share share content ./notes.txt
printf '%s' 'From standard input' | ./air-share share stdin

./air-share get clipboard
./air-share get file --device "$DEVICE_ID"
./air-share get stdout > ./received.bin
./air-share device
./air-share reindex
```

`./air-share delete "$DEVICE_ID"` deletes that device’s remote share immediately.

For batches, `get stdout` writes a TAR archive. Check the exit status before using the output because interrupted downloads can leave partial data.

macOS supports clipboard text, files, and images. Windows uses PowerShell for clipboard text. Linux uses wl-clipboard on Wayland or xclip on X11. File and pipe transfers work without a desktop session.

</details>

## Build from source

Build the CLI for the current platform with `go build -o air-share ./src`. To package the workflow, use macOS with Go, Xcode Command Line Tools, Bash, zip, and Python 3.

```sh
./build/build.sh --macos
./build/package.py
```

The workflow is written to `dist/air-share.alfredworkflow`. Omit `--macos` to build arm64 and amd64 archives for all three platforms.

## License

[MITNC-1.0 (MIT + NO CLAUDE)](LICENSE) from The Shop.
