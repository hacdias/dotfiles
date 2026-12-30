# c1cull

Cleans up RAW+JPEG pairs in a Capture One session. Cull by deleting the bad JPEGs in Capture One, then run `c1cull` to move every RAF left without a JPEG in its folder to the session's `Trash/`, along with its `.xmp` and its Capture One settings (`CaptureOne/Settings*/<name>.cos`). On a name clash in `Trash/`, it adds a numeric suffix (`DSCF0001-1.RAF`). It never deletes or overwrites anything.

> [!WARNING]
> Any RAF without a JPEG is treated as a reject, including RAW-only shots and photos whose JPEG was moved or deleted for another reason. Run `c1cull --dry-run` first.

## Install

`scripts.sh` installs it with the other `uno` commands. To install it alone:

```sh
cd scripts/uno/cmd/c1cull
go install .
```

## Usage

Run from the session root, the folder containing `Capture/`, `Trash/` and the `.cosessiondb` file:

```sh
c1cull --dry-run  # print what would be moved, change nothing
c1cull            # move the orphaned RAFs to Trash/
```
