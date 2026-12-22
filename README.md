# gco

Clone git repositories into a predictable place, and get back to them quickly.

```console
~ $ gco get https://github.com/zerovox/gco
~/src/github.com/zerovox/gco $ gco cd dot<TAB>
~/src/github.com/zerovox/gco $ gco cd dotfiles
~/src/github.com/zerovox/dotfiles $
```

## Install

On macOS, or anywhere with Homebrew:

```sh
brew install zerovox/tap/gco
```

On Linux, for Intel and AMD (for ARM, replace `amd64` with `arm64`):

```sh
# Debian, Ubuntu
curl -fLO https://github.com/zerovox/gco/releases/latest/download/gco_linux_amd64.deb
sudo apt install ./gco_linux_amd64.deb

# Fedora
sudo dnf install https://github.com/zerovox/gco/releases/latest/download/gco_linux_amd64.rpm

# Anything else, with git installed
curl -fL https://github.com/zerovox/gco/releases/latest/download/gco_linux_amd64.tar.gz |
  sudo tar -xz -C /usr/local/bin gco
```

These don't update themselves; run the same commands again for a new version.
With Go, you can also use `go install github.com/zerovox/gco@latest`.

Then add the shell integration to the end of your shell's startup file. A
program can't change its shell's directory by itself, so `gco cd` needs this.

| Shell | File | Line |
| --- | --- | --- |
| zsh | `~/.zshrc` | `eval "$(gco init zsh)"` |
| bash | `~/.bashrc` | `eval "$(gco init bash)"` |
| fish | `~/.config/fish/config.fish` | `gco init fish \| source` |

**If `gco` is your alias for `git checkout`:** Oh My Zsh, Prezto, SCM Breeze and
others define one. The integration removes it, so put the line after whatever
loads those plugins.

## Use

| Command | |
| --- | --- |
| `gco get <repo>` | Clone a repository and cd into it, or just cd if it's already there |
| `gco cd [query]` | cd to a cloned repository |
| `gco list [-p] [query]` | List cloned repositories (`-p` for full paths) |
| `gco root` | Print the directory clones go into |

`<repo>` can be any git URL, a link to a page inside a GitHub or GitLab
repository, `host/owner/repo`, or `owner/repo` for GitHub. Options after `--` go
to `git clone`:

```sh
gco get torvalds/linux -- --depth 1
```

A query matches the start of a repository's name first, then the middle of the
name, then `owner/repo`, then its letters in order. If several match equally
well, you choose with [fzf](https://github.com/junegunn/fzf), or get a list if
it isn't installed.

## Settings

Settings live in your gitconfig:

```ini
[gco]
    root = ~/src
[gco "github.com"]
    protocol = ssh
```

- **`gco.root`**: where clones go. Defaults to `ghq.root` if you have one, then
  `~/src`. With several, new clones go into the last. `GCO_ROOT` overrides it.
- **`gco.<host>.protocol`**, **`gco.protocol`**: always clone over `ssh` or
  `https`, whatever the URL says. `--ssh` and `--https` do this for one clone.

Without a protocol setting, `gco` uses the URL you give it. If HTTPS needs a
login that isn't saved, it switches to SSH instead of waiting on a prompt. To log
in over HTTPS interactively, use `gco get --https`.

## Coming from ghq

`gco` uses the same `host/owner/repo` layout and reads `ghq.root` and
`GHQ_ROOT`, so existing clones show up straight away. If you never set a root,
point `gco` at ghq's default: `git config --global gco.root '~/ghq'`.

## Releasing

Push a tag such as `v0.1.0`. The release workflow runs the tests, builds the
Linux packages and tries them on several distributions, creates the GitHub
release and updates the formula in `zerovox/homebrew-tap`.

The last step uses the `HOMEBREW_TAP_TOKEN` secret, a fine-grained personal
access token with read and write access to that repository's contents. **It
expires on 22 March 2027**, and after that releases will stop reaching Homebrew.
To renew it, [regenerate the token](https://github.com/settings/personal-access-tokens),
[update the secret](https://github.com/zerovox/gco/settings/secrets/actions) and
change the date here.
