# Fix sync failures and conflicts

## A note is missing on another device

Verify the note was saved on the source device. Open Changes and Conflicts to check whether sync is enabled for that space and inspect the latest status. Both devices need the same remote space. Avoid overwriting existing data with an empty folder.

## Cloud sync fails repeatedly

In Library → Plugins, verify Cloud Sync is installed and enabled. Check the service address, authorization, remote folder permissions, quota and network before retrying. For Git pushes, check the remote and sign-in settings in Version Control instead.

## Both devices changed the same file

Back up important content first. Open the conflict under items requiring a decision, compare each local and remote change, then finish the merge. For files such as images, selecting an entire version can take effect immediately. Check which copy to keep first.
