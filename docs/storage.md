# AirShare storage and recovery

## S3 permissions

Each shared folder contains a `devices.json` index and one object per sender at `devices/<device-id>`. For example, setting **Shared Folder** to `family` puts the index at `family/devices.json`.

| Operation | Required access |
| --- | --- |
| Browse and receive | `s3:GetObject` on the index and device objects |
| Share or update the index | `s3:PutObject` on the relevant objects |
| Discover devices when the index is missing | `s3:ListBucket` for the device prefix and `s3:GetObject` for object metadata |
| Rebuild the index | Discovery permissions plus read and write access to the index |
| Delete | `s3:DeleteObject` on device objects plus read access and permission to update the index |

The provider must support conditional writes with `If-Match` and `If-None-Match` and conditional deletes with `If-Match`. Versioned buckets may retain earlier versions after replacement or deletion.

## Troubleshooting

| Symptom | What to do |
| --- | --- |
| A device is missing | Compare the bucket and shared folder on both devices. A device appears after its first share. |
| A share is locked | Enter the password used when the share was sent, including any spaces. Changing a password does not re-encrypt existing shares. |
| A share changed after you selected it | Refresh the list and select the latest result. |
| An upload or deletion succeeded but the index update failed | Run `as reindex` in Alfred or `air-share reindex` in the CLI. |
| Two machines replace each other’s shares | Compare their IDs with `as device`. If they match, follow the cloning instructions below. |

AirShare updates the content and index separately. It retries conflicting index writes up to six times. Reindexing reads object metadata without downloading the content. It can recover encrypted previews, but plaintext previews stored only in a lost index are unavailable until the sender shares again. The index is limited to 8 MiB.

## Device identity

Alfred and the CLI use the same random 128-bit ID for each local user. Renaming a device updates its display name on the next upload. Keep the ID file out of synced folders.

| Platform | Device ID file |
| --- | --- |
| macOS | `~/Library/Application Support/air-share/device-id` |
| Windows | `%LOCALAPPDATA%\air-share\device-id` |
| Linux | `$XDG_CONFIG_HOME/air-share/device-id` or `~/.config/air-share/device-id` |

On a cloned machine, move the copied ID file aside before sharing. If a legacy `share-workflow/device-id` exists under the same configuration root, move that copy aside too. Run `air-share device` to create and display the new ID.

## Data and compatibility

The index exposes device IDs, names, platforms, OS versions, object keys, timestamps, and ETags. The storage provider also sees object sizes. Unencrypted entries can include filenames and previews of up to 80 text characters.

With a password, AirShare encrypts the payload and its private metadata separately with age. The index and object metadata contain the same encrypted type, filename, batch count, and preview. AirShare decrypts these details locally.

A single file keeps its original bytes before encryption. Multiple files travel as one TAR archive. Update all devices before using the version 2 index and file batches.

AirShare can read older SHARE1 records. For the original single-object layout, use `air-share get --legacy`. It reads the configured key or `share/latest` by default. These objects have no device ID and do not appear in the device list.
