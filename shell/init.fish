# gco shell integration. Add to ~/.config/fish/config.fish:
#   gco init fish | source

functions --erase gco
abbr --erase gco 2>/dev/null

function gco --description 'Clone git repositories and cd to them'
    switch "$argv[1]"
        case get cd
            set -l out (GCO_SHELL=fish command gco $argv | string collect)
            set -l ret $pipestatus[1]
            if test -d "$out"
                builtin cd -- "$out"; or return
            else if test -n "$out"
                printf '%s\n' "$out"
            end
            return $ret
        case '*'
            command gco $argv
    end
end

complete -c gco -e
complete -c gco -f
complete -c gco -n __fish_use_subcommand -a get -d 'Clone a repository and cd into it'
complete -c gco -n __fish_use_subcommand -a cd -d 'cd to a cloned repository'
complete -c gco -n __fish_use_subcommand -a list -d 'List cloned repositories'
complete -c gco -n __fish_use_subcommand -a root -d 'Print the directory clones go into'
complete -c gco -n __fish_use_subcommand -a init -d 'Print the shell integration'
complete -c gco -n '__fish_seen_subcommand_from cd list' -a '(command gco __complete (commandline -ct) 2>/dev/null)'
complete -c gco -n '__fish_seen_subcommand_from get' -l ssh -d 'Clone over SSH'
complete -c gco -n '__fish_seen_subcommand_from get' -l https -d 'Clone over HTTPS'
complete -c gco -n '__fish_seen_subcommand_from get' -l no-cd -d 'Stay in the current directory'
complete -c gco -n '__fish_seen_subcommand_from init' -a 'zsh bash fish'
