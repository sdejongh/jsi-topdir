# jsi-topdir

Cross-platform CLI tool to list the largest sub-directories of a given path.

## Build

```sh
go build ./cmd/jsi-topdir
```

## Usage

```sh
jsi-topdir [PATH] [--top N] [--depth N] [--follow-symlinks] [--absolute] [--bytes] [--color WHEN] [--quiet]
```

See `jsi-topdir --help` for full options.

## Notes

### Windows: trailing backslash in paths

PowerShell (and `cmd.exe`) mangle a trailing `\` immediately followed by `"` when
invoking native executables. The Windows command-line parser turns the sequence
`\"` into a literal `"`, so

```powershell
.\jsi-topdir.exe "C:\Program Files\"
```

reaches the program as `C:\Program Files"` and fails with a `CreateFile ... :
The filename, directory name, or volume label syntax is incorrect` error.

Workarounds:

```powershell
# Drop the trailing backslash (recommended)
.\jsi-topdir.exe "C:\Program Files"

# Double the trailing backslash
.\jsi-topdir.exe "C:\Program Files\\"

# Use PowerShell's stop-parsing token
.\jsi-topdir.exe --% "C:\Program Files\"
```
