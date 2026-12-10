#compdef foxxycode
#
# zsh completion for foxxycode
#
# Keep the command list in sync with printUsage() in cmd/foxxycode/main.go.

_foxxycode() {
    local -a commands
    commands=(
        'cli:interactive console TUI'
        'acp:Agent Client Protocol server on stdio'
        'http:Alias of serve with the HTTP API enabled by default'
        'desktop:Windows desktop shell around the web UI'
        'gateway:messenger gateway (Telegram)'
        'serve:run every subsystem enabled in config.yaml'
        'sessions:list or export stored sessions'
        'skills:manage skills'
        'plugin:manage plugins and marketplaces'
        'mcp:list and trust MCP servers'
        'codex:sign in to Codex (deprecated alias of providers login codex)'
        'providers:manage provider credentials'
        'rules:list project rules'
        'agents:list and trust subagents'
        'hooks:list and trust lifecycle hooks'
        'docs:read and search the built-in documentation'
        'update:install the latest release'
    )

    _arguments -C \
        '(-h --help)'{-h,--help}'[print the command list]' \
        '(-v --version)'{-v,--version}'[print the version]' \
        '(-c --continue)'{-c,--continue}'[continue the latest session here]' \
        '(-p --prompt)'{-p,--prompt}'[run one prompt and exit (- reads it from stdin)]:prompt:' \
        '(-i --prompt-file)'{-i,--prompt-file}'[run one prompt read from a file (- for stdin)]:prompt file:_files' \
        '--no-stdin[one-shot run: do not attach piped stdin]' \
        '--ephemeral[one-shot run: delete its session when the run ends]' \
        '--resume[pick a session to resume]' \
        '(-t --test-config)'{-t,--test-config}'[check config.yaml against the schema and exit]' \
        '--dry-run[check config.yaml, then probe the paths, servers and credentials it names, and exit]' \
        '1: :->command' \
        '*:: :->argument'

    case $state in
        command)
            _describe -t commands 'foxxycode command' commands
            ;;
        argument)
            case $words[1] in
                sessions)
                    if (( CURRENT > 2 )) && [[ $words[2] == list ]]; then
                        _arguments \
                            '--cwd[only the sessions saved with this directory]:directory:_files -/' \
                            '--origin[only the sessions of one surface]:origin:(local gateway print)' \
                            '--sessions-dir[sessions root]:directory:_files -/'
                    else
                        _values 'subcommand' list export
                    fi
                    ;;
                skills)   _values 'subcommand' list enable disable add sync remove ;;
                plugin)
                    if (( CURRENT == 3 )) && [[ $words[2] == marketplace ]]; then
                        _values 'marketplace subcommand' add list update remove sync trust untrust
                    elif (( CURRENT == 2 )); then
                        _values 'subcommand' marketplace install remove enable disable list
                    fi
                    ;;
                mcp|agents|hooks) _values 'subcommand' list trust untrust ;;
                providers)
                    if (( CURRENT > 3 )); then
                        _arguments \
                            '--type[login: type of a provider config.yaml does not list yet]:type:(neuraldeep codex devin)' \
                            '--browser[neuraldeep: loopback browser callback instead of the device flow]' \
                            '--device[neuraldeep: the device flow, which is the default]' \
                            '--devin-cli[devin: use the login devin auth login already holds]' \
                            '--no-config[login: do not add the provider and its models to config.yaml]' \
                            '--api-base[neuraldeep: endpoint to sign in against]:url:' \
                            '--home[override FOXXYCODE_HOME]:dir:_files -/'
                    else
                        _values 'subcommand' list login logout
                    fi
                    ;;
                rules)    _values 'subcommand' list ;;
                docs)
                    # The verb and the words after it, the flags and their
                    # values aside: --lang may stand anywhere, before the verb too.
                    local verb="" npos=0 terminated=0 i
                    for (( i = 2; i < CURRENT; i++ )); do
                        if (( terminated )); then
                            if [[ -z $verb ]]; then verb=$words[i]; else (( npos++ )); fi
                            continue
                        fi
                        case $words[i] in
                            --lang|--limit) (( i++ )) ;;
                            --lang=*|--limit=*) ;;
                            --) terminated=1 ;;
                            *) if [[ -z $verb ]]; then verb=$words[i]; else (( npos++ )); fi ;;
                        esac
                    done
                    if (( terminated )); then
                        if [[ $verb == show ]] && (( npos == 0 )); then
                            _values 'page' ${(f)"$(foxxycode docs list --slugs 2>/dev/null)"}
                        fi
                    elif compset -P 1 '--lang\='; then
                        _values 'language' en ru
                    elif [[ $words[CURRENT-1] == --lang ]]; then
                        _values 'language' en ru
                    elif [[ $verb == search ]] && { [[ $words[CURRENT-1] == --limit ]] || compset -P 1 '--limit\='; }; then
                        _numbers -l 1 'section count'
                    elif [[ -z $verb ]]; then
                        compadd -- list search show --lang
                    elif [[ $verb == show ]] && (( npos == 0 )); then
                        # The pages the binary carries, from the binary itself.
                        compadd -- --lang
                        _values 'page' ${(f)"$(foxxycode docs list --slugs 2>/dev/null)"}
                    elif [[ $verb == search ]]; then
                        compadd -- --limit --lang
                    else
                        compadd -- --lang
                    fi
                    ;;
                update)
                    _arguments \
                        '--check[report whether a newer release exists]' \
                        '(-y --yes)'{-y,--yes}'[install without confirmation]' \
                        '--version[install a specific release tag]:tag:' \
                        '--repo[GitHub repository to take releases from]:repo:' \
                        '--no-restart[Windows only: do not start FoxxyCode again]' \
                        '--no-notes[do not report what changed after the install]'
                    ;;
                desktop)
                    _arguments \
                        '--config[path to config.yaml]:file:_files' \
                        '--home[agent state directory]:directory:_files -/' \
                        '--cwd[default session working directory]:directory:_files -/' \
                        '--sessions-dir[sessions root]:directory:_files -/' \
                        '--log-level[level, or a spec such as info,gateway.telegram=debug]:level:(debug info warn error)' \
                        '--scheduler-enabled[run the cron scheduler in this process]'
                    ;;
                gateway)
                    _arguments \
                        '--config[path to config.yaml]:file:_files' \
                        '--home[agent state directory]:directory:_files -/' \
                        '--log-level[level, or a spec such as info,gateway.telegram=debug]:level:(debug info warn error)'
                    ;;
                codex)
                    if (( CURRENT > 3 )); then
                        _arguments \
                            '--provider[provider row to sign in for]:name:' \
                            '--no-config[store only the credential]' \
                            '--home[override FOXXYCODE_HOME]:dir:_files -/'
                    else
                        _values 'subcommand' login status logout
                    fi
                    ;;
                cli|acp)
                    _arguments \
                        '(-t --test-config)'{-t,--test-config}'[check config.yaml against the schema and exit]' \
                        '--dry-run[check config.yaml, then probe the paths, servers and credentials it names, and exit]' \
                        '--config[path to config.yaml]:file:_files' \
                        '--home[agent state directory]:directory:_files -/' \
                        '--cwd[default session working directory]:directory:_files -/' \
                        '--log-level[level, or a spec such as info,gateway.telegram=debug]:level:(debug info warn error)' \
                        '--remote[drive a remote foxxycode serve server]:remote:' \
                        '--remote-token[bearer token for --remote]:token:'
                    ;;
                http|serve)
                    local -a editor_flags
                    if [[ "$words[1]" == http ]]; then
                        editor_flags=(
                            '--scheduler-enabled[enable the cron scheduler]'
                            '--plan-no-self-run[forbid the model from leaving plan mode itself]'
                            '--debug[enable diagnostics]'
                        )
                    fi
                    _arguments "${editor_flags[@]}" \
                        '1: :((install\:"run foxxycode serve as a systemd user service" uninstall\:"stop, disable and remove the systemd user service" status\:"report the background dispatcher" stop\:"stop the background dispatcher" restart\:"restart the background dispatcher" set-password\:"write the web UI sign-in account into config.yaml"))' \
                        '--user[account name for the web UI sign-in form (set-password)]:user:' \
                        '(-d --daemon)'{-d,--daemon}'[run in the background under a dispatcher]' \
                        '(-t --test-config)'{-t,--test-config}'[check config.yaml against the schema and exit]' \
                        '--dry-run[check config.yaml, then probe the paths, servers and credentials it names, and exit]' \
                        '--config[path to config.yaml]:file:_files' \
                        '--home[agent state directory]:directory:_files -/' \
                        '--cwd[default session working directory]:directory:_files -/' \
                        '--sessions-dir[sessions root]:directory:_files -/' \
                        '--log-level[level, or a spec such as info,gateway.telegram=debug]:level:(debug info warn error)' \
                        '-H[bind address for the HTTP API]:host:' \
                        '-P[listen port for the HTTP API]:port:' \
                        '--auth-token[bearer token for the HTTP API]:token:' \
                        '--http[run the HTTP API]' \
                        '--gateway[run the messenger gateway]' \
                        '--swarm[run the swarm relay]' \
                        '--scheduler[run the cron scheduler]' \
                        '--swarm-host[bind address for the relay]:host:' \
                        '--swarm-port[listen port for the relay]:port:' \
                        '--swarm-auth-token[bearer token clients present to the relay]:token:' \
                        '--swarm-pairing-token[credential nodes present to register]:token:' \
                        '--swarm-allow-insecure[bind the relay off loopback without a token]' \
                        '--skills-auto-discovery[enable model-driven skill auto-discovery]' \
                        '--mcp-project-trust[trust policy for project-local MCP servers]:policy:(ask allow deny)'
                    ;;
            esac
            ;;
    esac
}

_foxxycode "$@"
